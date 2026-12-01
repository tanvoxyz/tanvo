package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	ch "github.com/ClickHouse/clickhouse-go/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kadm"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/tanvoxyz/tanvo/apps/server/internal/config"
	"github.com/tanvoxyz/tanvo/libs/auth"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/documents/blob"
	"github.com/tanvoxyz/tanvo/libs/eventstore/clickhouse"
	"github.com/tanvoxyz/tanvo/libs/ingest"
	"github.com/tanvoxyz/tanvo/libs/ingest/kafka"
	"github.com/tanvoxyz/tanvo/libs/jobs"
	"github.com/tanvoxyz/tanvo/libs/store"
)

// MoveInput is an organization's move between two installations
// (`tanvo admin org move`, cloud §7.4).
type MoveInput struct {
	// Org is the organization moved.
	Org core.OrganizationID
	// Source and Target are the configurations of the installations. The
	// databases are reached through TANVO_DATABASE_DIRECT_URL, else
	// TANVO_DATABASE_URL, as a role that owns the tables and may
	// replicate.
	Source, Target config.Config
	// SourceConninfo is the source database as the target's PostgreSQL
	// server reaches it, a libpq connection string or URL; empty is the
	// source's URL.
	SourceConninfo string
	// ClickHouseSource is the host:port of the source ClickHouse server's
	// native protocol as the target's server reaches it; empty when both
	// databases are on the target's server.
	ClickHouseSource string
	// ClickHouseSecure reaches ClickHouseSource with TLS.
	ClickHouseSecure bool
	// Poll is how often the waits check; 0 is one second.
	Poll time.Duration
	// Timeout bounds the cut-over's waits, the write pause; 0 is five
	// minutes.
	Timeout time.Duration
	// CopyTimeout bounds the initial copy; 0 is an hour.
	CopyTimeout time.Duration
	// Log reports the steps; nil is slog.Default().
	Log *slog.Logger
}

// MoveReport is what a move copied.
type MoveReport struct {
	// Rows counts the organization's rows by PostgreSQL table, in both
	// databases.
	Rows map[string]int64
	// Events counts the organization's rows by ClickHouse table in the
	// target; nil without ClickHouse.
	Events map[string]uint64
	// Users counts the users copied.
	Users int
	// Blobs counts the objects copied; -1 when both installations share
	// the blob store.
	Blobs int
	// Jobs counts the pending jobs moved.
	Jobs int
	// Epoch is the organization's new placement epoch.
	Epoch int64
	// Pause is how long the organization was read-only.
	Pause time.Duration
}

// mover holds the two sides of a move.
type mover struct {
	in       MoveInput
	m        store.Move
	src, dst *pgxpool.Pool
	srcStore *store.Store
	dstStore *store.Store
	// srcCH and dstCH are nil without ClickHouse.
	srcCH, dstCH *clickhouse.Store
	chSource     clickhouse.MoveSource
	// srcBlobs and dstBlobs are nil without a blob store or when both
	// sides share it.
	srcBlobs, dstBlobs blob.Mover
	closers            []func() error
	log                *slog.Logger
	tp                 trace.TracerProvider
	mp                 metric.MeterProvider
}

// moveDSN is the database URL a move connects with.
func moveDSN(cfg config.Config) string { return cmp.Or(cfg.DatabaseDirectURL, cfg.DatabaseURL) }

