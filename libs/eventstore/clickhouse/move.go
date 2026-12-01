package clickhouse

import (
	"context"
	"fmt"
	"strings"

	"github.com/tanvoxyz/tanvo/libs/core"
)

// MoveSource is the ClickHouse database an organization's move copies its
// rows from (cloud §7.4).
type MoveSource struct {
	// Database is the source database.
	Database string
	// Addr is the host:port of the source server's native protocol as the
	// target server reaches it; empty when both databases are on the
	// target's server (or cluster).
	Addr string
	// User and Password authenticate on Addr.
	User, Password string
	// Secure connects to Addr with TLS (remoteSecure).
	Secure bool
}

// table returns the table function or name reading table from s.
func (s MoveSource) table(table string) string {
	if s.Addr == "" {
		return quoteIdent(s.Database) + "." + quoteIdent(table)
	}
	fn := "remote"
	if s.Secure {
		fn = "remoteSecure"
	}
	return fmt.Sprintf("%s(%s, %s, %s, %s, %s)", fn, quoteString(s.Addr), quoteString(s.Database), quoteString(table), quoteString(s.User), quoteString(s.Password))
}

// CopyOrganization copies org's rows of every table of the store's
// database with an organization_id column from src, with one INSERT …
// SELECT per table, and returns the number of the organization's rows
// each table holds afterwards. The replacing tables collapse rows copied
// twice; the others (event deletions, dead letters) must be copied once,
// with the organization read-only, which the cut-over of a move does.
func (s *Store) CopyOrganization(ctx context.Context, src MoveSource, org core.OrganizationID) (map[string]uint64, error) {
	tables, err := s.organizationTables(ctx)
	if err != nil {
		return nil, fmt.Errorf("eventstore: clickhouse: copy organization: %w", err)
	}
	out := map[string]uint64{}
	for _, t := range tables {
		q := fmt.Sprintf("INSERT INTO %s SELECT * FROM %s WHERE organization_id = ?", quoteIdent(t), src.table(t))
		if err := s.conn.Exec(ctx, q, org.String()); err != nil {
			return nil, fmt.Errorf("eventstore: clickhouse: copy organization: %s: %w", t, err)
		}
		var n uint64
		if err := s.conn.QueryRow(ctx, fmt.Sprintf("SELECT count() FROM %s WHERE organization_id = ?", quoteIdent(t)), org.String()).Scan(&n); err != nil {
			return nil, fmt.Errorf("eventstore: clickhouse: copy organization: %s: %w", t, err)
		}
		out[t] = n
	}
	return out, nil
}

// DeleteOrganization deletes org's rows from every table of the store's
// database with an organization_id column, after the organization moved
// out and its retention elapsed (cloud §7.4 step 4).
func (s *Store) DeleteOrganization(ctx context.Context, org core.OrganizationID) error {
	tables, err := s.organizationTables(ctx)
	if err != nil {
		return fmt.Errorf("eventstore: clickhouse: delete organization: %w", err)
	}
	for _, t := range tables {
		if err := s.conn.Exec(ctx, fmt.Sprintf("ALTER TABLE %s DELETE WHERE organization_id = ? SETTINGS mutations_sync = 1", quoteIdent(t)), org.String()); err != nil {
			return fmt.Errorf("eventstore: clickhouse: delete organization: %s: %w", t, err)
		}
	}
	return nil
}

// organizationTables lists the tables of the store's database with an
// organization_id column.
func (s *Store) organizationTables(ctx context.Context) ([]string, error) {
	rows, err := s.conn.Query(ctx, `
		SELECT t.name FROM system.tables t
		WHERE t.database = currentDatabase() AND t.engine LIKE '%MergeTree'
			AND t.name IN (SELECT table FROM system.columns WHERE database = currentDatabase() AND name = 'organization_id')
		ORDER BY t.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		tables = append(tables, t)
	}
	return tables, rows.Err()
}

func quoteIdent(s string) string { return "`" + strings.ReplaceAll(s, "`", "``") + "`" }

func quoteString(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}
