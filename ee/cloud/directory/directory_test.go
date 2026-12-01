// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package directory_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tanvoxyz/tanvo/ee/cloud/directory"
	"github.com/tanvoxyz/tanvo/ee/cloud/internal/pgtest"
)

var env pgtest.Env

func TestMain(m *testing.M) {
	os.Exit(env.Run(m, func(ctx context.Context, pool *pgxpool.Pool) error {
		return directory.Migrate(ctx, pool, slog.New(slog.DiscardHandler))
	}))
}

func now() time.Time { return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) }

func newStore(t *testing.T) *directory.Store { return directory.New(env.Pool(t), now) }

// create creates an active organization named name in region and cell.
func create(t *testing.T, s *directory.Store, name, region, cell, creator string) directory.Entry {
	t.Helper()
	e, _, err := s.Begin(t.Context(), directory.NewOrganization{
		ID: uuid.NewString(), Name: name, Region: region, Cell: cell, Creator: creator, RequestID: uuid.NewString(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if e, err = s.Activate(t.Context(), e.ID); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestBegin(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	n := directory.NewOrganization{ID: uuid.NewString(), Name: "Acme Inc.", Region: "fra", Cell: "fra-1", Creator: "u1", RequestID: "request-1"}
	e, created, err := s.Begin(ctx, n)
	if err != nil || !created || e.Slug != "acme-inc" || e.State != directory.StateCreating || e.Epoch != 1 {
		t.Fatalf("Begin() got = %+v %v (%v), want = acme-inc creating at epoch 1", e, created, err)
	}
	again, created, err := s.Begin(ctx, directory.NewOrganization{ID: uuid.NewString(), Name: "Other", Region: "ams", Cell: "ams-1", Creator: "u1", RequestID: "request-1"})
	if err != nil || created || again.ID != e.ID {
		t.Errorf("Begin() retried got = %s %v (%v), want = %s not created", again.ID, created, err, e.ID)
	}
	for _, tt := range []struct{ name, slug string }{
		{"Acme Inc", "acme-inc-2"},
		{"ACME, inc!", "acme-inc-3"},
		{"ab", "ab-org"},
		{"æøå", "org"},
	} {
		got := create(t, s, tt.name, "fra", "fra-1", "u2")
		if got.Slug != tt.slug {
			t.Errorf("slug of %q got = %q, want = %q", tt.name, got.Slug, tt.slug)
		}
	}
	if err := s.Claim(ctx, directory.Claim{Kind: directory.ClaimOrganizationSlug, Key: "acme-inc", Owner: "someone"}); !errors.As(err, new(*directory.ConflictError)) {
		t.Errorf("Claim() of a created slug got = %v, want = a conflict", err)
	}
}

func TestFeed(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	a := create(t, s, "A", "fra", "fra-1", "u1")
	b := create(t, s, "B", "fra", "fra-2", "u1")
	create(t, s, "C", "ams", "ams-1", "u1")
	if _, _, err := s.Begin(ctx, directory.NewOrganization{ID: uuid.NewString(), Name: "D", Region: "fra", Cell: "fra-1", Creator: "u1", RequestID: "pending"}); err != nil {
		t.Fatal(err)
	}

	snap, ver, err := s.Snapshot(ctx, "fra")
	if err != nil || len(snap) != 2 {
		t.Fatalf("Snapshot() got = %d entries (%v), want = 2", len(snap), err)
	}
	moved, err := s.SetPlacement(ctx, a.ID, directory.Placement{Cell: "fra-2", State: directory.StateActive, Epoch: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPlacement(ctx, a.ID, directory.Placement{Cell: "fra-1", State: directory.StateActive, Epoch: 1}); !errors.Is(err, directory.ErrStaleEpoch) {
		t.Errorf("SetPlacement() at a lower epoch got = %v, want = ErrStaleEpoch", err)
	}
	limited, err := s.SetLimits(ctx, b.ID, directory.Limits{RequestsPerSecond: 50, Burst: 100, MaxBodyBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name    string
		after   int64
		limit   int
		want    []string
		wantVer int64
	}{
		{name: "after the snapshot", after: ver, limit: 10, want: []string{a.ID, b.ID}, wantVer: limited.Version},
		{name: "one at a time", after: ver, limit: 1, want: []string{a.ID}, wantVer: moved.Version},
		{name: "nothing new", after: limited.Version, limit: 10, wantVer: limited.Version},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, v, err := s.Changes(ctx, "fra", tt.after, tt.limit)
			if err != nil {
				t.Fatal(err)
			}
			ids := make([]string, len(got))
			for i, e := range got {
				ids[i] = e.ID
			}
			if fmt.Sprint(ids) != fmt.Sprint(tt.want) || v != tt.wantVer {
				t.Errorf("Changes() got = %v at %d, want = %v at %d", ids, v, tt.want, tt.wantVer)
			}
		})
	}
	got, err := s.Get(ctx, b.ID)
	if err != nil || got.Limits.Burst != 100 || got.Limits.MaxBodyBytes != 1<<20 {
		t.Errorf("Get() got = %+v (%v), want = the limits", got, err)
	}
	if _, err := s.Get(ctx, uuid.NewString()); !errors.Is(err, directory.ErrNotFound) {
		t.Errorf("Get() of a missing organization got = %v, want = ErrNotFound", err)
	}
}

// TestFeedOrder checks that concurrent writers never let a reader see a
// version before a lower one commits.
func TestFeedOrder(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	var wg sync.WaitGroup
	const writers = 8
	for i := range writers {
		wg.Go(func() { create(t, s, fmt.Sprintf("Org %d", i), "fra", "fra-1", "u1") })
	}
	seen, after := map[string]bool{}, int64(0)
	deadline := time.Now().Add(10 * time.Second)
	for len(seen) < writers && time.Now().Before(deadline) {
		got, v, err := s.Changes(ctx, "fra", after, 1000)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range got {
			seen[e.ID] = true
		}
		after = v
	}
	wg.Wait()
	if len(seen) != writers {
		t.Errorf("entries seen by following the feed got = %d, want = %d", len(seen), writers)
	}
}

func TestClaims(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	c := func(kind, key, owner string) directory.Claim {
		return directory.Claim{Kind: kind, Key: key, Owner: owner}
	}
	if err := s.Claim(ctx, c("user_email", "a@b.c", "u1"), c("user_email", "d@e.f", "u1")); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name     string
		claims   []directory.Claim
		conflict bool
	}{
		{name: "the owner again", claims: []directory.Claim{c("user_email", "a@b.c", "u1")}},
		{name: "another owner", claims: []directory.Claim{c("user_email", "x@y.z", "u2"), c("user_email", "a@b.c", "u2")}, conflict: true},
		{name: "the same key of another kind", claims: []directory.Claim{c("sso_domain", "a@b.c", "u2")}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := s.Claim(ctx, tt.claims...)
			var ce *directory.ConflictError
			if got := errors.As(err, &ce); got != tt.conflict || (err != nil && !tt.conflict) {
				t.Errorf("Claim() got = %v, want conflict = %v", err, tt.conflict)
			}
		})
	}
	// The refused call kept nothing.
	if err := s.Claim(ctx, c("user_email", "x@y.z", "u3")); err != nil {
		t.Errorf("Claim() of a key a refused call named got = %v, want = nil", err)
	}
	if err := s.Release(ctx, c("user_email", "a@b.c", "u2"), c("user_email", "d@e.f", "u1")); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		claim    directory.Claim
		conflict bool
	}{
		{c("user_email", "a@b.c", "u2"), true},
		{c("user_email", "d@e.f", "u2"), false},
	} {
		if err := s.Claim(ctx, tt.claim); (err != nil) != tt.conflict {
			t.Errorf("Claim(%s) after Release() got = %v, want conflict = %v", tt.claim.Key, err, tt.conflict)
		}
	}
}

func TestMemberOrganizations(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	b := create(t, s, "Beta", "fra", "fra-1", "u1")
	a := create(t, s, "Alpha", "ams", "ams-1", "u1")
	other := create(t, s, "Other", "fra", "fra-1", "u1")
	member := func(user string, e directory.Entry) directory.Claim {
		return directory.Claim{Kind: directory.ClaimMembership, Key: user + ":" + e.ID, Owner: e.ID}
	}
	user := uuid.NewString()
	if err := s.Claim(ctx, member(user, b), member(user, a), member(user+"0", other)); err != nil {
		t.Fatal(err)
	}
	got, err := s.MemberOrganizations(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(got))
	for i, e := range got {
		names[i] = e.Name
	}
	if strings.Join(names, ",") != "Alpha,Beta" {
		t.Errorf("MemberOrganizations() got = %v, want = [Alpha Beta]", names)
	}
}

func TestMoves(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	e := create(t, s, "Acme", "fra", "fra-1", "u1")

	m, err := s.StartMove(ctx, e.ID, "fra-2")
	if err != nil || m.State != directory.MoveRunning || m.Source != "fra-1" || m.Target != "fra-2" || m.SourceEpoch != 1 {
		t.Fatalf("StartMove() got = %+v (%v), want = running fra-1 → fra-2 from epoch 1", m, err)
	}
	if _, err := s.StartMove(ctx, e.ID, "fra-3"); !errors.Is(err, directory.ErrMoveRunning) {
		t.Errorf("StartMove() beside a running move error got = %v, want = %v", err, directory.ErrMoveRunning)
	}
	if _, err := s.StartMove(ctx, uuid.NewString(), "fra-2"); !errors.Is(err, directory.ErrNotFound) {
		t.Errorf("StartMove() of an unknown organization error got = %v, want = %v", err, directory.ErrNotFound)
	}
	if m, err = s.FailMove(ctx, m.ID, errors.New("cell unreachable")); err != nil || m.Attempts != 1 || m.Error != "cell unreachable" {
		t.Errorf("FailMove() got = %+v (%v), want = 1 attempt with the error", m, err)
	}
	if running, err := s.RunningMoves(ctx); err != nil || len(running) != 1 || running[0].ID != m.ID {
		t.Errorf("RunningMoves() got = %+v (%v), want = [%d]", running, err, m.ID)
	}
	if _, err := s.CompleteMove(ctx, m.ID, 1); !errors.Is(err, directory.ErrStaleEpoch) {
		t.Errorf("CompleteMove() at the source's epoch error got = %v, want = %v", err, directory.ErrStaleEpoch)
	}
	for range 2 {
		if m, err = s.CompleteMove(ctx, m.ID, 2); err != nil || m.State != directory.MoveCompleted || m.Epoch != 2 {
			t.Fatalf("CompleteMove() got = %+v (%v), want = completed at epoch 2", m, err)
		}
	}
	got, err := s.Get(ctx, e.ID)
	if err != nil || got.Cell != "fra-2" || got.State != directory.StateActive || got.Epoch != 2 || got.Version <= e.Version {
		t.Errorf("entry after the move got = %+v (%v), want = active in fra-2 at epoch 2, at a later version", got, err)
	}
	if _, err := s.RollBackMove(ctx, m.ID, "late"); err == nil {
		t.Error("RollBackMove() of a completed move error got = nil, want = refused")
	}

	// A move rolled back leaves the entry as it was.
	back, err := s.StartMove(ctx, e.ID, "fra-1")
	if err != nil || back.Source != "fra-2" || back.SourceEpoch != 2 {
		t.Fatalf("StartMove() back got = %+v (%v), want = from fra-2 at epoch 2", back, err)
	}
	if back, err = s.RollBackMove(ctx, back.ID, "copy failed"); err != nil || back.State != directory.MoveRolledBack || back.Epoch != 2 || back.Error != "copy failed" {
		t.Errorf("RollBackMove() got = %+v (%v), want = rolled back at epoch 2", back, err)
	}
	if after, err := s.Get(ctx, e.ID); err != nil || after.Cell != "fra-2" || after.Version != got.Version {
		t.Errorf("entry after the rollback got = %+v (%v), want = unchanged", after, err)
	}
	if running, err := s.RunningMoves(ctx); err != nil || len(running) != 0 {
		t.Errorf("RunningMoves() got = %+v (%v), want = none", running, err)
	}

	// A read-only organization does not move.
	if _, err := s.SetPlacement(ctx, e.ID, directory.Placement{Cell: "fra-2", State: directory.StateReadOnly, Epoch: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartMove(ctx, e.ID, "fra-1"); !errors.Is(err, directory.ErrNotActive) {
		t.Errorf("StartMove() of a read-only organization error got = %v, want = %v", err, directory.ErrNotActive)
	}
}

// TestMetering records how far a cell is metered, never backwards.
func TestMetering(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	if _, ok, err := s.MeteredUntil(ctx, "fra-1"); err != nil || ok {
		t.Fatalf("MeteredUntil() of a new cell got = %v (%v), want = not metered", ok, err)
	}
	at := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	for _, set := range []time.Time{at.Add(-time.Hour), at, at.Add(-2 * time.Hour)} {
		if err := s.SetMeteredUntil(ctx, "fra-1", set); err != nil {
			t.Fatal(err)
		}
	}
	if got, ok, err := s.MeteredUntil(ctx, "fra-1"); err != nil || !ok || !got.Equal(at) {
		t.Errorf("MeteredUntil() got = %v %v (%v), want = %v", got, ok, err, at)
	}
	if _, ok, err := s.MeteredUntil(ctx, "fra-2"); err != nil || ok {
		t.Errorf("MeteredUntil() of another cell got = %v (%v), want = not metered", ok, err)
	}
}