// MoveOrganization moves in.Org from the source installation to the target
// (cloud §7.4): it copies the organization's rows by logical replication,
// its blobs and its ClickHouse rows while it is active, then makes it
// read-only, waits for its ingestion, running jobs and replication to
// settle, moves its pending jobs, and makes it active at the next epoch in
// the target and moved in the source. A failure before the switch rolls
// the copy back and leaves the organization active in the source. The
// source's rows stay until [PurgeOrganization].
func MoveOrganization(ctx context.Context, in MoveInput, tp trace.TracerProvider, mp metric.MeterProvider) (rep MoveReport, err error) {
	in.Poll = cmp.Or(in.Poll, time.Second)
	in.Timeout = cmp.Or(in.Timeout, 5*time.Minute)
	in.CopyTimeout = cmp.Or(in.CopyTimeout, time.Hour)
	if in.Log == nil {
		in.Log = slog.Default()
	}
	mv := &mover{in: in, log: in.Log.With(slog.String("organization_id", in.Org.String())), tp: tp, mp: mp}
	defer func() { err = errors.Join(err, mv.close()) }()
	if err := mv.open(ctx); err != nil {
		return MoveReport{}, err
	}
	if err := mv.lock(ctx); err != nil {
		return MoveReport{}, err
	}
	p, err := mv.placement(ctx, mv.srcStore)
	if err != nil {
		return MoveReport{}, err
	}
	if p.Lifecycle == organization.LifecycleMoved {
		return MoveReport{}, fmt.Errorf("move: organization %s is moved out of the source", in.Org)
	}
	// A key unique across organizations the target holds would stop the
	// replication; nothing is changed yet.
	conflicts, err := mv.m.Conflicts(ctx, mv.src, mv.dst)
	if err != nil {
		return MoveReport{}, err
	}
	if len(conflicts) > 0 {
		return MoveReport{}, fmt.Errorf("move: the target holds keys of the organization unique across organizations, in %s: %w",
			strings.Join(conflicts, "; "), core.ErrConflict)
	}
	rep, err = mv.run(ctx, p.Epoch)
	if err != nil && !errors.Is(err, errSwitched) {
		mv.log.ErrorContext(ctx, "move: failed, rolling back", slog.Any("error", err))
		if rerr := mv.rollback(context.WithoutCancel(ctx), p.Epoch); rerr != nil {
			return MoveReport{}, errors.Join(err, fmt.Errorf("move: roll back: %w", rerr))
		}
		return MoveReport{}, err
	}
	return rep, nil
}

// close runs the closers in reverse order of opening.
func (mv *mover) close() error {
	var errs []error
	for _, c := range slices.Backward(mv.closers) {
		errs = append(errs, c())
	}
	return errors.Join(errs...)
}

// ErrMoveInProgress reports a move of the organization another process
// runs from the same source.
var ErrMoveInProgress = errors.New("move: another move of the organization is in progress")

// lock takes the organization's move lock in the source: a session
// advisory lock on a connection held until the move ends. The server
// releases it when the process holding it dies, so that a recovery waits
// for no dead move and never runs beside a live one.
func (mv *mover) lock(ctx context.Context) error {
	pc, err := mv.src.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("move: lock: %w", err)
	}
	// The connection leaves the pool: closing it ends the session and
	// releases the lock.
	conn := pc.Hijack()
	release := func() error { return conn.Close(context.WithoutCancel(ctx)) }
	var ok bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1, 0))", "tanvo_move:"+mv.in.Org.String()).Scan(&ok); err != nil {
		return errors.Join(fmt.Errorf("move: lock: %w", err), release())
	}
	if !ok {
		return errors.Join(fmt.Errorf("%w: %s", ErrMoveInProgress, mv.in.Org), release())
	}
	mv.closers = append(mv.closers, release)
	return nil
}

// MoveOutcome is how [RecoverMove] left a stopped move.
type MoveOutcome string

// The outcomes of [RecoverMove].
const (
	// MoveCompleted: the target had taken the organization over, and the
	// source is marked moved.
	MoveCompleted MoveOutcome = "completed"
	// MoveRolledBack: the copy is deleted from the target, and the
	// organization is active in the source at its epoch.
	MoveRolledBack MoveOutcome = "rolled_back"
)

