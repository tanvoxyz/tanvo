// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package store reads the core's export views and keeps the pipeline's
// state in its own pipeline schema of the core database.
//
// The pipeline connects as a dedicated role, granted like the analytics
// service's (tanvo admin grant-analytics <role> --schema pipeline): it
// may read the exports_* views and owns the pipeline schema, its only
// writes. Every read of the views sets tanvo.organization_id to the
// sync's organization, so that row-level security applies.
package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

// ErrTargetChanged reports a sync whose organization or destination
// differs from the one its cursors were kept for.
var ErrTargetChanged = errors.New("store: the sync's organization or destination changed; reset it to copy everything again")

// Store reads the views and keeps the state.
type Store struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// Options configure a [Store].
type Options struct {
	// Now is the clock of the state's times; time.Now when nil.
	Now func() time.Time
}

// New returns the store of pool.
func New(pool *pgxpool.Pool, o Options) *Store {
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Store{pool: pool, now: o.Now}
}

// inOrg runs fn in a read-only transaction acting in org.
func (s *Store) inOrg(ctx context.Context, org string, fn func(pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('tanvo.organization_id', $1, true)", org); err != nil {
			return fmt.Errorf("store: organization: %w", err)
		}
		return fn(tx)
	})
}

// Now returns the database's clock, which the cursors compare with.
func (s *Store) Now(ctx context.Context) (time.Time, error) {
	var now time.Time
	if err := s.pool.QueryRow(ctx, "SELECT now()").Scan(&now); err != nil {
		return time.Time{}, fmt.Errorf("store: now: %w", err)
	}
	return now.UTC(), nil
}

