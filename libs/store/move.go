package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tanvoxyz/tanvo/libs/core"
)

// excludedMoveTables are the tables with organization_id a move does not
// copy: the outbox holds jobs not yet in the queue, which the cut-over
// waits for.
var excludedMoveTables = []string{"job_outbox"}

// Move moves an organization between two installations (cloud §7.4)
// through PostgreSQL logical replication: the source publishes the
// organization's rows of every tenant table with a row filter, and the
// target subscribes. Its methods take pools connected as a role that owns
// the tables and may replicate (the superuser of a self-hosted server, the
// owner role of a cell), not the application role.
type Move struct {
	// Org is the organization moved.
	Org core.OrganizationID
	// Schemas are the schemas besides public whose tables with an
	// organization_id column move too, such as the PostgreSQL event
	// store's; both sides have them.
	Schemas []string
}

// Name is the name of the publication, replication slot and subscription
// of the move.
func (m Move) Name() string {
	return "tanvo_move_" + strings.ReplaceAll(m.Org.String(), "-", "")
}

// moveTable is a table a move copies.
type moveTable struct {
	schema, name string
	// column is the organization's column: organization_id, or id for
	// organizations.
	column string
	// keyed tells whether the replica identity (the primary key) holds
	// column, as the row filter of updates and deletes requires.
	keyed bool
}

// ident is the table's quoted name.
func (t moveTable) ident() string { return pgx.Identifier{t.schema, t.name}.Sanitize() }

// key names the table in row counts: its name in public, schema.name
// elsewhere.
func (t moveTable) key() string {
	if t.schema == "public" {
		return t.name
	}
	return t.schema + "." + t.name
}

// filter is the condition selecting the organization's rows; the ID is a
// UUID, so that it is a literal of the column's type, uuid or text.
func (t moveTable) filter(org core.OrganizationID) string {
	return fmt.Sprintf("%s = '%s'", pgx.Identifier{t.column}.Sanitize(), org)
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// schemas are the move's schemas, public first.
func (m Move) schemas() []string { return append([]string{"public"}, m.Schemas...) }

// tables lists the tables the move copies: the root tables (not the
// partitions) of its schemas with the organization's column.
func (m Move) tables(ctx context.Context, q querier) ([]moveTable, error) {
	rows, err := q.Query(ctx, `
		SELECT n.nspname, c.relname,
			CASE WHEN n.nspname = 'public' AND c.relname = 'organizations' THEN 'id' ELSE 'organization_id' END,
			EXISTS (SELECT 1 FROM pg_index i JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY (i.indkey)
				WHERE i.indrelid = c.oid AND i.indisprimary
					AND a.attname = CASE WHEN n.nspname = 'public' AND c.relname = 'organizations' THEN 'id' ELSE 'organization_id' END)
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = ANY ($1) AND c.relkind IN ('r', 'p') AND NOT c.relispartition
			AND ((n.nspname = 'public' AND c.relname = 'organizations') OR EXISTS (
				SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'organization_id' AND NOT a.attisdropped))
		ORDER BY n.nspname, c.relname`, m.schemas())
	if err != nil {
		return nil, fmt.Errorf("move tables: %w", err)
	}
	var out []moveTable
	for rows.Next() {
		var t moveTable
		if err := rows.Scan(&t.schema, &t.name, &t.column, &t.keyed); err != nil {
			return nil, fmt.Errorf("move tables: %w", err)
		}
		if t.schema != "public" || !slices.Contains(excludedMoveTables, t.name) {
			out = append(out, t)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("move tables: %w", err)
	}
	return out, nil
}

// PrepareExport makes the source publish the organization's rows: a
// publication [Move.Name] of every table filtered on the organization, and
// a logical replication slot of the same name, which keeps the WAL from
// the snapshot on until [Move.DropExport]. A table whose primary key lacks
// the organization column gets REPLICA IDENTITY FULL, as the row filter of
// updates and deletes needs the column. Preparing again does nothing.
func (m Move) PrepareExport(ctx context.Context, source *pgxpool.Pool) error {
	name := m.Name()
	tables, err := m.tables(ctx, source)
	if err != nil {
		return err
	}
	var exists bool
	if err := source.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_publication WHERE pubname = $1)", name).Scan(&exists); err != nil {
		return fmt.Errorf("prepare move export: %w", err)
	}
	if !exists {
		parts := make([]string, len(tables))
		for i, t := range tables {
			if !t.keyed {
				if _, err := source.Exec(ctx, "ALTER TABLE "+t.ident()+" REPLICA IDENTITY FULL"); err != nil {
					return fmt.Errorf("prepare move export: %s: %w", t.key(), err)
				}
			}
			parts[i] = fmt.Sprintf("TABLE %s WHERE (%s)", t.ident(), t.filter(m.Org))
		}
		stmt := fmt.Sprintf("CREATE PUBLICATION %s FOR %s WITH (publish_via_partition_root = true)", pgx.Identifier{name}.Sanitize(), strings.Join(parts, ", "))
		if _, err := source.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("prepare move export: create publication: %w", err)
		}
	}
	if err := source.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_replication_slots WHERE slot_name = $1)", name).Scan(&exists); err != nil {
		return fmt.Errorf("prepare move export: %w", err)
	}
	if !exists {
		if _, err := source.Exec(ctx, "SELECT pg_create_logical_replication_slot($1, 'pgoutput')", name); err != nil {
			return fmt.Errorf("prepare move export: create slot: %w", err)
		}
	}
	return nil
}