// RecoverMove finishes a move whose process stopped (it was killed, or it
// failed while rolling back): when the target holds the organization
// active at a later epoch than the source, the source is marked moved at
// it; otherwise the copy is rolled back. It is idempotent, so it also
// reports how a finished move ended, and it fails with
// [ErrMoveInProgress] while a move of the organization runs. It returns
// the outcome and the organization's epoch.
func RecoverMove(ctx context.Context, in MoveInput, tp trace.TracerProvider, mp metric.MeterProvider) (out MoveOutcome, epoch int64, err error) {
	if in.Log == nil {
		in.Log = slog.Default()
	}
	mv := &mover{in: in, log: in.Log.With(slog.String("organization_id", in.Org.String())), tp: tp, mp: mp}
	defer func() { err = errors.Join(err, mv.close()) }()
	if err := mv.open(ctx); err != nil {
		return "", 0, err
	}
	if err := mv.lock(ctx); err != nil {
		return "", 0, err
	}
	src, err := mv.placement(ctx, mv.srcStore)
	if err != nil {
		return "", 0, fmt.Errorf("move: recover: source: %w", err)
	}
	dst, err := mv.placement(ctx, mv.dstStore)
	if err != nil && !errors.Is(err, core.ErrNotFound) {
		return "", 0, fmt.Errorf("move: recover: target: %w", err)
	}
	// The target's copy of the organization's row is a replica of the
	// source's until the switch raises its epoch; a recovered move has
	// both at the same epoch.
	switched := err == nil && dst.Lifecycle != organization.LifecycleMoved &&
		(dst.Epoch > src.Epoch || src.Lifecycle == organization.LifecycleMoved && dst.Epoch == src.Epoch)
	if switched {
		if src.Lifecycle != organization.LifecycleMoved || src.Epoch != dst.Epoch {
			if _, err := setOrganizationState(ctx, mv.srcStore, in.Org, organization.LifecycleMoved, dst.Epoch); err != nil {
				return "", 0, err
			}
		}
		errs := []error{mv.m.FinishImport(ctx, mv.dst), mv.m.DropExport(ctx, mv.src)}
		if err := errors.Join(errs...); err != nil {
			return "", 0, fmt.Errorf("move: recover: %w", err)
		}
		mv.log.InfoContext(ctx, "move: recovered, completed", slog.Int64("epoch", dst.Epoch))
		return MoveCompleted, dst.Epoch, nil
	}
	if src.Lifecycle == organization.LifecycleMoved {
		return "", 0, fmt.Errorf("move: recover: organization %s is moved out of the source, and the target does not hold it", in.Org)
	}
	if err := mv.rollback(ctx, src.Epoch); err != nil {
		return "", 0, fmt.Errorf("move: recover: roll back: %w", err)
	}
	mv.log.InfoContext(ctx, "move: recovered, rolled back", slog.Int64("epoch", src.Epoch))
	return MoveRolledBack, src.Epoch, nil
}

// open connects to both sides and checks they are distinct and alike.
func (mv *mover) open(ctx context.Context) error {
	src, dst := mv.in.Source, mv.in.Target
	if moveDSN(src) == moveDSN(dst) {
		return errors.New("move: the source and target databases are the same")
	}
	srcMode, err := ingestModes(src)
	if err != nil {
		return err
	}
	dstMode, err := ingestModes(dst)
	if err != nil {
		return err
	}
	mode := srcMode(mv.in.Org)
	if mode != dstMode(mv.in.Org) {
		return fmt.Errorf("move: the organization ingests in %s mode in the source and %s mode in the target", mode, dstMode(mv.in.Org))
	}
	for _, side := range []struct {
		cfg  config.Config
		name string
		pool **pgxpool.Pool
		st   **store.Store
	}{{src, "source", &mv.src, &mv.srcStore}, {dst, "target", &mv.dst, &mv.dstStore}} {
		pool, err := openPool(ctx, moveDSN(side.cfg), poolOptions{MaxConns: 4, Name: "move-" + side.name}, mv.tp, mv.mp)
		if err != nil {
			return fmt.Errorf("move: %s: %w", side.name, err)
		}
		mv.closers = append(mv.closers, func() error { pool.Close(); return nil })
		if err := store.CheckSchema(ctx, pool); err != nil {
			return fmt.Errorf("move: %s: %w", side.name, err)
		}
		*side.pool, *side.st = pool, store.New(pool)
	}
	mv.m = store.Move{Org: mv.in.Org}
	if src.EventStoreSchema != dst.EventStoreSchema {
		return fmt.Errorf("move: TANVO_EVENTSTORE_SCHEMA differs: %q in the source, %q in the target", src.EventStoreSchema, dst.EventStoreSchema)
	}
	mv.m.Schemas = []string{src.EventStoreSchema}
	if err := mv.openClickHouse(ctx, mode); err != nil {
		return err
	}
	return mv.openBlobs()
}

