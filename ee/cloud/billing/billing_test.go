// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package billing_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tanvoxyz/tanvo/ee/cloud/billing"
	"github.com/tanvoxyz/tanvo/ee/cloud/directory"
	"github.com/tanvoxyz/tanvo/ee/cloud/internal/pgtest"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
)

var env pgtest.Env

func TestMain(m *testing.M) {
	os.Exit(env.Run(m, func(ctx context.Context, pool *pgxpool.Pool) error {
		return directory.Migrate(ctx, pool, slog.New(slog.DiscardHandler))
	}))
}

// clock is a settable clock.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// account is a fake billing organization.
type account struct {
	mu    sync.Mutex
	plans map[string]string
	sent  []billing.Event
	ids   map[string]bool
	fail  error
}

func newAccount() *account {
	return &account{plans: map[string]string{}, ids: map[string]bool{}}
}

func (a *account) Plan(_ context.Context, org string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p, ok := a.plans[org]
	if !ok {
		return "", billing.ErrNoSubscription
	}
	return p, nil
}

func (a *account) Subscribe(_ context.Context, e directory.Entry, plan string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.plans[e.ID] = plan
	return nil
}

func (a *account) Send(_ context.Context, events []billing.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.fail != nil {
		return a.fail
	}
	for _, e := range events {
		if !a.ids[e.TransactionID] {
			a.ids[e.TransactionID] = true
			a.sent = append(a.sent, e)
		}
	}
	return nil
}

func (a *account) events() []billing.Event {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.sent)
}

// cells is fake cells, whose usage is a function of the window.
type cells struct {
	mu    sync.Mutex
	usage func(cell string, from time.Time) []billing.Usage
	calls []string
}

func (c *cells) Usage(_ context.Context, cell registry.Cell, from, to time.Time) ([]billing.Usage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, cell.ID+"@"+from.Format("15:04")+"-"+to.Format("15:04"))
	return c.usage(cell.ID, from), nil
}

func testRegistry() *registry.Registry {
	return &registry.Registry{
		Regions: []registry.Region{{Code: "fra", City: "Frankfurt", Home: true}},
		Cells: []registry.Cell{
			{ID: "fra-1", Region: "fra", State: registry.CellOpen},
			{ID: "fra-2", Region: "fra", State: registry.CellProvisioning},
		},
		Plans: []registry.Plan{
			{Code: "free", Limits: registry.Limits{RequestsPerSecond: 10, Burst: 20}},
			{Code: "pro", Limits: registry.Limits{RequestsPerSecond: 500, Burst: 1000, MaxBodyBytes: 32 << 20}},
		},
	}
}

