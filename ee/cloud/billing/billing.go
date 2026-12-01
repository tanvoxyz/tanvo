// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package billing bills Tanvo Cloud's organizations with Tanvo itself
// (cloud §11): a billing organization, in a cell like any other, holds a
// customer and a subscription for each cloud organization, both with the
// organization's ID as their external ID.
//
// The control plane pulls the usage from the cells, through
// CellAdminService's ListUsage, rather than the cells pushing it: a cell
// stays a plain Tanvo installation that knows nothing of the billing
// organization, and the control plane, which already reaches every cell,
// decides what is billed. [Biller.Meter] reads each cell's usage window by
// window, from a watermark kept in the directory, and sends it to the
// billing organization as events whose transaction IDs name the
// organization, the metric and the window: a window sent twice, after a
// crash or by the source and the target of a move, is counted once.
//
// [Biller.Sync] gives each organization of the directory its customer and
// a subscription to the default plan, and sets the directory's limits of
// each organization to those its plan has in the registry, which the
// routers apply.
package billing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/tanvoxyz/tanvo/ee/cloud/directory"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
)

// The codes of the billable metrics the billing organization defines.
const (
	// MetricEvents sums the events an organization ingested.
	MetricEvents = "tanvo_cloud_events"
	// MetricInvoices sums the invoices it finalized.
	MetricInvoices = "tanvo_cloud_invoices"
	// MetricCustomers is the largest number of customers it had.
	MetricCustomers = "tanvo_cloud_customers"
)

// Defaults of [Config].
const (
	// DefaultWindow is the metering window.
	DefaultWindow = time.Hour
	// DefaultLag is how long after a window ends it is metered, for the
	// events still being ingested.
	DefaultLag = 10 * time.Minute
	// DefaultMaxWindows bounds the windows of a cell metered in a run.
	DefaultMaxWindows = 24
)

// maxBatch is the most events sent in one call.
const maxBatch = 100

// ErrNoSubscription reports an organization without a subscription.
var ErrNoSubscription = errors.New("billing: no subscription")

// Usage is an organization's usage of a cell over a window.
type Usage struct {
	// Organization is the organization's ID.
	Organization string
	// EventsIngested counts the events it ingested.
	EventsIngested int64
	// InvoicesFinalized counts the invoices it finalized.
	InvoicesFinalized int64
	// Customers counts its customers.
	Customers int64
}

// Cells reads the cells' usage.
type Cells interface {
	// Usage returns the usage of cell's organizations over [from, to).
	Usage(ctx context.Context, cell registry.Cell, from, to time.Time) ([]Usage, error)
}

// Event is a usage event sent to the billing organization.
type Event struct {
	// TransactionID deduplicates it.
	TransactionID string
	// Subscription is the external ID of the subscription.
	Subscription string
	// Code is the billable metric's code.
	Code string
	// Timestamp is when it is billed.
	Timestamp time.Time
	// Value is its value property.
	Value int64
}

// Account is the billing organization, reached through its API.
type Account interface {
	// Plan returns the code of the plan the subscription of the
	// organization org is to, or [ErrNoSubscription].
	Plan(ctx context.Context, org string) (string, error)
	// Subscribe creates e's customer, unless it exists, and its
	// subscription to plan.
	Subscribe(ctx context.Context, e directory.Entry, plan string) error
	// Send ingests events; an event whose transaction ID was sent before
	// is a duplicate, not an error.
	Send(ctx context.Context, events []Event) error
}

// Config configures a [Biller].
type Config struct {
	// Directory holds the organizations and the metering watermarks.
	Directory *directory.Store
	// Registry holds the cells and the plans' limits.
	Registry *registry.Registry
	// Cells reads the cells' usage.
	Cells Cells
	// Account is the billing organization.
	Account Account
	// DefaultPlan is the plan of a new subscription.
	DefaultPlan string
	// Window is the metering window, [DefaultWindow] when 0; the windows
	// are aligned on it from the Unix epoch.
	Window time.Duration
	// Lag is how long after a window ends it is metered, [DefaultLag]
	// when 0 and none when negative.
	Lag time.Duration
	// MaxWindows bounds the windows of a cell metered in a run,
	// [DefaultMaxWindows] when 0.
	MaxWindows int
	// Now is the clock, time.Now when nil.
	Now func() time.Time
	// Log reports the runs; nil discards.
	Log *slog.Logger
}

// Biller syncs the subscriptions and meters the usage.
type Biller struct {
	cfg Config
}

