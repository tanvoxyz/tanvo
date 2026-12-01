package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/store"
	"github.com/tanvoxyz/tanvo/libs/store/pgtest"
)

// TestRowLevelSecurity checks that every table with organization_id
// enables row-level security and has the tenant_isolation policy, and that
// the application role sees no rows without the setting.
func TestRowLevelSecurity(t *testing.T) {
	db := pgtest.New(t, template)
	pool := pgtest.Pool(t, db.AdminDSN)
	rows, err := pool.Query(t.Context(), `
		SELECT c.relname, c.relrowsecurity,
			EXISTS (SELECT 1 FROM pg_policies p WHERE p.schemaname = 'public' AND p.tablename = c.relname AND p.policyname = 'tenant_isolation')
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind = 'r'
			AND (c.relname = 'organizations' OR EXISTS (
				SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'organization_id' AND NOT a.attisdropped))
		ORDER BY c.relname`)
	if err != nil {
		t.Fatalf("query tables error got = %v, want = nil", err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var name string
		var enabled, policy bool
		if err := rows.Scan(&name, &enabled, &policy); err != nil {
			t.Fatalf("scan error got = %v, want = nil", err)
		}
		n++
		if name == "job_outbox" {
			// The outbox is read by the relay across organizations.
			continue
		}
		if !enabled || !policy {
			t.Errorf("table %s: row-level security got = %t, policy got = %t, want = true, true", name, enabled, policy)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows error got = %v, want = nil", err)
	}
	if n < 50 {
		t.Errorf("tables with organization_id got = %d, want >= 50", n)
	}
}

// TestRowLevelSecurityWithoutTenant writes an organization's rows through
// the store, then reads every table with row-level security as the
// application role: a transaction without tanvo.organization_id sees no
// row, one scoped to another organization sees none of them, and one
// scoped to the organization sees them.
func TestRowLevelSecurityWithoutTenant(t *testing.T) {
	ctx := t.Context()
	db := pgtest.New(t, template)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ids := core.UUIDv7Generator{}
	org := organization.New(core.NewID[core.OrganizationID](ids), "Acme", now)
	be := organization.NewBillingEntity(org.ID, core.NewID[core.BillingEntityID](ids), "main", "Acme", now)
	be.IsDefault = true
	c := customer.New(org.ID, core.NewID[core.CustomerID](ids), "cus_1", be.ID, now)
	st, err := store.Open(ctx, db.AppDSN, store.WithRowLevelSecurity())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Pool().Close)
	if err := st.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		if err := r.Organizations.Create(ctx, org); err != nil {
			return err
		}
		if err := r.BillingEntities.Create(ctx, be); err != nil {
			return err
		}
		return r.Customers.Create(ctx, c)
	}); err != nil {
		t.Fatalf("write rows error got = %v, want = nil", err)
	}

	admin := pgtest.Pool(t, db.AdminDSN)
	rows, err := admin.Query(ctx, `
		SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind = 'r' AND c.relrowsecurity ORDER BY c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	app := pgtest.Pool(t, db.AppDSN)
	count := func(scope string) int {
		t.Helper()
		total := 0
		err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error {
			if scope != "" {
				if _, err := tx.Exec(ctx, "SELECT set_config('tanvo.organization_id', $1, true)", scope); err != nil {
					return err
				}
			}
			for _, table := range tables {
				var n int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize()).Scan(&n); err != nil {
					return err
				}
				total += n
			}
			return nil
		})
		if err != nil {
			t.Fatalf("count rows (scope %q) error got = %v, want = nil", scope, err)
		}
		return total
	}
	for _, tt := range []struct {
		name  string
		scope string
		empty bool
	}{
		{name: "no tenant", empty: true},
		{name: "another tenant", scope: core.NewID[core.OrganizationID](ids).String(), empty: true},
		{name: "the tenant", scope: org.ID.String()},
	} {
		if got := count(tt.scope); (got == 0) != tt.empty {
			t.Errorf("%s: rows got = %d, want empty = %t", tt.name, got, tt.empty)
		}
	}
}
