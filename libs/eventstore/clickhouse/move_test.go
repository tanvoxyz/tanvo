package clickhouse_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"testing"

	ch "github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/eventstore/clickhouse"
)

// freshDatabase creates a migrated database named name on the test server,
// dropped when t ends.
func freshDatabase(t *testing.T, name string) driver.Conn {
	t.Helper()
	ctx := t.Context()
	if err := testDB.conn.Exec(ctx, "CREATE DATABASE IF NOT EXISTS "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = testDB.conn.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name) })
	opts, err := ch.ParseDSN(testDB.dsn)
	if err != nil {
		t.Fatal(err)
	}
	opts.Auth.Database = name
	conn, err := ch.Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := clickhouse.Migrate(ctx, conn); err != nil {
		t.Fatal(err)
	}
	return conn
}

// TestCopyOrganization copies one organization's rows between two
// databases: every table with organization_id gets them, the other
// organization's stay, locally and through remote(); deleting removes
// them.
func TestCopyOrganization(t *testing.T) {
	if testDB.conn == nil {
		t.Skip(testDB.skip)
	}
	if testDB.replicas != nil {
		t.Skip("the copy test runs on a single server")
	}
	ctx := t.Context()
	src, dst := freshDatabase(t, "move_src"), freshDatabase(t, "move_dst")
	ids := core.UUIDv7Generator{}
	moved, stays := core.NewID[core.OrganizationID](ids).String(), core.NewID[core.OrganizationID](ids).String()
	for _, org := range []string{moved, stays} {
		for i := range 3 {
			for _, q := range []string{
				"INSERT INTO events_raw (organization_id, subscription_id, transaction_id, code, timestamp, ingested_at, sequence) VALUES (?, 's1', ?, 'calls', now64(6), now64(6), ?)",
				"INSERT INTO events_enriched (organization_id, code, subscription_id, timestamp, transaction_id, ingested_at, sequence) VALUES (?, 'calls', 's1', now64(6), ?, now64(6), ?)",
			} {
				if err := src.Exec(ctx, q, org, fmt.Sprintf("tx-%d", i), uint64(i+1)); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := src.Exec(ctx, "INSERT INTO event_deletions (organization_id, subscription_id, code, timestamp, deleted_at) VALUES (?, 's1', 'calls', now64(6), now64(6))", org); err != nil {
			t.Fatal(err)
		}
	}
	store := clickhouse.New(dst)
	got, err := store.CopyOrganization(ctx, clickhouse.MoveSource{Database: "move_src"}, core.MustParseID[core.OrganizationID](moved))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]uint64{"events_raw": 3, "events_enriched": 3, "event_deletions": 1}
	for k, v := range got {
		if v == 0 {
			delete(got, k)
		}
	}
	if !maps.Equal(got, want) {
		t.Errorf("CopyOrganization() got = %v, want = %v", got, want)
	}
	var n uint64
	if err := dst.QueryRow(ctx, "SELECT count() FROM events_raw WHERE organization_id = ?", stays).Scan(&n); err != nil || n != 0 {
		t.Errorf("other organization's rows got = %d (%v), want = 0", n, err)
	}
	// Through remote(), as between two servers; the container's own
	// address is known only when the tests started it.
	if os.Getenv("TANVO_TEST_CLICKHOUSE_DSN") == "" {
		remote := clickhouse.New(freshDatabase(t, "move_remote"))
		got, err := remote.CopyOrganization(ctx, clickhouse.MoveSource{Addr: "localhost:9000", Database: "move_src", User: "tanvo", Password: "tanvo"},
			core.MustParseID[core.OrganizationID](moved))
		if err != nil || got["events_raw"] != 3 || got["event_deletions"] != 1 {
			t.Errorf("CopyOrganization() through remote got = %v, %v, want = 3 raw events and 1 deletion", got, err)
		}
	}
	if err := store.DeleteOrganization(ctx, core.MustParseID[core.OrganizationID](moved)); err != nil {
		t.Fatal(err)
	}
	if err := dst.QueryRow(ctx, "SELECT count() FROM events_enriched WHERE organization_id = ?", moved).Scan(&n); err != nil || n != 0 {
		t.Errorf("rows after DeleteOrganization got = %d (%v), want = 0", n, err)
	}
}
