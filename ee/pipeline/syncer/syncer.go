// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package syncer runs the syncs: it copies the rows of the export views
// changed since the last run to the destination, then advances the
// cursors, and from time to time writes the deletions of the rows that
// left the views.
//
// A run reads each view by (updated_at, id) up to the database's clock
// less the lag, which leaves transactions in progress the time to commit:
// a row committed later than the lag with an updated_at before the cursor
// is not copied until it changes again, or until the sync is reset.
// Delivery is at least once: a run that fails between writing rows and
// advancing the cursor writes them again.
//
// The core records the deletion of fees, invoice subscriptions and
// applied taxes in exports_record_deletions, which every sync copies.
// Other rows leave the views without a deletion record (a soft-deleted
// plan or billable metric); the reconciliation finds the IDs a
// sync copied that its views no longer have, and writes a deletion record
// for each to the destination's record_deletions table, with the table
// name and the record's ID, as the core does.
package syncer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/tanvoxyz/tanvo/ee/pipeline/config"
	"github.com/tanvoxyz/tanvo/ee/pipeline/dest"
	"github.com/tanvoxyz/tanvo/ee/pipeline/store"
	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

// Columns of the record deletions view.
const (
	columnTableName = "table_name"
	columnRecordID  = "record_id"
)

// ErrLocked reports a sync another process is running.
var ErrLocked = errors.New("syncer: another process is running the sync")

// Options configure a [Syncer].
type Options struct {
	Store *store.Store
	// Open opens a sync's destination.
	Open func(ctx context.Context, d config.Destination) (dest.Destination, error)
	// Lag is how far behind the database's clock a run reads.
	Lag time.Duration
	// ReconcileInterval is the time between two reconciliations of a sync.
	ReconcileInterval time.Duration
	// Gate, when set, returns why no sync may run, such as a lapsed
	// license; nil when they may.
	Gate func() error
	Log  *slog.Logger
	// TracerProvider and MeterProvider are no-ops when nil.
	TracerProvider trace.TracerProvider
	MeterProvider  metric.MeterProvider
}

// Syncer runs syncs.
type Syncer struct {
	o        Options
	tracer   trace.Tracer
	rows     metric.Int64Counter
	runs     metric.Int64Counter
	duration metric.Float64Histogram
}

