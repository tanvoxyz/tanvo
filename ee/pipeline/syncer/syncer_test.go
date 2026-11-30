// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package syncer_test

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/ee/pipeline/config"
	"github.com/tanvoxyz/tanvo/ee/pipeline/dest"
	"github.com/tanvoxyz/tanvo/ee/pipeline/internal/testenv"
	"github.com/tanvoxyz/tanvo/ee/pipeline/store"
	"github.com/tanvoxyz/tanvo/ee/pipeline/syncer"
	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

var server *testenv.Server

func TestMain(m *testing.M) {
	flag.Parse()
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	s, err := testenv.Start(ctx)
	cancel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "syncer tests: %v\n", err)
		return 1
	}
	server = s
	code := m.Run()
	ctx, cancel = context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := s.Close(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "syncer tests: %v\n", err)
	}
	return code
}

// fake is a destination keeping the rows written by table, failing the
// writes to fail.
type fake struct {
	prepared []string
	rows     map[string][]table.Row
	tables   map[string]table.Table
	fail     string
}

func (f *fake) Prepare(_ context.Context, t table.Table) error {
	f.prepared = append(f.prepared, t.Name)
	return nil
}

func (f *fake) Write(_ context.Context, t table.Table, rows []table.Row) error {
	if t.Name == f.fail {
		return errors.New("write failed")
	}
	f.rows[t.Name] = append(f.rows[t.Name], rows...)
	f.tables[t.Name] = t
	return nil
}

// column returns the values of col in the rows written to name.
func (f *fake) column(name, col string) []any {
	var out []any
	for _, r := range f.rows[name] {
		out = append(out, r[f.tables[name].Index(col)])
	}
	return out
}

var t0 = time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)

