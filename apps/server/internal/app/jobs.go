package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/riverqueue/rivercontrib/otelriver"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/tanvoxyz/tanvo/apps/server/internal/config"
	"github.com/tanvoxyz/tanvo/apps/server/internal/logctx"
	"github.com/tanvoxyz/tanvo/apps/server/internal/rpc"
	"github.com/tanvoxyz/tanvo/libs/auth"
	"github.com/tanvoxyz/tanvo/libs/billing"
	"github.com/tanvoxyz/tanvo/libs/billing/exports"
	"github.com/tanvoxyz/tanvo/libs/billing/invoicing"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/export"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/eventstore/clickhouse"
	"github.com/tanvoxyz/tanvo/libs/jobs"
	"github.com/tanvoxyz/tanvo/libs/mail"
	"github.com/tanvoxyz/tanvo/libs/webhooks"
)

// jobHandlers are the services whose jobs the worker role runs.
type jobHandlers struct {
	webhooks *webhooks.Dispatcher
	tx       port.Transactor
	stores   *EventStores
	mp       metric.MeterProvider
	// clock gives the current instant to the jobs that read it; nil
	// means the system clock.
	clock core.Clock
	// blobs stores the export files; nil leaves the exports processing.
	blobs port.BlobStore
	// composer and sender email the completed exports.
	composer *mail.Composer
	sender   mail.Sender
	// bucketLimits bound the usage bucket definitions.
	bucketLimits billing.UsageBucketLimits
	log          *slog.Logger
}

// sweepLimit is the number of due webhook deliveries a sweep enqueues.
const sweepLimit = 1000

// newRegistry registers the job kinds this server can run. Only kinds
// whose service is wired are registered; the periodic schedule of
// libs/jobs leaves out the clock kinds without a handler.
func newRegistry(h jobHandlers) (*jobs.Registry, error) {
	reg := jobs.NewRegistry()
	for _, register := range []func(*jobs.Registry) error{h.registerWebhooks, h.registerAPIKeyUsage, h.registerUsageBuckets, h.registerAccessPurges, h.registerExports, h.registerReEnrichment} {
		if err := register(reg); err != nil {
			return nil, err
		}
	}
	return reg, nil
}

// registerWebhooks registers the outgoing webhook kinds: the fan-out and
// the attempts, the retention clock job and its per-organization purges,
// and the sweep of due deliveries without a job.
func (h jobHandlers) registerWebhooks(reg *jobs.Registry) error {
	d := h.webhooks
	if err := jobs.Register(reg, jobs.Kind{Name: webhooks.KindFanOut},
		jobs.HandlerFunc[webhooks.EventArgs](func(ctx context.Context, j *jobs.Job[webhooks.EventArgs]) error {
			return d.FanOut(ctx, j.OrganizationID, j.Args)
		})); err != nil {
		return err
	}
	// A delivery attempt that fails is recorded and its next attempt is
	// enqueued by the dispatcher, with the backoff of the delivery; the
	// job itself fails only when the worker stops or the database fails.
	if err := jobs.Register(reg, jobs.Kind{Name: webhooks.KindDeliver},
		jobs.HandlerFunc[webhooks.DeliveryArgs](func(ctx context.Context, j *jobs.Job[webhooks.DeliveryArgs]) error {
			return d.Deliver(ctx, j.OrganizationID, j.Args)
		})); err != nil {
		return err
	}
	// Retention runs per organization, under its row-level security
	// scope: the clock job dispatches the purges.
	if err := jobs.Register(reg, jobs.Kind{Name: jobs.KindCleanWebhooks},
		jobs.HandlerFunc[struct{}](func(ctx context.Context, j *jobs.Job[struct{}]) error {
			n, err := d.DispatchPurges(ctx, j.ScheduledAt)
			if err != nil {
				return err
			}
			slog.InfoContext(ctx, "webhooks: dispatched purges", "organizations", n)
			return nil
		})); err != nil {
		return err
	}
	if err := jobs.Register(reg, jobs.Kind{Name: webhooks.KindPurge},
		jobs.HandlerFunc[webhooks.PurgeArgs](func(ctx context.Context, j *jobs.Job[webhooks.PurgeArgs]) error {
			n, err := d.Purge(ctx, j.OrganizationID, j.Args)
			if err != nil {
				return err
			}
			slog.InfoContext(ctx, "webhooks: purged deliveries", "count", n)
			return nil
		})); err != nil {
		return err
	}
	return jobs.Register(reg, jobs.Kind{Name: jobs.KindSweepWebhooks},
		jobs.HandlerFunc[struct{}](func(ctx context.Context, _ *jobs.Job[struct{}]) error {
			n, err := d.Sweep(ctx, sweepLimit)
			if err != nil {
				return err
			}
			if n > 0 {
				slog.WarnContext(ctx, "webhooks: enqueued due deliveries without a job", "count", n)
			}
			return nil
		}))
}

