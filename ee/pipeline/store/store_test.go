// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package store_test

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

	"github.com/tanvoxyz/tanvo/ee/pipeline/internal/testenv"
	"github.com/tanvoxyz/tanvo/ee/pipeline/store"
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
		fmt.Fprintf(os.Stderr, "store tests: %v\n", err)
		return 1
	}
	server = s
	code := m.Run()
	ctx, cancel = context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := s.Close(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "store tests: %v\n", err)
	}
	return code
}

var t0 = time.Date(2026, 11, 1, 9, 0, 0, 123456000, time.UTC)

func TestTable(t *testing.T) {
	e := server.New(t)
	st := store.New(e.Reader, store.Options{})
	views, err := st.Views(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"exports_plans", "exports_fees", table.DeletionsView} {
		if !slices.Contains(views, v) {
			t.Errorf("Views() lacks %s", v)
		}
	}
	tbl, err := st.Table(t.Context(), "exports_plans", "tanvo_")
	if err != nil {
		t.Fatalf("Table() error = %v", err)
	}
	if tbl.Name != "tanvo_plans" {
		t.Errorf("Name = %s, want tanvo_plans", tbl.Name)
	}
	types := map[string]table.Type{}
	for _, c := range tbl.Columns {
		types[c.Name] = c.Type
	}
	want := map[string]table.Type{
		"id": table.String, "code": table.String, "amount": table.Int64, "trial_period_days": table.Int64,
		"pay_in_advance": table.Bool, "metadata": table.JSON, "tax_ids": table.JSON, "updated_at": table.Timestamp,
	}
	for name, w := range want {
		if got := types[name]; got != w {
			t.Errorf("type of %s = %s, want %s", name, got, w)
		}
	}
	if _, err := st.Table(t.Context(), "exports_nothing", ""); err == nil {
		t.Error("Table(exports_nothing) error = nil, want one")
	}
}

func TestRead(t *testing.T) {
	e := server.New(t)
	ctx := t.Context()
	st := store.New(e.Reader, store.Options{})
	org, other := e.Org(), e.Org()
	p1 := e.Plan(org, "a", t0)
	p2 := e.Plan(org, "b", t0.Add(time.Minute))
	p3 := e.Plan(org, "c", t0.Add(time.Minute))
	e.Plan(other, "x", t0)
	e.Plan(org, "late", t0.Add(time.Hour))
	tbl, err := st.Table(ctx, "exports_plans", "")
	if err != nil {
		t.Fatal(err)
	}
	ids := func(rows []table.Row) []string {
		var out []string
		for _, r := range rows {
			out = append(out, r[tbl.Index("id")].(string))
		}
		return out
	}
	until := t0.Add(30 * time.Minute)
	rows, c, err := st.Read(ctx, org, tbl, store.Cursor{}, until, 2)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	// p2 and p3 share updated_at, ordered by id.
	second, third := p2, p3
	if p3 < p2 {
		second, third = p3, p2
	}
	if got, want := ids(rows), []string{p1, second}; !reflect.DeepEqual(got, want) {
		t.Errorf("first page = %v, want %v", got, want)
	}
	if want := (store.Cursor{UpdatedAt: t0.Add(time.Minute), ID: second, Rows: 2}); c != want {
		t.Errorf("cursor = %+v, want %+v", c, want)
	}
	row := rows[0]
	for name, want := range map[string]any{
		"code": "a", "amount": int64(1999), "pay_in_advance": false, "trial_period_days": int64(0),
		"metadata": `[{"key": "tier", "value": "gold"}]`, "tax_ids": "[]", "updated_at": t0, "description": nil,
	} {
		if got := row[tbl.Index(name)]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %#v, want %#v", name, got, want)
		}
	}
	rows, c, err = st.Read(ctx, org, tbl, c, until, 2)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if got, want := ids(rows), []string{third}; !reflect.DeepEqual(got, want) {
		t.Errorf("second page = %v, want %v", got, want)
	}
	if c.Rows != 3 {
		t.Errorf("rows = %d, want 3", c.Rows)
	}
	if rows, _, _ = st.Read(ctx, org, tbl, c, until, 2); len(rows) != 0 {
		t.Errorf("third page = %d rows, want 0", len(rows))
	}
}