func newOrganization(t *testing.T, dir *directory.Store, cell string) directory.Entry {
	t.Helper()
	e, _, err := dir.Begin(t.Context(), directory.NewOrganization{
		ID: uuid.NewString(), Name: "Acme " + uuid.NewString()[:8], Region: "fra", Cell: cell, Creator: "u1", RequestID: uuid.NewString(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if e, err = dir.Activate(t.Context(), e.ID); err != nil {
		t.Fatal(err)
	}
	return e
}

// TestSync subscribes the organizations without a subscription to the
// default plan, and sets the limits of each plan the registry knows.
func TestSync(t *testing.T) {
	ctx := t.Context()
	dir := directory.New(env.Pool(t), time.Now)
	fresh := newOrganization(t, dir, "fra-1")
	pro := newOrganization(t, dir, "fra-1")
	custom := newOrganization(t, dir, "fra-1")
	acc := newAccount()
	acc.plans[pro.ID] = "pro"
	acc.plans[custom.ID] = "enterprise-acme"
	b := billing.New(billing.Config{Directory: dir, Registry: testRegistry(), Cells: &cells{}, Account: acc, DefaultPlan: "free"})
	if err := b.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if got := acc.plans[fresh.ID]; got != "free" {
		t.Errorf("plan of the new organization got = %q, want = free", got)
	}
	tests := []struct {
		name string
		id   string
		want directory.Limits
	}{
		{"default plan", fresh.ID, directory.Limits{RequestsPerSecond: 10, Burst: 20}},
		{"pro", pro.ID, directory.Limits{RequestsPerSecond: 500, Burst: 1000, MaxBodyBytes: 32 << 20}},
		{"plan without limits", custom.ID, directory.Limits{}},
	}
	versions := map[string]int64{}
	for _, tt := range tests {
		e, err := dir.Get(ctx, tt.id)
		if err != nil {
			t.Fatal(err)
		}
		if e.Limits != tt.want {
			t.Errorf("%s: limits got = %+v, want = %+v", tt.name, e.Limits, tt.want)
		}
		versions[tt.id] = e.Version
	}

	// A plan change is applied at the next sync; unchanged limits are
	// not written again.
	acc.plans[fresh.ID] = "pro"
	if err := b.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if e, _ := dir.Get(ctx, fresh.ID); e.Limits.RequestsPerSecond != 500 {
		t.Errorf("limits after the plan change got = %+v, want = pro's", e.Limits)
	}
	if e, _ := dir.Get(ctx, pro.ID); e.Version != versions[pro.ID] {
		t.Errorf("version of unchanged limits got = %d, want = %d", e.Version, versions[pro.ID])
	}

	// Without a default plan, an organization without a subscription is
	// an error, and the others are still synced.
	other := newOrganization(t, dir, "fra-1")
	b = billing.New(billing.Config{Directory: dir, Registry: testRegistry(), Cells: &cells{}, Account: acc})
	if err := b.Sync(ctx); err == nil {
		t.Errorf("Sync() without a default plan error got = nil, want = an error for %s", other.ID)
	}
}

// TestMeter meters the windows that ended a lag ago, from the window of
// a cell's first organization, sends each window's usage once under
// deterministic transaction IDs, and keeps the watermark when sending
// fails.
func TestMeter(t *testing.T) {
	ctx := t.Context()
	clk := &clock{now: time.Date(2026, 3, 1, 10, 20, 0, 0, time.UTC)}
	dir := directory.New(env.Pool(t), clk.Now)
	org := newOrganization(t, dir, "fra-1")
	stranger := uuid.NewString()
	fake := &cells{usage: func(cell string, from time.Time) []billing.Usage {
		return []billing.Usage{
			{Organization: org.ID, EventsIngested: int64(from.Hour()), InvoicesFinalized: 0, Customers: 3},
			{Organization: stranger, EventsIngested: 7},
		}
	}}
	acc := newAccount()
	b := billing.New(billing.Config{Directory: dir, Registry: testRegistry(), Cells: fake, Account: acc, Now: clk.Now})

	clk.set(time.Date(2026, 3, 1, 12, 55, 0, 0, time.UTC))
	if err := b.Meter(ctx); err != nil {
		t.Fatal(err)
	}
	if want := []string{"fra-1@10:00-11:00", "fra-1@11:00-12:00"}; !slices.Equal(fake.calls, want) {
		t.Errorf("windows metered got = %v, want = %v", fake.calls, want)
	}
	ten := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	want := []billing.Event{
		{TransactionID: org.ID + ":tanvo_cloud_events:" + unix(ten), Subscription: org.ID, Code: billing.MetricEvents, Timestamp: ten.Add(time.Hour - time.Millisecond), Value: 10},
		{TransactionID: org.ID + ":tanvo_cloud_customers:" + unix(ten), Subscription: org.ID, Code: billing.MetricCustomers, Timestamp: ten.Add(time.Hour - time.Millisecond), Value: 3},
		{TransactionID: org.ID + ":tanvo_cloud_events:" + unix(ten.Add(time.Hour)), Subscription: org.ID, Code: billing.MetricEvents, Timestamp: ten.Add(2*time.Hour - time.Millisecond), Value: 11},
		{TransactionID: org.ID + ":tanvo_cloud_customers:" + unix(ten.Add(time.Hour)), Subscription: org.ID, Code: billing.MetricCustomers, Timestamp: ten.Add(2*time.Hour - time.Millisecond), Value: 3},
	}
	if got := acc.events(); !slices.Equal(got, want) {
		t.Errorf("events got = %+v, want = %+v", got, want)
	}
	if at, ok, err := dir.MeteredUntil(ctx, "fra-1"); err != nil || !ok || !at.Equal(ten.Add(2*time.Hour)) {
		t.Errorf("MeteredUntil(fra-1) got = %v %v (%v), want = 12:00", at, ok, err)
	}
	if _, ok, _ := dir.MeteredUntil(ctx, "fra-2"); ok {
		t.Errorf("MeteredUntil(fra-2) got = metered, want = a cell not serving left alone")
	}

	// A failed send keeps the watermark, and the window is sent again.
	clk.set(time.Date(2026, 3, 1, 13, 15, 0, 0, time.UTC))
	acc.fail = errors.New("unreachable")
	if err := b.Meter(ctx); err == nil {
		t.Fatal("Meter() with the account unreachable error got = nil, want = an error")
	}
	if at, _, _ := dir.MeteredUntil(ctx, "fra-1"); !at.Equal(ten.Add(2 * time.Hour)) {
		t.Errorf("MeteredUntil(fra-1) after a failure got = %v, want = 12:00", at)
	}
	acc.fail = nil
	if err := b.Meter(ctx); err != nil {
		t.Fatal(err)
	}
	if got := len(acc.events()); got != 6 {
		t.Errorf("events after the retry got = %d, want = 6", got)
	}

	// MaxWindows bounds a run.
	clk.set(time.Date(2026, 3, 1, 18, 15, 0, 0, time.UTC))
	b = billing.New(billing.Config{Directory: dir, Registry: testRegistry(), Cells: fake, Account: acc, Now: clk.Now, MaxWindows: 2})
	if err := b.Meter(ctx); err != nil {
		t.Fatal(err)
	}
	if at, _, _ := dir.MeteredUntil(ctx, "fra-1"); !at.Equal(ten.Add(5 * time.Hour)) {
		t.Errorf("MeteredUntil(fra-1) after a bounded run got = %v, want = 15:00", at)
	}
}

func unix(t time.Time) string { return strconv.FormatInt(t.Unix(), 10) }