// New returns the syncer of o.
func New(o Options) (*Syncer, error) {
	if o.Store == nil || o.Open == nil {
		return nil, errors.New("syncer: the store and the destination opener are required")
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.TracerProvider == nil {
		o.TracerProvider = tracenoop.NewTracerProvider()
	}
	if o.MeterProvider == nil {
		o.MeterProvider = metricnoop.NewMeterProvider()
	}
	const scope = "github.com/tanvoxyz/tanvo/ee/pipeline/syncer"
	meter := o.MeterProvider.Meter(scope)
	s := &Syncer{o: o, tracer: o.TracerProvider.Tracer(scope)}
	var err error
	if s.rows, err = meter.Int64Counter("tanvo.pipeline.rows", metric.WithUnit("{row}"),
		metric.WithDescription("Rows written to the destinations, by sync and table.")); err != nil {
		return nil, err
	}
	if s.runs, err = meter.Int64Counter("tanvo.pipeline.runs", metric.WithUnit("{run}"),
		metric.WithDescription("Runs of the syncs, by sync and outcome.")); err != nil {
		return nil, err
	}
	if s.duration, err = meter.Float64Histogram("tanvo.pipeline.run.duration", metric.WithUnit("s"),
		metric.WithDescription("Duration of the runs of the syncs.")); err != nil {
		return nil, err
	}
	return s, nil
}

// Result is what a run did.
type Result struct {
	// Rows counts the rows written by view.
	Rows map[string]int
	// Deleted counts the deletion records written by the reconciliation;
	// Reconciled reports whether it ran.
	Deleted    int
	Reconciled bool
}

// Serve runs each sync on its interval until ctx is done, starting at
// once. A failed run is logged, and retried at the next interval.
func (s *Syncer) Serve(ctx context.Context, syncs []config.Sync) {
	var wg sync.WaitGroup
	for _, c := range syncs {
		wg.Go(func() {
			t := time.NewTicker(time.Duration(c.Interval))
			defer t.Stop()
			for {
				_, err := s.Run(ctx, c)
				switch {
				case errors.Is(err, ErrLocked):
					s.o.Log.InfoContext(ctx, "sync skipped: another process is running it", "sync", c.Name)
				case err != nil && ctx.Err() == nil:
					s.o.Log.ErrorContext(ctx, "sync failed", "sync", c.Name, "organization_id", c.OrganizationID, "error", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		})
	}
	wg.Wait()
}

// Run runs the sync c once.
func (s *Syncer) Run(ctx context.Context, c config.Sync) (res Result, err error) {
	start := time.Now()
	ctx, span := s.tracer.Start(ctx, "pipeline.sync", trace.WithAttributes(
		attribute.String("tanvo.pipeline.sync", c.Name), attribute.String("tanvo.organization_id", c.OrganizationID),
		attribute.String("tanvo.pipeline.destination", c.Destination.Kind())))
	defer func() {
		outcome := "ok"
		switch {
		case errors.Is(err, ErrLocked):
			outcome = "locked"
		case err != nil:
			outcome = "error"
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		attrs := metric.WithAttributes(attribute.String("sync", c.Name), attribute.String("outcome", outcome))
		s.runs.Add(ctx, 1, attrs)
		s.duration.Record(ctx, time.Since(start).Seconds(), attrs)
		span.End()
	}()
	if s.o.Gate != nil {
		if err := s.o.Gate(); err != nil {
			return res, fmt.Errorf("sync %s: %w", c.Name, err)
		}
	}
	unlock, ok, err := s.o.Store.Lock(ctx, c.Name)
	if err != nil {
		return res, err
	}
	if !ok {
		return res, ErrLocked
	}
	defer unlock()
	r := &run{Syncer: s, c: c, res: Result{Rows: map[string]int{}}}
	err = r.run(ctx)
	return r.res, err
}

// run is one run of a sync.
type run struct {
	*Syncer
	c     config.Sync
	res   Result
	d     dest.Destination
	state store.State
	// now is the database's clock at the start of the run.
	now       time.Time
	deletions table.Table
}

func (r *run) run(ctx context.Context) error {
	c := r.c
	log := r.o.Log.With("sync", c.Name, "organization_id", c.OrganizationID)
	var err error
	if r.d, err = r.o.Open(ctx, c.Destination); err != nil {
		return fmt.Errorf("sync %s: destination: %w", c.Name, err)
	}
	if r.state, err = r.o.Store.Begin(ctx, c.Name, c.OrganizationID, c.Destination.Target()); err != nil {
		return fmt.Errorf("sync %s: %w", c.Name, err)
	}
	if r.now, err = r.o.Store.Now(ctx); err != nil {
		return fmt.Errorf("sync %s: %w", c.Name, err)
	}
	views, err := r.views(ctx)
	if err != nil {
		return fmt.Errorf("sync %s: %w", c.Name, err)
	}
	// The deletion records go last, after the rows they delete.
	var errs []error
	for _, view := range views {
		if err := r.copy(ctx, view); err != nil {
			errs = append(errs, fmt.Errorf("sync %s: %s: %w", c.Name, view, err))
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	if r.state.ReconciledAt.IsZero() || r.now.Sub(r.state.ReconciledAt) >= r.o.ReconcileInterval {
		for _, view := range views {
			if view == table.DeletionsView {
				continue
			}
			if err := r.reconcile(ctx, view); err != nil {
				return fmt.Errorf("sync %s: reconcile %s: %w", c.Name, view, err)
			}
		}
		r.res.Reconciled = true
	}
	if err := r.o.Store.Finish(ctx, c.Name, r.res.Reconciled); err != nil {
		return fmt.Errorf("sync %s: %w", c.Name, err)
	}
	total := 0
	for _, n := range r.res.Rows {
		total += n
	}
	log.InfoContext(ctx, "sync done", "rows", total, "deleted", r.res.Deleted, "reconciled", r.res.Reconciled)
	return nil
}

// views returns the sync's views, the deletion records last.
func (r *run) views(ctx context.Context) ([]string, error) {
	readable, err := r.o.Store.Views(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(readable, table.DeletionsView) {
		return nil, fmt.Errorf("the role cannot read %s: grant it with tanvo admin grant-analytics", table.DeletionsView)
	}
	views := readable
	if len(r.c.Views) > 0 {
		views = make([]string, len(r.c.Views))
		for i, v := range r.c.Views {
			views[i] = table.ViewPrefix + v
		}
	}
	out := make([]string, 0, len(views)+1)
	for _, v := range views {
		if !slices.Contains(readable, v) {
			return nil, fmt.Errorf("view %s does not exist or the role cannot read it", v)
		}
		if v != table.DeletionsView && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return append(out, table.DeletionsView), nil
}

// copy writes the rows of view changed since the cursor.
func (r *run) copy(ctx context.Context, view string) error {
	t, err := r.o.Store.Table(ctx, view, r.c.TablePrefix)
	if err != nil {
		return err
	}
	if view == table.DeletionsView {
		r.deletions = t
	}
	if err := r.d.Prepare(ctx, t); err != nil {
		return err
	}
	until := r.now.Add(-r.o.Lag)
	cursor := r.state.Cursors[view]
	id := t.Index(table.ColumnID)
	attrs := metric.WithAttributes(attribute.String("sync", r.c.Name), attribute.String("table", t.Name))
	for {
		rows, next, err := r.o.Store.Read(ctx, r.c.OrganizationID, t, cursor, until, r.c.BatchSize)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		if err := r.d.Write(ctx, t, rows); err != nil {
			return err
		}
		r.rows.Add(ctx, int64(len(rows)), attrs)
		r.res.Rows[view] += len(rows)
		var ids []string
		if view != table.DeletionsView {
			ids = make([]string, len(rows))
			for i, row := range rows {
				ids[i], _ = row[id].(string)
			}
		}
		if err := r.o.Store.Advance(ctx, r.c.Name, view, next, ids); err != nil {
			return err
		}
		cursor = next
		if view == table.DeletionsView {
			if err := r.forget(ctx, t, rows); err != nil {
				return err
			}
		}
		if len(rows) < r.c.BatchSize {
			return nil
		}
	}
}

// forget drops the IDs of the core's deletion records from the copied
// IDs, so that the reconciliation does not delete them again.
func (r *run) forget(ctx context.Context, t table.Table, rows []table.Row) error {
	name, record := t.Index(columnTableName), t.Index(columnRecordID)
	if name < 0 || record < 0 {
		return fmt.Errorf("%s lacks %s or %s", t.View, columnTableName, columnRecordID)
	}
	byView := map[string][]string{}
	for _, row := range rows {
		n, _ := row[name].(string)
		id, _ := row[record].(string)
		byView[table.ViewPrefix+n] = append(byView[table.ViewPrefix+n], id)
	}
	for view, ids := range byView {
		if err := r.o.Store.Forget(ctx, r.c.Name, view, ids); err != nil {
			return err
		}
	}
	return nil
}

// reconcile writes a deletion record for each ID copied from view that
// the view no longer has.
func (r *run) reconcile(ctx context.Context, view string) error {
	t, err := r.o.Store.Table(ctx, view, r.c.TablePrefix)
	if err != nil {
		return err
	}
	attrs := metric.WithAttributes(attribute.String("sync", r.c.Name), attribute.String("table", r.deletions.Name))
	for {
		ids, err := r.o.Store.Missing(ctx, r.c.Name, r.c.OrganizationID, t, r.c.BatchSize)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		rows := make([]table.Row, len(ids))
		for i, id := range ids {
			rows[i] = r.deletion(view, id)
		}
		if err := r.d.Write(ctx, r.deletions, rows); err != nil {
			return err
		}
		r.rows.Add(ctx, int64(len(rows)), attrs)
		r.res.Deleted += len(rows)
		if err := r.o.Store.Forget(ctx, r.c.Name, view, ids); err != nil {
			return err
		}
		if len(ids) < r.c.BatchSize {
			return nil
		}
	}
}

// deletion returns the deletion record of the row id of view, deleted at
// the start of the run.
func (r *run) deletion(view, id string) table.Row {
	row := make(table.Row, len(r.deletions.Columns))
	for i, col := range r.deletions.Columns {
		switch {
		case col.Name == table.ColumnOrganization:
			row[i] = r.c.OrganizationID
		case col.Name == table.ColumnID:
			row[i] = uuid.NewString()
		case col.Name == columnTableName:
			row[i] = strings.TrimPrefix(view, table.ViewPrefix)
		case col.Name == columnRecordID:
			row[i] = id
		case col.Type == table.Timestamp:
			row[i] = r.now
		}
	}
	return row
}