// registerExports registers the data export jobs: the listing of an
// export's documents into parts, the rendering of each part and the
// combination of the parts into the file, written to the blob store, and
// the email of the completed export (lago DataExportMailer#completed).
// Without a blob store, the combination only logs that the file is not
// written.
func (h jobHandlers) registerExports(reg *jobs.Registry) error {
	var clock core.Clock = core.SystemClock{}
	if h.clock != nil {
		clock = h.clock
	}
	svc := exports.New(&kernel.Deps{
		Tx: h.tx, Clock: clock, IDs: core.UUIDv7Generator{}, Webhooks: &webhooks.Emitter{Tx: h.tx},
	}, h.blobs, rpc.ExportFilters())
	if err := jobs.Register(reg, jobs.Kind{Name: exports.JobExportResources},
		jobs.HandlerFunc[exports.ExportArgs](func(ctx context.Context, j *jobs.Job[exports.ExportArgs]) error {
			_, err := svc.ExportResources(ctx, j.OrganizationID, j.Args.DataExportID, exports.BatchSize)
			return err
		})); err != nil {
		return err
	}
	if err := jobs.Register(reg, jobs.Kind{Name: exports.JobProcessPart},
		jobs.HandlerFunc[exports.PartArgs](func(ctx context.Context, j *jobs.Job[exports.PartArgs]) error {
			_, err := svc.ProcessPart(ctx, j.OrganizationID, j.Args.DataExportPartID)
			return err
		})); err != nil {
		return err
	}
	if err := jobs.Register(reg, jobs.Kind{Name: exports.JobCombineParts},
		jobs.HandlerFunc[exports.ExportArgs](func(ctx context.Context, j *jobs.Job[exports.ExportArgs]) error {
			_, err := svc.CombineParts(ctx, j.OrganizationID, j.Args.DataExportID)
			if errors.Is(err, exports.ErrNoBlobStore) {
				// Retrying cannot help: the export stays processing.
				slog.WarnContext(ctx, "exports: no blob store, the file is not written", "data_export_id", j.Args.DataExportID.String())
				return nil
			}
			return err
		})); err != nil {
		return err
	}
	return jobs.Register(reg, jobs.Kind{Name: exports.JobSendCompletedEmail, MaxAttempts: 1, Retry: emailRetry()},
		jobs.HandlerFunc[exports.ExportArgs](func(ctx context.Context, j *jobs.Job[exports.ExportArgs]) error {
			return h.sendExportEmail(ctx, svc, j.OrganizationID, j.Args.DataExportID)
		}))
}

// sendExportEmail emails the requester of export id its file link.
func (h jobHandlers) sendExportEmail(ctx context.Context, svc *exports.Service, org core.OrganizationID, id core.DataExportID) error {
	if h.composer == nil {
		return nil
	}
	e, err := svc.CompletedEmail(ctx, org, id)
	if err != nil || e == nil {
		return permanentDomain(err)
	}
	m, err := h.composer.DataExportCompleted(mail.DataExportEmail{
		UserEmail: e.UserEmail, ResourceType: string(e.Export.ResourceType),
		Completed: e.Export.Status == export.StatusCompleted, Expired: e.Export.Expired(clockOf(h.clock).Now()),
		FileURL: e.FileURL, Filename: e.Export.Filename(),
	})
	if errors.Is(err, mail.ErrSkipped) {
		slog.InfoContext(ctx, "mail: skipped", "template", string(mail.KindDataExportCompleted), "reason", err.Error())
		return nil
	}
	if err != nil {
		return permanentDomain(err)
	}
	return h.sender.Send(ctx, m)
}

// clockOf returns c, or the system clock when nil.
func clockOf(c core.Clock) core.Clock {
	if c == nil {
		return core.SystemClock{}
	}
	return c
}