// openClickHouse connects to both ClickHouse databases, when the source
// has one.
func (mv *mover) openClickHouse(ctx context.Context, mode ingest.Mode) error {
	src, dst := mv.in.Source, mv.in.Target
	if src.ClickHouseURL == "" {
		return nil
	}
	if dst.ClickHouseURL == "" {
		if mode == ingest.ModeKafka {
			return errors.New("move: the organization's events are in ClickHouse, and the target has none")
		}
		mv.log.WarnContext(ctx, "move: the target has no ClickHouse; the organization's ClickHouse rows stay behind")
		return nil
	}
	srcOpts, err := ch.ParseDSN(src.ClickHouseURL)
	if err != nil {
		return fmt.Errorf("move: source TANVO_CLICKHOUSE_URL: %w", err)
	}
	dstOpts, err := ch.ParseDSN(dst.ClickHouseURL)
	if err != nil {
		return fmt.Errorf("move: target TANVO_CLICKHOUSE_URL: %w", err)
	}
	if mv.in.ClickHouseSource == "" && srcOpts.Auth.Database == dstOpts.Auth.Database {
		return errors.New("move: the source and target ClickHouse databases are the same (set the source's address as the target reaches it)")
	}
	mv.chSource = clickhouse.MoveSource{
		Database: srcOpts.Auth.Database, Addr: mv.in.ClickHouseSource,
		User: srcOpts.Auth.Username, Password: srcOpts.Auth.Password, Secure: mv.in.ClickHouseSecure,
	}
	for _, side := range []struct {
		url string
		st  **clickhouse.Store
	}{{src.ClickHouseURL, &mv.srcCH}, {dst.ClickHouseURL, &mv.dstCH}} {
		conn, err := openClickHouse(ctx, side.url)
		if err != nil {
			return fmt.Errorf("move: %w", err)
		}
		mv.closers = append(mv.closers, conn.Close)
		*side.st = clickhouse.New(conn, clickhouse.WithTracerProvider(mv.tp))
	}
	return nil
}

// sameBlobStore tells whether two configurations store blobs in the same
// place, which a move leaves as it is.
func sameBlobStore(a, b config.Config) bool {
	if a.BlobBackend != b.BlobBackend {
		return false
	}
	if a.BlobBackend == config.BlobLocal {
		return a.BlobLocalRoot == b.BlobLocalRoot
	}
	return a.BlobEndpoint == b.BlobEndpoint && a.BlobBucket == b.BlobBucket && a.BlobPrefix == b.BlobPrefix
}

// openBlobs opens both blob stores, unless the source has none or both
// share it.
func (mv *mover) openBlobs() error {
	src, dst := mv.in.Source, mv.in.Target
	if src.BlobBackend == "" || sameBlobStore(src, dst) {
		return nil
	}
	if dst.BlobBackend == "" {
		return errors.New("move: the source stores files, and the target has no blob store")
	}
	for _, side := range []struct {
		cfg config.Config
		m   *blob.Mover
	}{{src, &mv.srcBlobs}, {dst, &mv.dstBlobs}} {
		b, _, closer, err := newBlobBackend(side.cfg, mv.log, mv.tp)
		if err != nil {
			return fmt.Errorf("move: %w", err)
		}
		if closer != nil {
			mv.closers = append(mv.closers, closer.Close)
		}
		m, ok := b.(blob.Mover)
		if !ok {
			return fmt.Errorf("move: blob backend %q cannot list its objects", side.cfg.BlobBackend)
		}
		*side.m = m
	}
	return nil
}