func TestState(t *testing.T) {
	e := server.New(t)
	ctx := t.Context()
	now := t0
	st := store.New(e.Reader, store.Options{Now: func() time.Time { return now }})
	org := e.Org()
	p1, p2 := e.Plan(org, "a", t0), e.Plan(org, "b", t0)
	tbl, err := st.Table(ctx, "exports_plans", "")
	if err != nil {
		t.Fatal(err)
	}
	s, err := st.Begin(ctx, "s", org, "s3://b")
	if err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	if len(s.Cursors) != 0 || !s.ReconciledAt.IsZero() {
		t.Errorf("new state = %+v, want none", s)
	}
	c := store.Cursor{UpdatedAt: t0, ID: p2, Rows: 2}
	if err := st.Advance(ctx, "s", "exports_plans", c, []string{p1, p2}); err != nil {
		t.Fatalf("Advance() error = %v", err)
	}
	if err := st.Finish(ctx, "s", true); err != nil {
		t.Fatalf("Finish() error = %v", err)
	}
	if s, err = st.Begin(ctx, "s", org, "s3://b"); err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	if got := s.Cursors["exports_plans"]; got != c {
		t.Errorf("cursor = %+v, want %+v", got, c)
	}
	if !s.ReconciledAt.Equal(t0) {
		t.Errorf("reconciled at = %v, want %v", s.ReconciledAt, t0)
	}
	if _, err := st.Begin(ctx, "s", org, "s3://other"); !errors.Is(err, store.ErrTargetChanged) {
		t.Errorf("Begin(other target) error = %v, want ErrTargetChanged", err)
	}

	missing := func() []string {
		t.Helper()
		ids, err := st.Missing(ctx, "s", org, tbl, 10)
		if err != nil {
			t.Fatalf("Missing() error = %v", err)
		}
		return ids
	}
	if got := missing(); len(got) != 0 {
		t.Errorf("Missing() = %v, want none", got)
	}
	e.Exec("UPDATE plans SET status = 'deleted' WHERE id = $1", p2)
	if got, want := missing(), []string{p2}; !reflect.DeepEqual(got, want) {
		t.Errorf("Missing() = %v, want %v", got, want)
	}
	if err := st.Forget(ctx, "s", "exports_plans", []string{p2}); err != nil {
		t.Fatalf("Forget() error = %v", err)
	}
	if got := missing(); len(got) != 0 {
		t.Errorf("Missing() after Forget() = %v, want none", got)
	}

	if ok, err := st.Reset(ctx, "s", []string{"exports_fees"}); err != nil || ok {
		t.Errorf("Reset(exports_fees) = %v, %v, want false, nil", ok, err)
	}
	if ok, err := st.Reset(ctx, "s", []string{"exports_plans"}); err != nil || !ok {
		t.Errorf("Reset(exports_plans) = %v, %v, want true, nil", ok, err)
	}
	if s, _ = st.Begin(ctx, "s", org, "s3://b"); len(s.Cursors) != 0 {
		t.Errorf("cursors after Reset() = %v, want none", s.Cursors)
	}
	if ok, err := st.Reset(ctx, "s", nil); err != nil || !ok {
		t.Errorf("Reset() = %v, %v, want true, nil", ok, err)
	}
	if _, err := st.Begin(ctx, "s", org, "s3://other"); err != nil {
		t.Errorf("Begin(other target) after Reset() error = %v", err)
	}
}

func TestLock(t *testing.T) {
	e := server.New(t)
	ctx := t.Context()
	st := store.New(e.Reader, store.Options{})
	unlock, ok, err := st.Lock(ctx, "s")
	if err != nil || !ok {
		t.Fatalf("Lock() = %v, %v, want true, nil", ok, err)
	}
	if _, ok, err := st.Lock(ctx, "s"); err != nil || ok {
		t.Errorf("second Lock() = %v, %v, want false, nil", ok, err)
	}
	other, ok, err := st.Lock(ctx, "t")
	if err != nil || !ok {
		t.Errorf("Lock(t) = %v, %v, want true, nil", ok, err)
	} else {
		other()
	}
	unlock()
	again, ok, err := st.Lock(ctx, "s")
	if err != nil || !ok {
		t.Fatalf("Lock() after unlock = %v, %v, want true, nil", ok, err)
	}
	again()
}