// registerAPIKeyUsage registers the API key usage clock job and its
// per-organization jobs, which move the uses the API role recorded to the
// keys' last_used_at.
func (h jobHandlers) registerAPIKeyUsage(reg *jobs.Registry) error {
	if err := jobs.Register(reg, jobs.Kind{Name: jobs.KindTrackAPIKeyUsage},
		jobs.HandlerFunc[struct{}](func(ctx context.Context, _ *jobs.Job[struct{}]) error {
			_, err := auth.DispatchUsage(ctx, h.tx)
			return err
		})); err != nil {
		return err
	}
	return jobs.Register(reg, jobs.Kind{Name: auth.JobKindApplyAPIKeyUsage},
		jobs.HandlerFunc[struct{}](func(ctx context.Context, j *jobs.Job[struct{}]) error {
			_, err := auth.ApplyUsage(ctx, h.tx, j.OrganizationID)
			return err
		}))
}

// registerUsageBuckets registers the event stores' bucket maintenance:
// the ClickHouse repair, when ClickHouse is configured, the bucket size
// report, which blocks the oversized definitions, and the daily dispatch
// of the sweeps of the definitions nothing reads.
func (h jobHandlers) registerUsageBuckets(reg *jobs.Registry) error {
	if ch := h.stores.ClickHouse(); ch != nil {
		if err := jobs.Register(reg, jobs.Kind{Name: jobs.KindRepairUsageBuckets},
			jobs.HandlerFunc[struct{}](func(ctx context.Context, _ *jobs.Job[struct{}]) error {
				return ch.RepairRecentBuckets(ctx, clickhouse.RepairMargin)
			})); err != nil {
			return err
		}
	}
	report, err := newBucketStatsReport(h.stores, h.bucketLimits.MaxRowsPerBucket, h.mp)
	if err != nil {
		return err
	}
	if err := jobs.Register(reg, jobs.Kind{Name: jobs.KindReportUsageBucketStats},
		jobs.HandlerFunc[struct{}](func(ctx context.Context, _ *jobs.Job[struct{}]) error {
			return report.run(ctx)
		})); err != nil {
		return err
	}
	sweep := bucketSweep{stores: h.stores, tx: h.tx}
	return jobs.Register(reg, jobs.Kind{Name: jobs.KindSweepUsageBuckets},
		jobs.HandlerFunc[struct{}](func(ctx context.Context, j *jobs.Job[struct{}]) error {
			tick := j.ScheduledAt.UTC()
			if h.clock != nil {
				tick = h.clock.Now().UTC()
			}
			n, err := sweep.run(ctx, tick)
			h.log.InfoContext(ctx, "eventstore: dispatched usage bucket sweeps", "organizations", n)
			return err
		}))
}

// stepObserver records the state of the invoice steps the jobs run
// (tax, rendering, syncs, payment) after each attempt; a failure to
// record is logged, never failing the job.
func stepObserver(inv *invoicing.Service, log *slog.Logger) jobs.Observer {
	return func(ctx context.Context, o jobs.Outcome) {
		err := inv.RecordStep(ctx, invoicing.StepAttempt{
			Kind: o.Kind, OrganizationID: o.OrganizationID, Args: o.Args,
			Attempt: o.Attempt, Err: o.Err, Final: o.Final,
		})
		if err != nil {
			log.ErrorContext(ctx, "jobs: record invoice step", "kind", o.Kind, "error", err)
		}
	}
}

// newJobs creates the River client of the roles: a working client on
// the configured queues (with the periodic schedule unless disabled) for
// the worker role, an insert-only client otherwise. The jobs of an
// organization that is not active wait or are cancelled ([jobLifecycle]). manualClock works the
// clock queue but schedules no periodic job ([Options.ManualClockJobs]).
// River listens for its notifications on a connection of listener when it
// is not nil (TANVO_DATABASE_DIRECT_URL), of pool otherwise.
func newJobs(pool, listener *pgxpool.Pool, reg *jobs.Registry, cfg config.Config, roles config.Roles, manualClock bool, observer jobs.Observer, placements rpc.PlacementReader, log *slog.Logger, tp trace.TracerProvider, mp metric.MeterProvider) (*jobs.Client, error) {
	jc := jobs.Config{
		Schema:            cfg.JobsSchema,
		Observer:          observer,
		ListenerPool:      listener,
		DisablePeriodic:   cfg.JobsDisablePeriodic,
		FetchCooldown:     cfg.JobsFetchCooldown,
		FetchPollInterval: cfg.JobsFetchPollInterval,
		ClockConcurrency:  cfg.JobsClockConcurrency,
		Logger:            log,
		Middleware: []rivertype.Middleware{
			otelriver.NewMiddleware(&otelriver.MiddlewareConfig{
				TracerProvider:         tp,
				MeterProvider:          mp,
				EnableSemanticMetrics:  true,
				EnableTracePropagation: true,
				DurationUnit:           "s",
			}),
			jobContext(),
			jobLifecycle(placements),
		},
	}
	if cfg.DisableEventsValidation {
		jc.DisabledPeriodic = append(jc.DisabledPeriodic, jobs.KindValidateEvents)
	}
	if manualClock {
		for _, p := range jobs.Schedule() {
			jc.DisabledPeriodic = append(jc.DisabledPeriodic, p.Kind)
		}
	}
	workers, err := cfg.QueueConcurrency()
	if err != nil {
		return nil, fmt.Errorf("jobs: %w", err)
	}
	perShard, err := cfg.ShardConcurrency()
	if err != nil {
		return nil, fmt.Errorf("jobs: %w", err)
	}
	if len(workers) > 0 || len(perShard) > 0 {
		defaults := jobs.DefaultQueues()
		jc.Queues = map[port.Queue]jobs.QueueConfig{}
		for q, n := range workers {
			qc := defaults[q]
			qc.Concurrency = n
			jc.Queues[q] = qc
		}
		for q, n := range perShard {
			qc, ok := jc.Queues[q]
			if !ok {
				qc = defaults[q]
			}
			qc.ShardConcurrency = n
			jc.Queues[q] = qc
		}
	}
	if roles.Has(config.RoleWorker) {
		jc.Work = cfg.Queues()
	}
	c, err := jobs.New(pool, reg, jc)
	if err != nil {
		return nil, fmt.Errorf("jobs: %w", err)
	}
	return c, nil
}