// DropExport removes the publication and the slot of
// [Move.PrepareExport], once the target has dropped its subscription (or
// to abandon the move). A slot still in use is waited for up to a minute.
func (m Move) DropExport(ctx context.Context, source *pgxpool.Pool) error {
	name := m.Name()
	deadline := time.Now().Add(time.Minute)
	for {
		var active *bool
		err := source.QueryRow(ctx, "SELECT active FROM pg_replication_slots WHERE slot_name = $1", name).Scan(&active)
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return fmt.Errorf("drop move export: %w", err)
		}
		if active != nil && !*active {
			if _, err := source.Exec(ctx, "SELECT pg_drop_replication_slot($1)", name); err != nil {
				return fmt.Errorf("drop move export: drop slot: %w", err)
			}
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("drop move export: slot %s still in use", name)
		}
		if err := sleep(ctx, 200*time.Millisecond); err != nil {
			return err
		}
	}
	if _, err := source.Exec(ctx, "DROP PUBLICATION IF EXISTS "+pgx.Identifier{name}.Sanitize()); err != nil {
		return fmt.Errorf("drop move export: drop publication: %w", err)
	}
	return nil
}

// CopyUsers copies to target the users of the organization's memberships
// in source, which are not tenant rows: a user the target lacks is
// inserted, one it has under the same ID is updated. A user whose email
// belongs to another user of the target fails the copy with
// [core.ErrConflict].
func (m Move) CopyUsers(ctx context.Context, source, target *pgxpool.Pool) (int, error) {
	var users []byte
	err := source.QueryRow(ctx, `
		SELECT COALESCE(json_agg(u), '[]') FROM users u
		WHERE u.id IN (SELECT m.user_id FROM memberships m WHERE m.organization_id = $1)`, m.Org.UUID()).Scan(&users)
	if err != nil {
		return 0, fmt.Errorf("copy move users: %w", err)
	}
	rows, err := target.Query(ctx, `
		SELECT a.attname FROM pg_attribute a
		WHERE a.attrelid = 'public.users'::regclass AND a.attnum > 0 AND NOT a.attisdropped AND a.attgenerated = ''
		ORDER BY a.attnum`)
	if err != nil {
		return 0, fmt.Errorf("copy move users: %w", err)
	}
	cols, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("copy move users: %w", err)
	}
	quoted := make([]string, len(cols))
	set := make([]string, 0, len(cols))
	for i, c := range cols {
		quoted[i] = pgx.Identifier{c}.Sanitize()
		if c != "id" {
			set = append(set, quoted[i]+" = EXCLUDED."+quoted[i])
		}
	}
	list := strings.Join(quoted, ", ")
	tag, err := target.Exec(ctx, fmt.Sprintf(`
		INSERT INTO users (%s) SELECT %s FROM json_populate_recordset(NULL::users, $1)
		ON CONFLICT (id) DO UPDATE SET %s`, list, list, strings.Join(set, ", ")), users)
	if err := mapErr(err); errors.Is(err, core.ErrConflict) {
		return 0, fmt.Errorf("copy move users: a user's email belongs to another user of the target: %w", err)
	} else if err != nil {
		return 0, fmt.Errorf("copy move users: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// Conflicts lists the unique keys of the organization's rows in source
// that rows of target already hold, as "table (columns)": the keys
// unique across organizations, such as slugs, which the replication
// could not apply. The control plane claims them globally, so that moves
// between cells find none; between self-hosted installations they must
// be resolved before the move. Unique indexes over expressions are not
// checked.
func (m Move) Conflicts(ctx context.Context, source, target *pgxpool.Pool) ([]string, error) {
	tables, err := m.tables(ctx, source)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, t := range tables {
		rows, err := source.Query(ctx, `
			SELECT array_agg(a.attname ORDER BY k.ord), COALESCE(pg_get_expr(i.indpred, i.indrelid), '')
			FROM pg_index i
			CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS k(attnum, ord)
			JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum
			WHERE i.indrelid = $1::regclass AND i.indisunique AND i.indexprs IS NULL
			GROUP BY i.indexrelid, i.indpred, i.indrelid
			HAVING NOT ($2 = ANY (array_agg(a.attname)))`, t.ident(), t.column)
		if err != nil {
			return nil, fmt.Errorf("move conflicts: %s: %w", t.key(), err)
		}
		type index struct {
			cols []string
			pred string
		}
		idx, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (index, error) {
			var x index
			return x, r.Scan(&x.cols, &x.pred)
		})
		if err != nil {
			return nil, fmt.Errorf("move conflicts: %s: %w", t.key(), err)
		}
		for _, x := range idx {
			quoted := make([]string, len(x.cols))
			for i, c := range x.cols {
				quoted[i] = pgx.Identifier{c}.Sanitize()
			}
			pred := "true"
			if x.pred != "" {
				pred = x.pred
			}
			var keys []byte
			q := fmt.Sprintf("SELECT COALESCE(json_agg(json_build_object(%s)), '[]') FROM %s WHERE %s AND (%s)",
				jsonPairs(x.cols), t.ident(), t.filter(m.Org), pred)
			if err := source.QueryRow(ctx, q).Scan(&keys); err != nil {
				return nil, fmt.Errorf("move conflicts: %s: %w", t.key(), err)
			}
			inner := make([]string, len(quoted))
			for i, c := range quoted {
				inner[i] = "t." + c
			}
			var n int64
			q = fmt.Sprintf(`SELECT count(*) FROM json_populate_recordset(NULL::%[1]s, $1) s
				WHERE EXISTS (SELECT 1 FROM %[1]s t WHERE (%[2]s) = (%[3]s) AND (%[4]s))`,
				t.ident(), strings.Join(inner, ", "), "s."+strings.Join(quoted, ", s."), pred)
			if err := target.QueryRow(ctx, q, keys).Scan(&n); err != nil {
				return nil, fmt.Errorf("move conflicts: %s: %w", t.key(), err)
			}
			if n > 0 {
				out = append(out, fmt.Sprintf("%s (%s)", t.key(), strings.Join(x.cols, ", ")))
			}
		}
	}
	return out, nil
}

// jsonPairs lists the arguments of json_build_object for cols.
func jsonPairs(cols []string) string {
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = quoteLiteral(c) + ", " + pgx.Identifier{c}.Sanitize()
	}
	return strings.Join(parts, ", ")
}