func (mv *mover) placement(ctx context.Context, st *store.Store) (organization.Placement, error) {
	return (&cellOrganizations{tx: st}).Placement(ctx, mv.in.Org)
}

// run carries out the move from the source's epoch.
func (mv *mover) run(ctx context.Context, epoch int64) (MoveReport, error) {
	in, m, log := mv.in, mv.m, mv.log
	rep := MoveReport{Blobs: -1}

	// 1. Copy.
	if err := mv.ensurePartitions(ctx); err != nil {
		return rep, err
	}
	if err := m.PrepareExport(ctx, mv.src); err != nil {
		return rep, err
	}
	if _, err := m.CopyUsers(ctx, mv.src, mv.dst); err != nil {
		return rep, err
	}
	if err := m.StartImport(ctx, mv.dst, cmp.Or(in.SourceConninfo, moveDSN(in.Source))); err != nil {
		return rep, err
	}
	log.InfoContext(ctx, "move: replication started")
	if err := mv.copyFiles(ctx, &rep); err != nil {
		return rep, err
	}

	// 2. Catch up.
	copying, cancelCopy := context.WithTimeout(ctx, in.CopyTimeout)
	defer cancelCopy()
	if err := m.WaitSynced(copying, mv.src, mv.dst, in.Poll); err != nil {
		return rep, err
	}
	log.InfoContext(ctx, "move: initial copy done")

	// 3. Cut over.
	paused := time.Now()
	if _, err := setOrganizationState(ctx, mv.srcStore, in.Org, organization.LifecycleReadOnly, 0); err != nil {
		return rep, err
	}
	log.InfoContext(ctx, "move: read-only")
	cut, cancel := context.WithTimeout(ctx, in.Timeout)
	defer cancel()
	// The servers read the placement again within its TTL; a write
	// admitted before then commits within it too.
	if err := sleepCtx(cut, 2*auth.DefaultPlacementTTL); err != nil {
		return rep, err
	}
	if err := mv.waitIngestion(cut, paused); err != nil {
		return rep, err
	}
	if err := mv.waitJobs(cut); err != nil {
		return rep, err
	}
	if err := m.WaitCaughtUp(cut, mv.src, in.Poll); err != nil {
		return rep, err
	}
	if err := mv.copyFiles(cut, &rep); err != nil {
		return rep, err
	}
	if err := m.FinishImport(cut, mv.dst); err != nil {
		return rep, err
	}
	if err := m.AdvanceSequences(cut, mv.src, mv.dst); err != nil {
		return rep, err
	}
	users, err := m.CopyUsers(cut, mv.src, mv.dst)
	if err != nil {
		return rep, err
	}
	rep.Users = users
	if rep.Rows, err = mv.compareRows(cut); err != nil {
		return rep, err
	}
	if rep.Jobs, err = jobs.MoveJobs(cut, mv.src, mv.dst, in.Source.JobsSchema, in.Target.JobsSchema, in.Org); err != nil {
		return rep, err
	}
	rep.Epoch = epoch + 1
	if _, err := setOrganizationState(cut, mv.dstStore, in.Org, organization.LifecycleActive, rep.Epoch); err != nil {
		return rep, err
	}
	// The target owns the organization from here on: a failure leaves the
	// source as it is, to be marked moved again.
	if _, err := setOrganizationState(context.WithoutCancel(ctx), mv.srcStore, in.Org, organization.LifecycleMoved, rep.Epoch); err != nil {
		return rep, errors.Join(errSwitched, err)
	}
	rep.Pause = time.Since(paused)
	log.InfoContext(ctx, "move: switched", slog.Int64("epoch", rep.Epoch), slog.Duration("pause", rep.Pause))
	if err := m.DropExport(context.WithoutCancel(ctx), mv.src); err != nil {
		log.WarnContext(ctx, "move: drop the publication and slot", slog.Any("error", err))
	}
	return rep, nil
}

// errSwitched marks a failure after the target took the organization
// over, which no rollback undoes.
var errSwitched = errors.New("move: the organization is active in the target; mark it moved in the source (tanvo admin org set-state)")