// Views returns the export views the role may read, by name.
func (s *Store) Views(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.relname FROM pg_class c
		WHERE c.relkind = 'v' AND c.relname LIKE 'exports\_%' AND c.relnamespace = current_schema()::regnamespace
		AND has_table_privilege(c.oid, 'SELECT') ORDER BY c.relname`)
	if err != nil {
		return nil, fmt.Errorf("store: views: %w", err)
	}
	views, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("store: views: %w", err)
	}
	return views, nil
}

// typeName matches the type names interpolated into queries.
var typeName = regexp.MustCompile(`^[a-z_][a-z0-9_ ]*$`)

// Table returns the columns of view as the destination table prefix+name.
// The view must have the organization_id, id and updated_at columns.
func (s *Store) Table(ctx context.Context, view, prefix string) (table.Table, error) {
	rows, err := s.pool.Query(ctx, `SELECT a.attname, format_type(a.atttypid, NULL), t.typcategory
		FROM pg_attribute a JOIN pg_type t ON t.oid = a.atttypid
		WHERE a.attrelid = to_regclass($1) AND a.attnum > 0 AND NOT a.attisdropped ORDER BY a.attnum`, view)
	if err != nil {
		return table.Table{}, fmt.Errorf("store: columns of %s: %w", view, err)
	}
	t := table.Table{View: view, Name: table.Name(prefix, view)}
	var name, typ, category string
	if _, err := pgx.ForEachRow(rows, []any{&name, &typ, &category}, func() error {
		t.Columns = append(t.Columns, table.Column{Name: name, Type: logicalType(typ, category), SourceType: typ})
		return nil
	}); err != nil {
		return table.Table{}, fmt.Errorf("store: columns of %s: %w", view, err)
	}
	if len(t.Columns) == 0 {
		return table.Table{}, fmt.Errorf("store: no view %s", view)
	}
	for _, c := range []string{table.ColumnOrganization, table.ColumnID, table.ColumnUpdatedAt} {
		if t.Index(c) < 0 {
			return table.Table{}, fmt.Errorf("store: view %s has no %s column", view, c)
		}
	}
	if updated := t.Columns[t.Index(table.ColumnUpdatedAt)]; updated.Type != table.Timestamp {
		return table.Table{}, fmt.Errorf("store: view %s: updated_at is a %s", view, updated.SourceType)
	}
	return t, nil
}

// logicalType returns the logical type of a PostgreSQL type, named by
// format_type, of the pg_type category.
func logicalType(typ, category string) table.Type {
	switch {
	case category == "A":
		return table.JSON
	case typ == "boolean":
		return table.Bool
	case typ == "smallint", typ == "integer", typ == "bigint":
		return table.Int64
	case typ == "real", typ == "double precision":
		return table.Float64
	case typ == "numeric":
		return table.Decimal
	case typ == "timestamp with time zone", typ == "timestamp without time zone":
		return table.Timestamp
	case typ == "date":
		return table.Date
	case typ == "json", typ == "jsonb":
		return table.JSON
	}
	return table.String
}

// expr returns the select expression of c, whose value scans into the Go
// type of its logical type.
func expr(c table.Column) string {
	col := pgx.Identifier{c.Name}.Sanitize()
	switch c.Type {
	case table.Bool:
		return col
	case table.Int64:
		return col + "::bigint"
	case table.Float64:
		return col + "::float8"
	case table.Timestamp:
		if c.SourceType == "timestamp without time zone" {
			return col + " AT TIME ZONE 'UTC'"
		}
		return col
	case table.Date:
		return "to_char(" + col + ", 'YYYY-MM-DD')"
	case table.JSON:
		if strings.HasSuffix(c.SourceType, "[]") {
			return "to_jsonb(" + col + ")::text"
		}
		return col + "::text"
	}
	return col + "::text"
}

// idType returns the source type of t's id column.
func idType(t table.Table) (string, error) {
	typ := t.Columns[t.Index(table.ColumnID)].SourceType
	if !typeName.MatchString(typ) {
		return "", fmt.Errorf("store: view %s: unsupported id type %q", t.View, typ)
	}
	return typ, nil
}

// Cursor is where a sync is in a view: after the row of UpdatedAt and ID.
// The zero cursor is before every row.
type Cursor struct {
	UpdatedAt time.Time
	ID        string
	// Rows counts the rows copied so far.
	Rows int64
}

// Read returns up to limit rows of t's view in org after the cursor,
// updated at until at the latest, by updated_at and id, and the cursor
// after them.
func (s *Store) Read(ctx context.Context, org string, t table.Table, after Cursor, until time.Time, limit int) ([]table.Row, Cursor, error) {
	typ, err := idType(t)
	if err != nil {
		return nil, after, err
	}
	exprs := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		exprs[i] = expr(c)
	}
	query := fmt.Sprintf(`SELECT %s, id::text FROM %s
		WHERE organization_id = $1 AND ($2::timestamptz IS NULL OR (updated_at, id) > ($2, $3::text::%s)) AND updated_at <= $4
		ORDER BY updated_at, id LIMIT $5`, strings.Join(exprs, ", "), pgx.Identifier{t.View}.Sanitize(), typ)
	var from, id any
	if !after.UpdatedAt.IsZero() {
		from, id = after.UpdatedAt, after.ID
	}
	var out []table.Row
	next := after
	updated := t.Index(table.ColumnUpdatedAt)
	err = s.inOrg(ctx, org, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, query, org, from, id, until, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			vals, err := rows.Values()
			if err != nil {
				return err
			}
			row := make(table.Row, len(t.Columns))
			for i, v := range vals[:len(t.Columns)] {
				if ts, ok := v.(time.Time); ok {
					v = ts.UTC()
				}
				row[i] = v
			}
			if err := t.Check(row); err != nil {
				return err
			}
			out = append(out, row)
			next.UpdatedAt, _ = row[updated].(time.Time)
			next.ID, _ = vals[len(t.Columns)].(string)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, after, fmt.Errorf("store: read %s: %w", t.View, err)
	}
	next.Rows += int64(len(out))
	return out, next, nil
}

// State is what a sync did so far.
type State struct {
	// Cursors are the sync's cursors by view.
	Cursors map[string]Cursor
	// ReconciledAt is when the sync last looked for rows that left the
	// views; zero when never.
	ReconciledAt time.Time
}

// Begin returns the state of the sync name, creating it for org and
// target when it does not exist. It fails with [ErrTargetChanged] when
// the sync was kept for another organization or target.
func (s *Store) Begin(ctx context.Context, name, org, target string) (State, error) {
	var gotOrg, gotTarget string
	var reconciled *time.Time
	err := s.pool.QueryRow(ctx, `INSERT INTO pipeline.syncs (name, organization_id, target, created_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
		RETURNING organization_id::text, target, reconciled_at`, name, org, target, s.now()).Scan(&gotOrg, &gotTarget, &reconciled)
	if err != nil {
		return State{}, fmt.Errorf("store: sync %s: %w", name, err)
	}
	if gotOrg != org || gotTarget != target {
		return State{}, fmt.Errorf("%w (kept for organization %s and %s)", ErrTargetChanged, gotOrg, gotTarget)
	}
	st := State{Cursors: map[string]Cursor{}}
	if reconciled != nil {
		st.ReconciledAt = reconciled.UTC()
	}
	rows, err := s.pool.Query(ctx, "SELECT view, updated_at, last_id, row_count FROM pipeline.cursors WHERE sync = $1", name)
	if err != nil {
		return State{}, fmt.Errorf("store: cursors of %s: %w", name, err)
	}
	var view string
	var c Cursor
	if _, err := pgx.ForEachRow(rows, []any{&view, &c.UpdatedAt, &c.ID, &c.Rows}, func() error {
		c.UpdatedAt = c.UpdatedAt.UTC()
		st.Cursors[view] = c
		return nil
	}); err != nil {
		return State{}, fmt.Errorf("store: cursors of %s: %w", name, err)
	}
	return st, nil
}

// Advance moves the sync's cursor of view to c, once the rows before it
// are written, and records the IDs written, which the reconciliation
// compares with the view.
func (s *Store) Advance(ctx context.Context, sync, view string, c Cursor, ids []string) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO pipeline.cursors (sync, view, updated_at, last_id, row_count, synced_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (sync, view) DO UPDATE SET updated_at = EXCLUDED.updated_at, last_id = EXCLUDED.last_id,
				row_count = EXCLUDED.row_count, synced_at = EXCLUDED.synced_at`,
			sync, view, c.UpdatedAt, c.ID, c.Rows, s.now()); err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		_, err := tx.Exec(ctx, `INSERT INTO pipeline.synced_ids (sync, view, id)
			SELECT $1, $2, unnest($3::text[]) ON CONFLICT DO NOTHING`, sync, view, ids)
		return err
	})
	if err != nil {
		return fmt.Errorf("store: advance %s/%s: %w", sync, view, err)
	}
	return nil
}