// New returns the biller of cfg.
func New(cfg Config) *Biller {
	if cfg.Window <= 0 {
		cfg.Window = DefaultWindow
	}
	switch {
	case cfg.Lag == 0:
		cfg.Lag = DefaultLag
	case cfg.Lag < 0:
		cfg.Lag = 0
	}
	if cfg.MaxWindows <= 0 {
		cfg.MaxWindows = DefaultMaxWindows
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	return &Biller{cfg: cfg}
}

// Run syncs and meters every interval until ctx ends, logging the
// failures.
func (b *Biller) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if err := b.RunOnce(ctx); err != nil && ctx.Err() == nil {
			b.cfg.Log.WarnContext(ctx, "billing: run", slog.Any("error", err))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// RunOnce syncs, then meters, and joins their errors.
func (b *Biller) RunOnce(ctx context.Context) error {
	entries, err := b.entries(ctx)
	if err != nil {
		return err
	}
	return errors.Join(b.sync(ctx, entries), b.meter(ctx, entries))
}

// Sync gives every organization of the directory its subscription and
// its plan's limits; it goes through every organization, and joins the
// errors of those it could not sync.
func (b *Biller) Sync(ctx context.Context) error {
	entries, err := b.entries(ctx)
	if err != nil {
		return err
	}
	return b.sync(ctx, entries)
}

// Meter meters the windows of every serving cell that ended at least the
// lag ago, at most MaxWindows each; it goes through every cell, and joins
// the errors of those it could not meter.
func (b *Biller) Meter(ctx context.Context) error {
	entries, err := b.entries(ctx)
	if err != nil {
		return err
	}
	return b.meter(ctx, entries)
}

// entries returns the organizations of every region.
func (b *Biller) entries(ctx context.Context) ([]directory.Entry, error) {
	var out []directory.Entry
	for _, r := range b.cfg.Registry.Regions {
		es, _, err := b.cfg.Directory.Snapshot(ctx, r.Code)
		if err != nil {
			return nil, fmt.Errorf("billing: %w", err)
		}
		out = append(out, es...)
	}
	return out, nil
}

func (b *Biller) sync(ctx context.Context, entries []directory.Entry) error {
	var errs []error
	for _, e := range entries {
		if err := b.syncOne(ctx, e); err != nil {
			errs = append(errs, fmt.Errorf("organization %s: %w", e.ID, err))
		}
	}
	return errors.Join(errs...)
}

func (b *Biller) syncOne(ctx context.Context, e directory.Entry) error {
	plan, err := b.cfg.Account.Plan(ctx, e.ID)
	if errors.Is(err, ErrNoSubscription) {
		if b.cfg.DefaultPlan == "" {
			return errors.New("billing: no subscription, and no default plan")
		}
		if err := b.cfg.Account.Subscribe(ctx, e, b.cfg.DefaultPlan); err != nil {
			return err
		}
		b.cfg.Log.InfoContext(ctx, "billing: subscribed", slog.String("organization_id", e.ID), slog.String("plan", b.cfg.DefaultPlan))
		plan, err = b.cfg.DefaultPlan, nil
	}
	if err != nil {
		return err
	}
	p, ok := b.cfg.Registry.Plan(plan)
	if !ok {
		b.cfg.Log.DebugContext(ctx, "billing: the plan has no limits in the registry", slog.String("organization_id", e.ID), slog.String("plan", plan))
		return nil
	}
	want := directory.Limits{RequestsPerSecond: p.Limits.RequestsPerSecond, Burst: p.Limits.Burst, MaxBodyBytes: int64(p.Limits.MaxBodyBytes)}
	if e.Limits == want {
		return nil
	}
	if _, err := b.cfg.Directory.SetLimits(ctx, e.ID, want); err != nil {
		return err
	}
	b.cfg.Log.InfoContext(ctx, "billing: limits set", slog.String("organization_id", e.ID), slog.String("plan", plan))
	return nil
}

func (b *Biller) meter(ctx context.Context, entries []directory.Entry) error {
	known := make(map[string]bool, len(entries))
	for _, e := range entries {
		known[e.ID] = true
	}
	var errs []error
	for _, c := range b.cfg.Registry.Cells {
		if !c.State.Serves() {
			continue
		}
		if err := b.meterCell(ctx, c, entries, known); err != nil {
			errs = append(errs, fmt.Errorf("cell %s: %w", c.ID, err))
		}
	}
	return errors.Join(errs...)
}

func (b *Biller) meterCell(ctx context.Context, c registry.Cell, entries []directory.Entry, known map[string]bool) error {
	from, ok, err := b.cfg.Directory.MeteredUntil(ctx, c.ID)
	if err != nil {
		return err
	}
	if !ok {
		// Never metered: from the window of its first organization.
		for _, e := range entries {
			if e.Cell == c.ID && (!ok || e.CreatedAt.Before(from)) {
				from, ok = e.CreatedAt, true
			}
		}
		if !ok {
			return nil
		}
		from = from.UTC().Truncate(b.cfg.Window)
	}
	horizon := b.cfg.Now().Add(-b.cfg.Lag)
	for range b.cfg.MaxWindows {
		to := from.Add(b.cfg.Window)
		if to.After(horizon) {
			return nil
		}
		us, err := b.cfg.Cells.Usage(ctx, c, from, to)
		if err != nil {
			return err
		}
		events := b.events(us, from, to, known)
		for batch := range slices.Chunk(events, maxBatch) {
			if err := b.cfg.Account.Send(ctx, batch); err != nil {
				return err
			}
		}
		if err := b.cfg.Directory.SetMeteredUntil(ctx, c.ID, to); err != nil {
			return err
		}
		b.cfg.Log.DebugContext(ctx, "billing: metered", slog.String("cell", c.ID), slog.Time("from", from), slog.Time("to", to), slog.Int("events", len(events)))
		from = to
	}
	return nil
}

// events turns the usage of the window [from, to) of the organizations
// known to the directory into events, billed just before the window's
// end, so that they fall inside a subscription started during it.
func (b *Biller) events(us []Usage, from, to time.Time, known map[string]bool) []Event {
	at := to.Add(-time.Millisecond)
	window := strconv.FormatInt(from.Unix(), 10)
	var out []Event
	for _, u := range us {
		if !known[u.Organization] {
			continue
		}
		for _, m := range []struct {
			code  string
			value int64
		}{{MetricEvents, u.EventsIngested}, {MetricInvoices, u.InvoicesFinalized}, {MetricCustomers, u.Customers}} {
			if m.value > 0 {
				out = append(out, Event{
					TransactionID: u.Organization + ":" + m.code + ":" + window, Subscription: u.Organization,
					Code: m.code, Timestamp: at, Value: m.value,
				})
			}
		}
	}
	return out
}
