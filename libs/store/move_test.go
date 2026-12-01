package store_test

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/access"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/permission"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/store"
	"github.com/tanvoxyz/tanvo/libs/store/pgtest"
)

// moveFixture writes an organization with a default billing entity, a
// customer and an admin member into st, and returns it.
func moveFixture(t *testing.T, st *store.Store, name, email string) (*organization.Organization, *organization.BillingEntity) {
	t.Helper()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ids := core.UUIDv7Generator{}
	org := organization.New(core.NewID[core.OrganizationID](ids), name, now)
	be := organization.NewBillingEntity(org.ID, core.NewID[core.BillingEntityID](ids), "main", name, now)
	be.IsDefault = true
	u := access.NewUser(core.NewID[core.UserID](ids), email, nil, now)
	err := st.InTx(t.Context(), func(ctx context.Context, r port.Repos) error {
		if err := r.Organizations.Create(ctx, org); err != nil {
			return err
		}
		if err := r.BillingEntities.Create(ctx, be); err != nil {
			return err
		}
		if err := r.Customers.Create(ctx, customer.New(org.ID, core.NewID[core.CustomerID](ids), "cus_1", be.ID, now)); err != nil {
			return err
		}
		if err := r.Users.Create(ctx, u); err != nil {
			return err
		}
		return r.Memberships.Create(ctx, access.NewMembership(core.NewID[core.MembershipID](ids), org.ID, u.ID,
			[]core.RoleID{access.BuiltInRoleID(permission.BuiltInRoleAdmin)}, now))
	})
	if err != nil {
		t.Fatalf("write %s error got = %v, want = nil", name, err)
	}
	return org, be
}