// StartImport subscribes target to the move's publication on the source
// that sourceConninfo reaches from the target server, with the slot of
// [Move.PrepareExport]: the target copies the rows of each table, then
// applies the changes made since. The organization must not exist in the
// target. Starting again does nothing.
func (m Move) StartImport(ctx context.Context, target *pgxpool.Pool, sourceConninfo string) error {
	name := m.Name()
	var exists bool
	if err := target.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_subscription WHERE subname = $1)", name).Scan(&exists); err != nil {
		return fmt.Errorf("start move import: %w", err)
	}
	if exists {
		return nil
	}
	if err := target.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM organizations WHERE id = $1)", m.Org.UUID()).Scan(&exists); err != nil {
		return fmt.Errorf("start move import: %w", err)
	}
	if exists {
		return fmt.Errorf("start move import: organization %s exists in the target: %w", m.Org, core.ErrConflict)
	}
	stmt := fmt.Sprintf("CREATE SUBSCRIPTION %s CONNECTION %s PUBLICATION %s WITH (create_slot = false, slot_name = %s, copy_data = true)",
		pgx.Identifier{name}.Sanitize(), quoteLiteral(sourceConninfo), pgx.Identifier{name}.Sanitize(), quoteLiteral(name))
	if _, err := target.Exec(ctx, stmt); err != nil {
		return fmt.Errorf("start move import: create subscription: %w", err)
	}
	return nil
}

