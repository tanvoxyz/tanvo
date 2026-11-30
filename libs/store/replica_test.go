package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/store"
	"github.com/tanvoxyz/tanvo/libs/store/pgtest"
)

// namedPool opens a pool on dsn whose connections carry application_name
// name, closed when t ends.
func namedPool(t *testing.T, dsn, name string) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["application_name"] = name
	store.ConfigurePool(cfg)
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Read replicas with writer pinning are a Tanvo addition. The "replica" is
// a second pool on the primary's database: it is no standby, so its lag is
// zero.
func TestReplica(t *testing.T) {
	db := pgtest.New(t, template)
	primary := namedPool(t, db.AdminDSN, "primary")
	replica := namedPool(t, db.AdminDSN, "replica")
	closed := namedPool(t, db.AdminDSN, "closed")
	closed.Close()
	for _, tt := range []struct {
		name      string
		replica   *pgxpool.Pool
		maxLag    time.Duration
		ctx       context.Context
		wantPool  string
		wantWrite error
	}{
		{"no replica", nil, time.Second, nil, "primary", nil},
		{"unmarked context", replica, time.Second, t.Context(), "primary", nil},
		{"read only", replica, time.Second, nil, "replica", port.ErrReadOnly},
		{"pinned to the primary", replica, time.Second, port.ReadWrite(port.ReadOnly(t.Context())), "primary", nil},
		{"lag beyond its bound", replica, -time.Second, nil, "primary", nil},
		{"replica down", closed, time.Second, nil, "primary", nil},
	} {
		if tt.ctx == nil {
			tt.ctx = port.ReadOnly(t.Context())
		}
		s := store.New(primary, store.WithReplica(tt.replica, tt.maxLag))
		var got string
		var readOnly string
		err := s.InPgxTx(tt.ctx, func(ctx context.Context, _ port.Repos, tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT current_setting('application_name'), current_setting('transaction_read_only')").Scan(&got, &readOnly)
		})
		if err != nil {
			t.Fatalf("%s: InTx(read) error got = %v, want = nil", tt.name, err)
		}
		if wantRO := map[bool]string{true: "on", false: "off"}[tt.wantPool == "replica"]; got != tt.wantPool || readOnly != wantRO {
			t.Errorf("%s: pool got = %s (read only %s), want = %s (read only %s)", tt.name, got, readOnly, tt.wantPool, wantRO)
		}
		err = s.InTx(tt.ctx, func(ctx context.Context, r port.Repos) error {
			g := core.UUIDv7Generator{}
			return r.Organizations.Create(ctx, organization.New(core.NewID[core.OrganizationID](g), tt.name, time.Now().UTC()))
		})
		if (tt.wantWrite == nil && err != nil) || (tt.wantWrite != nil && !errors.Is(err, tt.wantWrite)) {
			t.Errorf("%s: InTx(write) error got = %v, want = %v", tt.name, err, tt.wantWrite)
		}
		if got := port.ReadOnlyWrote(tt.ctx); got != (tt.wantWrite != nil) {
			t.Errorf("%s: ReadOnlyWrote() got = %v, want = %v", tt.name, got, tt.wantWrite != nil)
		}
	}
}