// jobContext puts the job's organization, id and kind on its span and on
// the logs of its work. The organization is read from the arguments
// envelope of libs/jobs ({"org": …}); periodic jobs have none.
func jobContext() rivertype.Middleware {
	return river.WorkerMiddlewareFunc(func(ctx context.Context, job *rivertype.JobRow, doInner func(context.Context) error) error {
		attrs := []slog.Attr{slog.String("job.id", strconv.FormatInt(job.ID, 10)), slog.String("job.kind", job.Kind)}
		var env struct {
			Org core.OrganizationID `json:"org"`
		}
		if json.Unmarshal(job.EncodedArgs, &env) == nil && !env.Org.IsZero() {
			attrs = append(attrs, slog.String(logctx.OrganizationKey, env.Org.String()))
			trace.SpanFromContext(ctx).SetAttributes(attribute.String(logctx.OrganizationKey, env.Org.String()))
		}
		return doInner(logctx.With(ctx, attrs...))
	})
}

// LifecycleSnooze is how long a job of a read-only organization waits
// before it is tried again.
const LifecycleSnooze = time.Minute

// jobLifecycle holds the jobs of the organizations that are not active (a
// Tanvo addition, cloud §7.2): a read-only organization's jobs are
// snoozed for [LifecycleSnooze] without spending an attempt, a moved
// organization's are cancelled, the organization's new cell holding its
// copy. Jobs without an organization, and those of an organization this
// cell does not know, run.
func jobLifecycle(p rpc.PlacementReader) rivertype.Middleware {
	return river.WorkerMiddlewareFunc(func(ctx context.Context, job *rivertype.JobRow, doInner func(context.Context) error) error {
		var env struct {
			Org core.OrganizationID `json:"org"`
		}
		if json.Unmarshal(job.EncodedArgs, &env) != nil || env.Org.IsZero() {
			return doInner(ctx)
		}
		pl, err := p.Get(ctx, env.Org)
		if errors.Is(err, core.ErrNotFound) {
			return doInner(ctx)
		}
		if err != nil {
			return fmt.Errorf("jobs: read the placement: %w", err)
		}
		switch pl.OrDefault().Lifecycle {
		case organization.LifecycleMoved:
			return river.JobCancel(fmt.Errorf("organization %s has moved to another cell", env.Org))
		case organization.LifecycleReadOnly:
			return river.JobSnooze(LifecycleSnooze)
		}
		return doInner(ctx)
	})
}

// jobInserter is the store's JobInserter: it inserts the jobs with the
// River client in the store's transaction, so that they commit with it.
func jobInserter(client func() *jobs.Client) func(ctx context.Context, tx pgx.Tx, js []port.Job) error {
	return func(ctx context.Context, tx pgx.Tx, js []port.Job) error {
		if len(js) == 0 {
			return nil
		}
		c := client()
		if c == nil {
			return fmt.Errorf("jobs: enqueue %s before the job client is ready: %w", js[0].Kind, core.ErrInvalidValue)
		}
		return c.InsertTx(ctx, tx, js)
	}
}
