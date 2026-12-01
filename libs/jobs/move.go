package jobs

import (
	"cmp"
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tanvoxyz/tanvo/libs/core"
)

// movedStates are the states of the jobs an organization's move carries
// to the target: those not started yet or waiting for a retry.
const movedStates = "'available', 'scheduled', 'retryable', 'pending'"

// movedColumns are the river_job columns a moved job keeps; the target
// gives it a new ID.
const movedColumns = "args, attempt, attempted_at, attempted_by, created_at, errors, kind, max_attempts, metadata, priority, queue, scheduled_at, state, tags, unique_key, unique_states"

// RunningJobs counts org's jobs running in River's schema of pool (""
// is [DefaultSchema]); a move's cut-over waits for none, the organization
// being read-only so that no job starts.
func RunningJobs(ctx context.Context, pool *pgxpool.Pool, schema string, org core.OrganizationID) (int, error) {
	var n int
	q := fmt.Sprintf("SELECT count(*) FROM %s.river_job WHERE state = 'running' AND args->>'org' = $1", pgx.Identifier{cmp.Or(schema, DefaultSchema)}.Sanitize())
	if err := pool.QueryRow(ctx, q, org.String()).Scan(&n); err != nil {
		return 0, fmt.Errorf("jobs: running jobs: %w", err)
	}
	return n, nil
}

// MoveJobs moves org's jobs not finished yet from River's schema of src
// to that of dst, keeping their kind, arguments, queue, schedule,
// attempts and unique key; a job whose unique key dst already holds is
// dropped. The queues and their shards are the same in every
// installation ([DefaultQueues]), so the moved jobs stay in their queue.
// The source's jobs are deleted after the target committed its copy; it
// returns the number of jobs moved.
func MoveJobs(ctx context.Context, src, dst *pgxpool.Pool, srcSchema, dstSchema string, org core.OrganizationID) (int, error) {
	from := pgx.Identifier{cmp.Or(srcSchema, DefaultSchema)}.Sanitize() + ".river_job"
	to := pgx.Identifier{cmp.Or(dstSchema, DefaultSchema)}.Sanitize() + ".river_job"
	var n int
	err := pgx.BeginFunc(ctx, src, func(stx pgx.Tx) error {
		var rows []byte
		err := stx.QueryRow(ctx, fmt.Sprintf(`
			WITH moved AS (
				DELETE FROM %s WHERE state IN (%s) AND args->>'org' = $1 RETURNING *
			) SELECT count(*), COALESCE(json_agg(moved), '[]') FROM moved`, from, movedStates), org.String()).Scan(&n, &rows)
		if err != nil {
			return fmt.Errorf("take: %w", err)
		}
		if n == 0 {
			return nil
		}
		_, err = dst.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s (%s) SELECT %s FROM json_populate_recordset(NULL::%s, $1)
			ON CONFLICT DO NOTHING`, to, movedColumns, movedColumns, to), rows)
		if err != nil {
			return fmt.Errorf("insert: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("jobs: move jobs of %s: %w", org, err)
	}
	return n, nil
}