func TestRun(t *testing.T) {
	e := server.New(t)
	ctx := t.Context()
	org, other := e.Org(), e.Org()
	p1 := e.Plan(org, "a", t0)
	p2 := e.Plan(org, "b", t0.Add(time.Second))
	e.Plan(other, "x", t0)

	f := &fake{rows: map[string][]table.Row{}, tables: map[string]table.Table{}}
	st := store.New(e.Reader, store.Options{})
	s, err := syncer.New(syncer.Options{
		Store: st,
		Open: func(context.Context, config.Destination) (dest.Destination, error) {
			return f, nil
		},
		ReconcileInterval: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	c := config.Sync{
		Name: "warehouse", OrganizationID: org, Views: []string{"plans"}, TablePrefix: "tanvo_", BatchSize: 1,
		Interval:    config.Duration(time.Hour),
		Destination: config.Destination{S3: &config.S3{Bucket: "b", Region: "eu-west-1"}},
	}
	runOnce := func(want syncer.Result) {
		t.Helper()
		got, err := s.Run(ctx, c)
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Run() = %+v, want %+v", got, want)
		}
	}

	// The first run copies everything, the deletion records included,
	// and reconciles.
	runOnce(syncer.Result{Rows: map[string]int{"exports_plans": 2}, Reconciled: true})
	if got, want := f.column("tanvo_plans", "id"), []any{p1, p2}; !reflect.DeepEqual(got, want) {
		t.Errorf("plans = %v, want %v", got, want)
	}
	if want := []string{"tanvo_plans", "tanvo_record_deletions"}; !reflect.DeepEqual(f.prepared, want) {
		t.Errorf("prepared = %v, want %v", f.prepared, want)
	}

	// A change and a core deletion record; no reconciliation within the
	// hour.
	e.Exec("UPDATE plans SET name = 'A', updated_at = $2 WHERE id = $1", p1, t0.Add(time.Minute))
	fee := "00000000-0000-0000-0000-00000000fee1"
	e.Deletion(org, fee, t0.Add(time.Minute))
	runOnce(syncer.Result{Rows: map[string]int{"exports_plans": 1, table.DeletionsView: 1}})
	if got, want := f.column("tanvo_plans", "name"), []any{"Plan a", "Plan b", "A"}; !reflect.DeepEqual(got, want) {
		t.Errorf("plan names = %v, want %v", got, want)
	}
	if got, want := f.column("tanvo_record_deletions", "record_id"), []any{fee}; !reflect.DeepEqual(got, want) {
		t.Errorf("deleted = %v, want %v", got, want)
	}

	// A soft-deleted plan leaves the view without a deletion record: the
	// reconciliation writes one.
	e.Exec("UPDATE plans SET status = 'deleted', updated_at = $2 WHERE id = $1", p2, t0.Add(2*time.Minute))
	e.Exec("UPDATE pipeline.syncs SET reconciled_at = reconciled_at - interval '2 hours'")
	runOnce(syncer.Result{Rows: map[string]int{}, Deleted: 1, Reconciled: true})
	rows := f.rows["tanvo_record_deletions"]
	if len(rows) != 2 {
		t.Fatalf("deletion records = %d, want 2", len(rows))
	}
	d := f.tables["tanvo_record_deletions"]
	got := map[string]any{}
	for _, col := range []string{"organization_id", "table_name", "record_id"} {
		got[col] = rows[1][d.Index(col)]
	}
	if want := map[string]any{"organization_id": org, "table_name": "plans", "record_id": p2}; !reflect.DeepEqual(got, want) {
		t.Errorf("deletion record = %v, want %v", got, want)
	}
	if at, ok := rows[1][d.Index("deleted_at")].(time.Time); !ok || at.IsZero() {
		t.Errorf("deleted_at = %v, want the run's time", rows[1][d.Index("deleted_at")])
	}

	// The deletion is written once.
	e.Exec("UPDATE pipeline.syncs SET reconciled_at = reconciled_at - interval '2 hours'")
	runOnce(syncer.Result{Rows: map[string]int{}, Reconciled: true})

	// Another destination needs a reset.
	moved := c
	moved.Destination = config.Destination{S3: &config.S3{Bucket: "other", Region: "eu-west-1"}}
	if _, err := s.Run(ctx, moved); !errors.Is(err, store.ErrTargetChanged) {
		t.Errorf("Run(another destination) error = %v, want ErrTargetChanged", err)
	}

	// A sync another process runs is skipped.
	unlock, _, err := st.Lock(ctx, c.Name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(ctx, c); !errors.Is(err, syncer.ErrLocked) {
		t.Errorf("Run(locked) error = %v, want ErrLocked", err)
	}
	unlock()
}

func TestRunFailure(t *testing.T) {
	e := server.New(t)
	ctx := t.Context()
	org := e.Org()
	e.Plan(org, "a", t0)
	f := &fake{rows: map[string][]table.Row{}, tables: map[string]table.Table{}, fail: "plans"}
	st := store.New(e.Reader, store.Options{})
	s, err := syncer.New(syncer.Options{
		Store: st,
		Open: func(context.Context, config.Destination) (dest.Destination, error) {
			return f, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	c := config.Sync{
		Name: "w", OrganizationID: org, BatchSize: 100,
		Destination: config.Destination{ClickHouse: &config.ClickHouse{URL: "http://ch:8123"}},
	}
	if _, err := s.Run(ctx, c); err == nil {
		t.Fatal("Run() error = nil, want the write's")
	}
	// The views that did not fail advanced; the failed one did not.
	state, err := st.Begin(ctx, "w", org, c.Destination.Target())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := state.Cursors["exports_plans"]; ok {
		t.Error("the failed view's cursor advanced")
	}
	if !state.ReconciledAt.IsZero() {
		t.Error("a failed run reconciled")
	}
	// The other views were copied, every view when none is configured.
	if !slices.Contains(f.prepared, "fees") || !slices.Contains(f.prepared, "record_deletions") {
		t.Errorf("prepared = %v, want every view", f.prepared)
	}

	// The next run copies the view.
	f.fail = ""
	res, err := s.Run(ctx, c)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if res.Rows["exports_plans"] != 1 {
		t.Errorf("rows = %v, want the plan", res.Rows)
	}

	// An unknown view fails the run.
	c.Views = []string{"nothing"}
	if _, err := s.Run(ctx, c); err == nil {
		t.Error("Run(unknown view) error = nil, want one")
	}
}