// TestMoveOrganization moves an organization between two databases while
// it is written to: the target ends with exactly its rows and users, the
// other organizations stay where they were, the identity sequences go on
// past the copied values, and the source's rows are deleted afterwards.
func TestMoveOrganization(t *testing.T) {
	ctx := t.Context()
	srcDB, dstDB := pgtest.New(t, template), pgtest.New(t, template)
	src, dst := pgtest.Pool(t, srcDB.AdminDSN), pgtest.Pool(t, dstDB.AdminDSN)
	var level string
	if err := src.QueryRow(ctx, "SHOW wal_level").Scan(&level); err != nil || level != "logical" {
		t.Skipf("wal_level got = %q (%v), want = logical", level, err)
	}
	srcStore, dstStore := store.New(src), store.New(dst)
	org, be := moveFixture(t, srcStore, "Acme", "ana@acme.test")
	other, _ := moveFixture(t, srcStore, "Other", "bo@other.test")
	moveFixture(t, dstStore, "Resident", "cy@resident.test")

	// A partitioned table in another schema, with an ordering sequence,
	// like the PostgreSQL event store's.
	for _, db := range []*pgxpool.Pool{src, dst} {
		exec(t, db, `CREATE SCHEMA evs`)
		exec(t, db, `CREATE SEQUENCE evs.seq`)
		exec(t, db, `CREATE TABLE evs.events (organization_id text NOT NULL, ts timestamptz NOT NULL, seq bigint NOT NULL DEFAULT nextval('evs.seq'),
			PRIMARY KEY (organization_id, ts)) PARTITION BY RANGE (ts)`)
		exec(t, db, `CREATE TABLE evs.events_2026 PARTITION OF evs.events FOR VALUES FROM ('2026-01-01') TO ('2027-01-01')`)
	}
	for _, o := range []*organization.Organization{org, other} {
		exec(t, src, `INSERT INTO evs.events (organization_id, ts) VALUES ($1, '2026-03-01'), ($1, '2026-03-02')`, o.ID.String())
	}
	m := store.Move{Org: org.ID, Schemas: []string{"evs"}}

	// A key unique across organizations that the target holds already
	// is reported before the move.
	if got, err := m.Conflicts(ctx, src, dst); err != nil || len(got) != 0 {
		t.Fatalf("Conflicts() got = %v, %v, want = none", got, err)
	}
	exec(t, src, "UPDATE organizations SET slug = 'shared-slug' WHERE id = $1", org.ID.UUID())
	exec(t, dst, "UPDATE organizations SET slug = 'shared-slug' WHERE name = 'Resident'")
	if got, err := m.Conflicts(ctx, src, dst); err != nil || !slices.Equal(got, []string{"organizations (slug)"}) {
		t.Fatalf("Conflicts() got = %v, %v, want = [organizations (slug)]", got, err)
	}
	exec(t, dst, "UPDATE organizations SET slug = 'resident' WHERE name = 'Resident'")

	if err := m.PrepareExport(ctx, src); err != nil {
		t.Fatal(err)
	}
	if err := m.PrepareExport(ctx, src); err != nil {
		t.Fatalf("PrepareExport() again error got = %v, want = nil", err)
	}
	if n, err := m.CopyUsers(ctx, src, dst); err != nil || n != 1 {
		t.Fatalf("CopyUsers() got = %d, %v, want = 1, nil", n, err)
	}
	if err := m.StartImport(ctx, dst, srcDB.LocalConninfo); err != nil {
		t.Fatal(err)
	}
	wait, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := m.WaitSynced(wait, src, dst, 100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	// The copy being imported is no work for the target's clock: it would
	// bill the organization beside the source.
	if got, err := store.PausedOrganizations(ctx, dst); err != nil || !slices.Contains(got, org.ID.UUID()) {
		t.Errorf("PausedOrganizations() in the target during the import got = %v (%v), want = %s", got, err, org.ID)
	}

	// Writes after the initial copy: an insert, an update and a delete.
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	if err := srcStore.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		return r.Customers.Create(ctx, customer.New(org.ID, core.NewID[core.CustomerID](core.UUIDv7Generator{}), "cus_2", be.ID, now))
	}); err != nil {
		t.Fatal(err)
	}
	exec(t, src, "UPDATE organizations SET name = 'Acme Renamed' WHERE id = $1", org.ID.UUID())
	exec(t, src, "DELETE FROM customers WHERE organization_id = $1 AND external_id = 'cus_1'", org.ID.UUID())
	exec(t, src, "INSERT INTO evs.events (organization_id, ts) VALUES ($1, '2026-03-03')", org.ID.String())

	// The write pause: read-only, the organization is no work for the
	// source's clock either.
	exec(t, src, "UPDATE organizations SET lifecycle_state = 'read_only' WHERE id = $1", org.ID.UUID())
	if got, err := store.PausedOrganizations(ctx, src); err != nil || !slices.Equal(got, []uuid.UUID{org.ID.UUID()}) {
		t.Errorf("PausedOrganizations() in the read-only source got = %v (%v), want = [%s]", got, err, org.ID)
	}

	if err := m.WaitCaughtUp(wait, src, 100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := m.FinishImport(ctx, dst); err != nil {
		t.Fatal(err)
	}
	// The replica is read-only too until the switch makes it active.
	if got, err := store.PausedOrganizations(ctx, dst); err != nil || !slices.Contains(got, org.ID.UUID()) {
		t.Errorf("PausedOrganizations() in the target before the switch got = %v (%v), want = %s", got, err, org.ID)
	}
	exec(t, dst, "UPDATE organizations SET lifecycle_state = 'active', epoch = 2 WHERE id = $1", org.ID.UUID())
	if got, err := store.PausedOrganizations(ctx, dst); err != nil || slices.Contains(got, org.ID.UUID()) {
		t.Errorf("PausedOrganizations() in the target after the switch got = %v (%v), want = without %s", got, err, org.ID)
	}
	if err := m.AdvanceSequences(ctx, src, dst); err != nil {
		t.Fatal(err)
	}
	if err := m.DropExport(ctx, src); err != nil {
		t.Fatal(err)
	}

	want, err := m.RowCounts(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	got, err := m.RowCounts(ctx, dst)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(got, want) || want["customers"] != 1 || want["membership_roles"] != 1 || want["evs.events"] != 3 {
		t.Errorf("target rows got = %v, want = %v with 1 customer, 1 membership role and 3 events", got, want)
	}
	// The event sequence goes on past the source's values.
	if n := count(t, dst, "SELECT nextval('evs.seq')"); n != 6 {
		t.Errorf("target event sequence got = %d, want = 6", n)
	}
	var name, customer string
	if err := dst.QueryRow(ctx, `SELECT o.name, c.external_id FROM organizations o JOIN customers c ON c.organization_id = o.id WHERE o.id = $1`, org.ID.UUID()).Scan(&name, &customer); err != nil || name != "Acme Renamed" || customer != "cus_2" {
		t.Errorf("target organization got = %q, %q (%v), want = Acme Renamed, cus_2", name, customer, err)
	}
	if n := count(t, dst, "SELECT count(*) FROM users WHERE email = 'ana@acme.test'"); n != 1 {
		t.Errorf("target users got = %d, want = 1", n)
	}
	if rows, _ := (store.Move{Org: other.ID, Schemas: m.Schemas}).RowCounts(ctx, dst); len(rows) != 0 {
		t.Errorf("other organization in the target got = %v, want = none", rows)
	}
	// The identity sequence of membership_roles is past the copied IDs.
	if n := count(t, dst, `SELECT (SELECT max(id) FROM membership_roles) - last_value FROM pg_sequences WHERE sequencename = 'membership_roles_id_seq'`); n > 0 {
		t.Errorf("membership_roles sequence got = %d below the copied IDs, want = at or past them", n)
	}
	exec(t, dst, `INSERT INTO membership_roles (organization_id, membership_id, role_id, created_at)
		SELECT organization_id, membership_id, $2, now() FROM membership_roles WHERE organization_id = $1`,
		org.ID.UUID(), access.BuiltInRoleID(permission.BuiltInRoleFinance).UUID())
	for _, db := range []*pgxpool.Pool{src, dst} {
		if n := count(t, db, "SELECT count(*) FROM pg_publication UNION ALL SELECT count(*) FROM pg_subscription UNION ALL SELECT count(*) FROM pg_replication_slots"); n != 0 {
			t.Errorf("replication objects left got = %d, want = 0", n)
		}
	}

	n, err := m.DeleteRows(ctx, src)
	if err != nil || n == 0 {
		t.Fatalf("DeleteRows() got = %d, %v, want = > 0, nil", n, err)
	}
	if rows, _ := m.RowCounts(ctx, src); len(rows) != 0 {
		t.Errorf("source rows after the deletion got = %v, want = none", rows)
	}
	if rows, _ := (store.Move{Org: other.ID, Schemas: m.Schemas}).RowCounts(ctx, src); rows["organizations"] != 1 || rows["customers"] != 1 || rows["evs.events"] != 2 {
		t.Errorf("other organization after the deletion got = %v, want = kept", rows)
	}
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func count(t *testing.T, pool *pgxpool.Pool, sql string) int64 {
	t.Helper()
	rows, err := pool.Query(t.Context(), sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	defer rows.Close()
	var total int64
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		total += n
	}
	return total
}