// ensurePartitions creates in the target the monthly event partitions of
// the organization's events in the source, through next month.
func (mv *mover) ensurePartitions(ctx context.Context) error {
	schema := mv.in.Source.EventStoreSchema
	var lo, hi *time.Time
	q := fmt.Sprintf(`SELECT min("timestamp"), max("timestamp") FROM %s.events WHERE organization_id = $1`, pgx.Identifier{schema}.Sanitize())
	if err := mv.src.QueryRow(ctx, q, mv.in.Org.String()).Scan(&lo, &hi); err != nil {
		return fmt.Errorf("move: event partitions: %w", err)
	}
	now := time.Now().UTC()
	from, to := now, now.AddDate(0, 1, 0)
	if lo != nil && lo.Before(from) {
		from = *lo
	}
	if hi != nil && hi.After(to) {
		to = *hi
	}
	if _, err := mv.dst.Exec(ctx, fmt.Sprintf("SELECT %s.events_create_partitions($1, $2)", pgx.Identifier{schema}.Sanitize()), from, to); err != nil {
		return fmt.Errorf("move: event partitions: %w", err)
	}
	return nil
}

// copyFiles copies the organization's blobs and ClickHouse rows; the
// cut-over copies again what was added meanwhile.
func (mv *mover) copyFiles(ctx context.Context, rep *MoveReport) error {
	if mv.srcBlobs != nil {
		n, err := blob.CopyOrganization(ctx, mv.srcBlobs, mv.dstBlobs, mv.in.Org)
		if err != nil {
			return fmt.Errorf("move: %w", err)
		}
		rep.Blobs = n
	}
	if mv.dstCH != nil {
		events, err := mv.dstCH.CopyOrganization(ctx, mv.chSource, mv.in.Org)
		if err != nil {
			return fmt.Errorf("move: %w", err)
		}
		rep.Events = events
	}
	return nil
}

// waitIngestion waits until the organization's events received through
// Kafka before at are stored (architecture §7.1).
func (mv *mover) waitIngestion(ctx context.Context, at time.Time) error {
	cfg := mv.in.Source
	modeOf, err := ingestModes(cfg)
	if err != nil {
		return err
	}
	if modeOf(mv.in.Org) != ingest.ModeKafka {
		return nil
	}
	cl, err := newKafkaClient(cfg, kafkaTelemetry{tp: mv.tp, mp: mv.mp, propagator: propagation.TraceContext{}}, "")
	if err != nil {
		return fmt.Errorf("move: %w", err)
	}
	defer cl.Close()
	b, err := kafka.NewBarrier(kafka.BarrierConfig{
		Admin: kadm.NewClient(cl), Topics: topics(cfg),
		EnrichGroup: group(cfg, "enrich"), WriteGroup: group(cfg, "write"),
	})
	if err != nil {
		return fmt.Errorf("move: %w", err)
	}
	for {
		ok, err := b.Reached(ctx, at)
		if err != nil {
			mv.log.WarnContext(ctx, "move: ingestion barrier", slog.Any("error", err))
		}
		if ok {
			return nil
		}
		if err := sleepCtx(ctx, mv.in.Poll); err != nil {
			return fmt.Errorf("move: waiting for the ingestion of the events received before %s: %w", at.Format(time.RFC3339), err)
		}
	}
}

// waitJobs waits until none of the organization's jobs runs in the
// source; read-only, it starts none.
func (mv *mover) waitJobs(ctx context.Context) error {
	for {
		n, err := jobs.RunningJobs(ctx, mv.src, mv.in.Source.JobsSchema, mv.in.Org)
		if err != nil {
			return fmt.Errorf("move: %w", err)
		}
		if n == 0 {
			return nil
		}
		if err := sleepCtx(ctx, mv.in.Poll); err != nil {
			return fmt.Errorf("move: waiting for %d running jobs: %w", n, err)
		}
	}
}