// MoveProgress is the state of a move's replication.
type MoveProgress struct {
	// Tables counts the tables of the subscription.
	Tables int
	// Ready counts those whose initial copy is done and which stream
	// changes.
	Ready int
	// LagBytes is the WAL the target has not confirmed yet; -1 when the
	// slot is not streaming.
	LagBytes int64
	// Errors counts the failures of the subscription's workers so far,
	// each retried; the target server's log tells why.
	Errors int64
}

// Synced tells whether every table is ready.
func (p MoveProgress) Synced() bool { return p.Tables > 0 && p.Ready == p.Tables }

// Progress returns the progress of the move from source to target.
func (m Move) Progress(ctx context.Context, source, target *pgxpool.Pool) (MoveProgress, error) {
	name := m.Name()
	var p MoveProgress
	err := target.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE r.srsubstate = 'r')
		FROM pg_subscription_rel r JOIN pg_subscription s ON s.oid = r.srsubid
		WHERE s.subname = $1`, name).Scan(&p.Tables, &p.Ready)
	if err != nil {
		return MoveProgress{}, fmt.Errorf("move progress: %w", err)
	}
	err = target.QueryRow(ctx, `SELECT COALESCE(sum(apply_error_count + sync_error_count), 0)::bigint
		FROM pg_stat_subscription_stats WHERE subname = $1`, name).Scan(&p.Errors)
	if err != nil {
		return MoveProgress{}, fmt.Errorf("move progress: %w", err)
	}
	var lag *int64
	err = source.QueryRow(ctx, `
		SELECT pg_wal_lsn_diff(pg_current_wal_lsn(), confirmed_flush_lsn)::bigint
		FROM pg_replication_slots WHERE slot_name = $1`, name).Scan(&lag)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return MoveProgress{}, fmt.Errorf("move progress: %w", err)
	}
	p.LagBytes = -1
	if lag != nil {
		p.LagBytes = *lag
	}
	return p, nil
}

// WaitSynced waits until every table of the subscription is ready.
func (m Move) WaitSynced(ctx context.Context, source, target *pgxpool.Pool, poll time.Duration) error {
	for {
		p, err := m.Progress(ctx, source, target)
		if err != nil {
			return err
		}
		if p.Synced() {
			return nil
		}
		if err := sleep(ctx, poll); err != nil {
			return fmt.Errorf("move: waiting for the initial copy (%d of %d tables, %d worker errors): %w", p.Ready, p.Tables, p.Errors, err)
		}
	}
}

// WaitCaughtUp writes a barrier into the source's WAL and waits until the
// target has confirmed it, so that every change committed in the source
// before the call is in the target.
func (m Move) WaitCaughtUp(ctx context.Context, source *pgxpool.Pool, poll time.Duration) error {
	name := m.Name()
	var barrier string
	if err := source.QueryRow(ctx, "SELECT pg_logical_emit_message(false, 'tanvo_move', $1)::text", name).Scan(&barrier); err != nil {
		return fmt.Errorf("move barrier: %w", err)
	}
	for {
		var done *bool
		err := source.QueryRow(ctx, "SELECT confirmed_flush_lsn >= $2::pg_lsn FROM pg_replication_slots WHERE slot_name = $1", name, barrier).Scan(&done)
		if err != nil {
			return fmt.Errorf("move barrier: %w", err)
		}
		if done != nil && *done {
			return nil
		}
		if err := sleep(ctx, poll); err != nil {
			return fmt.Errorf("move: waiting for the barrier %s: %w", barrier, err)
		}
	}
}

// FinishImport ends the move's subscription in target, after
// [Move.WaitCaughtUp] with the organization read-only.
func (m Move) FinishImport(ctx context.Context, target *pgxpool.Pool) error {
	name := m.Name()
	sub := pgx.Identifier{name}.Sanitize()
	var exists bool
	if err := target.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_subscription WHERE subname = $1)", name).Scan(&exists); err != nil {
		return fmt.Errorf("finish move import: %w", err)
	}
	if !exists {
		return nil
	}
	for _, stmt := range []string{
		"ALTER SUBSCRIPTION " + sub + " DISABLE",
		"ALTER SUBSCRIPTION " + sub + " SET (slot_name = NONE)",
		"DROP SUBSCRIPTION " + sub,
	} {
		if _, err := target.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("finish move import: %s: %w", stmt, err)
		}
	}
	return nil
}

// AdvanceSequences sets each sequence of the move's schemas in target at
// least to its value in source, so that the identity columns and the
// ordering sequences (the event store's) go on past the copied values. No
// sequence goes backwards.
func (m Move) AdvanceSequences(ctx context.Context, source, target *pgxpool.Pool) error {
	rows, err := source.Query(ctx, `SELECT schemaname, sequencename, last_value FROM pg_sequences
		WHERE schemaname = ANY ($1) AND last_value IS NOT NULL`, m.schemas())
	if err != nil {
		return fmt.Errorf("advance move sequences: %w", err)
	}
	type sequence struct {
		id    string
		value int64
	}
	seqs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (sequence, error) {
		var schema, name string
		var s sequence
		err := r.Scan(&schema, &name, &s.value)
		s.id = pgx.Identifier{schema, name}.Sanitize()
		return s, err
	})
	if err != nil {
		return fmt.Errorf("advance move sequences: %w", err)
	}
	for _, s := range seqs {
		// The name comes from the catalog, quoted.
		stmt := fmt.Sprintf("SELECT setval($1::regclass, GREATEST($2::bigint, (SELECT last_value FROM %s WHERE is_called)))", s.id)
		if _, err := target.Exec(ctx, stmt, s.id, s.value); err != nil {
			return fmt.Errorf("advance move sequences: %s: %w", s.id, err)
		}
	}
	return nil
}

// DeleteRows deletes the organization's rows from every table of the move
// in pool, and from the outbox, after the organization moved out and its
// retention elapsed (cloud §7.4 step 4). Foreign keys and triggers are
// off for the transaction (session_replication_role = replica), so that
// the order of the tables does not matter and no deletion record is
// written; the users stay. It returns the rows deleted.
func (m Move) DeleteRows(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	var n int64
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL session_replication_role = replica"); err != nil {
			return err
		}
		tables, err := m.tables(ctx, tx)
		if err != nil {
			return err
		}
		tables = append(tables, moveTable{schema: "public", name: "job_outbox", column: "organization_id"})
		for _, t := range tables {
			tag, err := tx.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE %s", t.ident(), t.filter(m.Org)))
			if err != nil {
				return fmt.Errorf("%s: %w", t.key(), err)
			}
			n += tag.RowsAffected()
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("delete organization rows: %w", err)
	}
	return n, nil
}

// RowCounts counts the organization's rows in each table of the move in
// pool, by table name (schema.name outside public), leaving out the empty
// ones; a move compares the counts of both sides.
func (m Move) RowCounts(ctx context.Context, pool *pgxpool.Pool) (map[string]int64, error) {
	tables, err := m.tables(ctx, pool)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, t := range tables {
		var n int64
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s WHERE %s", t.ident(), t.filter(m.Org))).Scan(&n); err != nil {
			return nil, fmt.Errorf("organization rows: %s: %w", t.key(), err)
		}
		if n > 0 {
			out[t.key()] = n
		}
	}
	return out, nil
}

func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