// Missing returns up to limit IDs the sync copied from t's view that the
// view no longer has.
func (s *Store) Missing(ctx context.Context, sync, org string, t table.Table, limit int) ([]string, error) {
	typ, err := idType(t)
	if err != nil {
		return nil, err
	}
	query := fmt.Sprintf(`SELECT s.id FROM pipeline.synced_ids s WHERE s.sync = $1 AND s.view = $2
		AND NOT EXISTS (SELECT 1 FROM %s v WHERE v.organization_id = $3 AND v.id = s.id::%s)
		ORDER BY s.id LIMIT $4`, pgx.Identifier{t.View}.Sanitize(), typ)
	var ids []string
	err = s.inOrg(ctx, org, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, query, sync, t.View, org, limit)
		if err != nil {
			return err
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("store: missing rows of %s: %w", t.View, err)
	}
	return ids, nil
}

// Forget drops IDs of view from the sync's copied IDs, once their
// deletion is written.
func (s *Store) Forget(ctx context.Context, sync, view string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if _, err := s.pool.Exec(ctx, "DELETE FROM pipeline.synced_ids WHERE sync = $1 AND view = $2 AND id = ANY($3::text[])",
		sync, view, ids); err != nil {
		return fmt.Errorf("store: forget %s/%s: %w", sync, view, err)
	}
	return nil
}

// Finish records the end of a run of the sync, and of a reconciliation
// when reconciled.
func (s *Store) Finish(ctx context.Context, sync string, reconciled bool) error {
	now := s.now()
	if _, err := s.pool.Exec(ctx, `UPDATE pipeline.syncs SET run_at = $2,
		reconciled_at = CASE WHEN $3 THEN $2 ELSE reconciled_at END WHERE name = $1`, sync, now, reconciled); err != nil {
		return fmt.Errorf("store: finish %s: %w", sync, err)
	}
	return nil
}

// Reset forgets the sync's cursors and copied IDs of views, or the whole
// sync when views is empty, so that its next run copies them again from
// the start. It reports whether there was anything to forget.
func (s *Store) Reset(ctx context.Context, sync string, views []string) (bool, error) {
	var tag interface{ RowsAffected() int64 }
	var err error
	if len(views) == 0 {
		tag, err = s.pool.Exec(ctx, "DELETE FROM pipeline.syncs WHERE name = $1", sync)
	} else {
		err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "DELETE FROM pipeline.synced_ids WHERE sync = $1 AND view = ANY($2)", sync, views); err != nil {
				return err
			}
			t, err := tx.Exec(ctx, "DELETE FROM pipeline.cursors WHERE sync = $1 AND view = ANY($2)", sync, views)
			tag = t
			return err
		})
	}
	if err != nil {
		return false, fmt.Errorf("store: reset %s: %w", sync, err)
	}
	return tag.RowsAffected() > 0, nil
}

// Lock takes the sync's lock, which unlock releases. It reports false,
// without waiting, when another process holds the lock.
func (s *Store) Lock(ctx context.Context, sync string) (unlock func(), ok bool, err error) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("store: lock %s: %w", sync, err)
	}
	const key = "hashtextextended('tanvo.pipeline.sync:' || $1, 0)"
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock("+key+")", sync).Scan(&ok); err != nil || !ok {
		conn.Release()
		if err != nil {
			return nil, false, fmt.Errorf("store: lock %s: %w", sync, err)
		}
		return nil, false, nil
	}
	return func() {
		if _, err := conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock("+key+")", sync); err != nil {
			// A connection that cannot unlock is closed, which unlocks.
			_ = conn.Conn().Close(context.WithoutCancel(ctx))
		}
		conn.Release()
	}, true, nil
}