// compareRows checks that the target holds as many of the organization's
// rows as the source, table by table.
func (mv *mover) compareRows(ctx context.Context) (map[string]int64, error) {
	want, err := mv.m.RowCounts(ctx, mv.src)
	if err != nil {
		return nil, err
	}
	got, err := mv.m.RowCounts(ctx, mv.dst)
	if err != nil {
		return nil, err
	}
	if !maps.Equal(got, want) {
		return nil, fmt.Errorf("move: the target's rows differ from the source's: got = %v, want = %v", got, want)
	}
	return want, nil
}

// rollback undoes a move that failed before the switch: the copy is
// deleted from the target and the organization is active at its epoch in
// the source again.
func (mv *mover) rollback(ctx context.Context, epoch int64) error {
	var errs []error
	if p, err := mv.placement(ctx, mv.dstStore); err == nil && p.Epoch > epoch {
		return errSwitched
	}
	errs = append(errs, mv.m.FinishImport(ctx, mv.dst), mv.m.DropExport(ctx, mv.src))
	if _, err := mv.m.DeleteRows(ctx, mv.dst); err != nil {
		errs = append(errs, err)
	}
	if mv.dstCH != nil {
		errs = append(errs, mv.dstCH.DeleteOrganization(ctx, mv.in.Org))
	}
	if mv.dstBlobs != nil {
		_, err := blob.DeleteOrganization(ctx, mv.dstBlobs, mv.in.Org)
		errs = append(errs, err)
	}
	if _, err := setOrganizationState(ctx, mv.srcStore, mv.in.Org, organization.LifecycleActive, epoch); err != nil && !errors.Is(err, core.ErrNotFound) {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// PurgeReport is what [PurgeOrganization] deleted.
type PurgeReport struct {
	// Rows counts the PostgreSQL rows deleted.
	Rows int64
	// Blobs counts the objects deleted.
	Blobs int
}

// PurgeOrganization deletes a moved organization's rows, ClickHouse rows
// and blobs from the installation of cfg (cloud §7.4 step 4), after its
// retention period. The organization must be moved out.
func PurgeOrganization(ctx context.Context, cfg config.Config, org core.OrganizationID, log *slog.Logger, tp trace.TracerProvider, mp metric.MeterProvider) (rep PurgeReport, err error) {
	pool, err := openPool(ctx, moveDSN(cfg), poolOptions{MaxConns: 2, Name: "purge"}, tp, mp)
	if err != nil {
		return PurgeReport{}, err
	}
	defer pool.Close()
	if err := store.CheckSchema(ctx, pool); err != nil {
		return PurgeReport{}, fmt.Errorf("purge: %w", err)
	}
	p, err := (&cellOrganizations{tx: store.New(pool)}).Placement(ctx, org)
	if err != nil {
		return PurgeReport{}, fmt.Errorf("purge: %w", err)
	}
	if p.Lifecycle != organization.LifecycleMoved {
		return PurgeReport{}, fmt.Errorf("purge: organization %s is %s, not moved", org, p.Lifecycle)
	}
	if cfg.ClickHouseURL != "" {
		conn, err := openClickHouse(ctx, cfg.ClickHouseURL)
		if err != nil {
			return PurgeReport{}, err
		}
		defer conn.Close()
		if err := clickhouse.New(conn).DeleteOrganization(ctx, org); err != nil {
			return PurgeReport{}, err
		}
	}
	if cfg.BlobBackend != "" {
		b, _, closer, err := newBlobBackend(cfg, log, tp)
		if err != nil {
			return PurgeReport{}, err
		}
		if closer != nil {
			defer closeQuietly(closer)
		}
		if m, ok := b.(blob.Mover); ok {
			if rep.Blobs, err = blob.DeleteOrganization(ctx, m, org); err != nil {
				return rep, err
			}
		}
	}
	// The rows go last: the organization's moved state guards the rest.
	rep.Rows, err = (store.Move{Org: org, Schemas: []string{cfg.EventStoreSchema}}).DeleteRows(ctx, pool)
	return rep, err
}

func closeQuietly(c io.Closer) { _ = c.Close() }

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
