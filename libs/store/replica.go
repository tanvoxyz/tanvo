package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// Read replicas with writer pinning are a Tanvo addition.

// pgReadOnlyTransaction is the error of a write in a read-only transaction.
const pgReadOnlyTransaction = "25006"

// lagCheckInterval is how long the store trusts a measure of the replica's
// lag.
const lagCheckInterval = time.Second

// lagCheckTimeout bounds a measure of the replica's lag.
const lagCheckTimeout = 2 * time.Second

// lagSQL measures how far, in seconds, the replica's replay trails the WAL
// it received: 0 when it replayed all of it (or is no standby), the age of
// its last replayed transaction otherwise, +Inf when it replayed none.
const lagSQL = `SELECT CASE
	WHEN NOT pg_is_in_recovery() OR pg_last_wal_receive_lsn() = pg_last_wal_replay_lsn() THEN 0
	ELSE COALESCE(EXTRACT(EPOCH FROM now() - pg_last_xact_replay_timestamp())::float8, 'Infinity')
END`

// replica is a read replica of the primary and the last measure of its
// lag.
type replica struct {
	pool   *pgxpool.Pool
	maxLag time.Duration
	// measuring serializes the measures; the transactions that find it
	// taken use the last one.
	measuring sync.Mutex
	// checked is when the last measure ended, in Unix nanoseconds; usable
	// is whether it found the lag within maxLag.
	checked atomic.Int64
	usable  atomic.Bool
}

// WithReplica runs the transactions of the contexts marked
// [port.ReadOnly] on pool, a read replica of the primary, as read-only
// transactions, while the replica's replay trails the WAL it received by
// at most maxLag (measured at most every second; the primary serves them
// while it trails further or does not answer). A write there fails with
// [port.ErrReadOnly]. pool should be configured by [ConfigurePool].
func WithReplica(pool *pgxpool.Pool, maxLag time.Duration) Option {
	return func(s *Store) {
		if pool != nil {
			s.replica = &replica{pool: pool, maxLag: maxLag}
		}
	}
}

// readPool returns the pool of a transaction in ctx and whether it is the
// replica's.
func (s *Store) readPool(ctx context.Context) (*pgxpool.Pool, bool) {
	r := s.replica
	if r == nil || !port.IsReadOnly(ctx) || !r.ready(ctx, s.log) {
		return s.pool, false
	}
	return r.pool, true
}

// ready reports whether the replica's lag, measured at most every
// lagCheckInterval, is within its bound.
func (r *replica) ready(ctx context.Context, log *slog.Logger) bool {
	if time.Since(time.Unix(0, r.checked.Load())) < lagCheckInterval || !r.measuring.TryLock() {
		return r.usable.Load()
	}
	defer r.measuring.Unlock()
	if time.Since(time.Unix(0, r.checked.Load())) < lagCheckInterval {
		return r.usable.Load()
	}
	lag, err := r.lag(ctx)
	usable := err == nil && lag <= r.maxLag
	if err != nil && ctx.Err() == nil {
		log.WarnContext(ctx, "store: measure the replica's lag", slog.Any("error", err))
	}
	if usable != r.usable.Load() {
		log.InfoContext(ctx, "store: replica", slog.Bool("usable", usable), slog.Duration("lag", lag))
	}
	r.usable.Store(usable)
	r.checked.Store(time.Now().UnixNano())
	return usable
}

func (r *replica) lag(ctx context.Context) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lagCheckTimeout)
	defer cancel()
	var secs float64
	if err := r.pool.QueryRow(ctx, lagSQL).Scan(&secs); err != nil {
		return 0, fmt.Errorf("store: replica lag: %w", err)
	}
	if math.IsInf(secs, 1) || secs > math.MaxInt64/float64(time.Second) {
		return time.Duration(math.MaxInt64), nil
	}
	return time.Duration(secs * float64(time.Second)), nil
}

// readOnlyViolation reports whether err is a write in a read-only
// transaction.
func readOnlyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgReadOnlyTransaction
}
