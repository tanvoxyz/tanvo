// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package moves_test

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
	"github.com/tanvoxyz/tanvo/ee/cloud/moves"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
)

var env pgtest.Env

func TestMain(m *testing.M) {
	os.Exit(env.Run(m, func(ctx context.Context, pool *pgxpool.Pool) error {
		return directory.Migrate(ctx, pool, slog.New(slog.DiscardHandler))
	}))
}

// row is an organization's row in a fake cell.
type row struct {
	state moves.Lifecycle
	epoch int64
	// importing marks a copy a move's replication still writes; the
	// cell's clock leaves it alone.
	importing bool
}

// fault is what happens at a site.
type fault int

const (
	// none lets the site pass.
	none fault = iota
	// crash stops the orchestrator's process there, and the mover's
	// process with it.
	crash
	// kill stops the mover's process alone: the orchestrator sees it
	// fail, with nothing rolled back.
	kill
	// fail makes the step fail: the mover rolls back what it can, a
	// cell does not answer.
	fail
)

func (f fault) String() string { return [...]string{"none", "crash", "kill", "fail"}[f] }

// crashed is the panic that stops the orchestrator's process.
type crashed struct{}

// errKilled is the mover's error when its process is killed.
var errKilled = errors.New("signal: killed")

// world is two fake cells and a fake mover with the semantics of `tanvo
// admin org move`: its lock is held for a move's process and released
// when it ends, however it ends.
type world struct {
	org string

	mu     sync.Mutex
	cells  map[string]map[string]row
	locked bool
	// sites records the sites reached, in order.
	sites []string
	// inject is the fault at the n-th site reached (from 1); 0 is none.
	at    int
	fault fault
	// violations records the states in which two cells bill the
	// organization.
	violations []string
}

func newWorld(org string) *world {
	return &world{org: org, cells: map[string]map[string]row{
		"fra-1": {org: {state: moves.Active, epoch: 1}},
		"fra-2": {},
	}}
}

// site passes a fault site; the world's mutex is held.
func (w *world) site(name string) fault {
	w.sites = append(w.sites, name)
	if len(w.sites) != w.at {
		return none
	}
	if w.fault == crash {
		// The deferred unlocks run as the panic unwinds, as a dead
		// process's locks are released.
		panic(crashed{})
	}
	return w.fault
}

// check records a state in which more than one cell would bill the
// organization: active, and not a copy being imported.
func (w *world) check(step string) {
	var billing []string
	for cell, rows := range w.cells {
		if r, ok := rows[w.org]; ok && r.state == moves.Active && !r.importing {
			billing = append(billing, cell)
		}
	}
	if len(billing) > 1 {
		w.violations = append(w.violations, fmt.Sprintf("after %s: %v bill it", step, billing))
	}
}

// Placement implements [moves.Cells].
func (w *world) Placement(_ context.Context, cell registry.Cell, org string) (moves.Placement, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.site("placement "+cell.ID) == fail {
		return moves.Placement{}, errors.New("unavailable")
	}
	r, ok := w.cells[cell.ID][org]
	if !ok {
		return moves.Placement{}, nil
	}
	return moves.Placement{State: r.state, Epoch: r.epoch}, nil
}

// errInProgress is the mover's refusal beside a running move.
var errInProgress = errors.New("another move of the organization is in progress")

// Move implements [moves.Mover], step by step like the real move.
func (w *world) Move(_ context.Context, spec moves.Spec) (err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.locked {
		return errInProgress
	}
	w.locked = true
	defer func() { w.locked = false }()
	src, dst := w.cells[spec.Source.ID], w.cells[spec.Target.ID]
	org := spec.Organization
	epoch := src[org].epoch
	steps := []struct {
		name string
		do   func()
	}{
		{"copy", func() { dst[org] = row{state: src[org].state, epoch: epoch, importing: true} }},
		{"read_only", func() {
			src[org] = row{state: moves.ReadOnly, epoch: epoch}
			dst[org] = row{state: moves.ReadOnly, epoch: epoch, importing: true}
		}},
		{"finish_import", func() { dst[org] = row{state: moves.ReadOnly, epoch: epoch} }},
		{"switch", func() { dst[org] = row{state: moves.Active, epoch: epoch + 1} }},
		{"mark_moved", func() { src[org] = row{state: moves.Moved, epoch: epoch + 1} }},
	}
	switched := false
	for _, s := range steps {
		switch w.site("move " + s.name) {
		case kill:
			return errKilled
		case fail:
			if switched {
				return errors.New("the organization is active in the target; mark it moved in the source")
			}
			if !w.rollback(spec, epoch) {
				return errKilled
			}
			return fmt.Errorf("%s failed", s.name)
		}
		s.do()
		switched = switched || s.name == "switch"
		w.check("move " + s.name)
	}
	return nil
}

// rollback deletes the target's copy and makes the organization active in
// the source at epoch, and reports whether it finished; the world's mutex
// is held.
func (w *world) rollback(spec moves.Spec, epoch int64) bool {
	delete(w.cells[spec.Target.ID], spec.Organization)
	w.check("rollback delete")
	if w.site("rollback activate") != none {
		return false
	}
	w.cells[spec.Source.ID][spec.Organization] = row{state: moves.Active, epoch: epoch}
	w.check("rollback activate")
	return true
}

// Recover implements [moves.Mover] like `tanvo admin org move --recover`.
func (w *world) Recover(_ context.Context, spec moves.Spec) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.locked {
		return errInProgress
	}
	w.locked = true
	defer func() { w.locked = false }()
	switch w.site("recover") {
	case kill:
		return errKilled
	case fail:
		return errors.New("recover failed")
	}
	src, dst := w.cells[spec.Source.ID], w.cells[spec.Target.ID]
	org := spec.Organization
	s := src[org]
	d, held := dst[org]
	if held && d.state != moves.Moved && (d.epoch > s.epoch || s.state == moves.Moved && d.epoch == s.epoch) {
		if w.site("recover mark_moved") != none {
			return errKilled
		}
		src[org] = row{state: moves.Moved, epoch: d.epoch}
		w.check("recover mark_moved")
		return nil
	}
	if s.state == moves.Moved {
		return errors.New("moved out of the source, and the target does not hold it")
	}
	if w.site("recover rollback") != none || !w.rollback(spec, s.epoch) {
		return errKilled
	}
	return nil
}

// run calls f, and reports whether the orchestrator's process crashed.
func run(f func()) (crash bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(crashed); !ok {
				panic(r)
			}
			crash = true
		}
	}()
	f()
	return false
}

func testRegistry() *registry.Registry {
	return &registry.Registry{
		Regions: []registry.Region{{Code: "fra"}, {Code: "ams"}},
		Cells: []registry.Cell{
			{ID: "ams-1", Region: "ams", State: registry.CellOpen},
			{ID: "fra-1", Region: "fra", State: registry.CellOpen},
			{ID: "fra-2", Region: "fra", State: registry.CellOpen},
			{ID: "fra-3", Region: "fra", State: registry.CellDraining},
		},
	}
}

func newOrganization(t *testing.T, dir *directory.Store) string {
	t.Helper()
	e, _, err := dir.Begin(t.Context(), directory.NewOrganization{
		ID: uuid.NewString(), Name: "Acme " + uuid.NewString()[:8], Region: "fra", Cell: "fra-1", Creator: "u1", RequestID: uuid.NewString(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dir.Activate(t.Context(), e.ID); err != nil {
		t.Fatal(err)
	}
	return e.ID
}

// play moves an organization with a fault f1 at the first-th site and
// f2 at the second-th site of the first resume, resumes once more, and checks that the organization ends owned by exactly
// one cell, which the directory names at its epoch, and that no two
// cells billed it at any time. It returns the sites reached.
func play(t *testing.T, dir *directory.Store, first, second int, f1, f2 fault) (sites []string, resumeFrom int, completed bool) {
	t.Helper()
	ctx := t.Context()
	org := newOrganization(t, dir)
	w := newWorld(org)
	o := moves.New(moves.Config{Directory: dir, Registry: testRegistry(), Cells: w, Mover: w})

	w.at, w.fault = first, f1
	var moveErr error
	run(func() { _, moveErr = o.Move(ctx, org, "fra-2") })
	resumeFrom = len(w.sites)
	w.at, w.fault = resumeFrom+second, f2
	if second == 0 {
		w.at = 0
	}
	run(func() { _, _ = o.Resume(ctx) })
	w.at = 0
	if _, err := o.Resume(ctx); err != nil {
		t.Errorf("faults %d:%s %d:%s: last resume error = %v (move error %v); sites %v", first, f1, second, f2, err, moveErr, w.sites)
		return w.sites, resumeFrom, false
	}

	for _, v := range w.violations {
		t.Errorf("faults %d:%s %d:%s: %s; sites %v", first, f1, second, f2, v, w.sites)
	}
	running, err := dir.RunningMoves(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range running {
		if m.Organization == org {
			t.Errorf("faults %d:%s %d:%s: move still running: %+v", first, f1, second, f2, m)
		}
	}
	e, err := dir.Get(ctx, org)
	if err != nil {
		t.Fatal(err)
	}
	src, dst := w.cells["fra-1"][org], w.cells["fra-2"][org]
	_, held := w.cells["fra-2"][org]
	switch {
	case dst.state == moves.Active && !dst.importing && src.state == moves.Moved && src.epoch == 2 && dst.epoch == 2:
		completed = true
		if e.Cell != "fra-2" || e.Epoch != 2 || e.State != directory.StateActive {
			t.Errorf("faults %d:%s %d:%s: directory got = %s at %d, want = fra-2 at 2", first, f1, second, f2, e.Cell, e.Epoch)
		}
	case !held && src.state == moves.Active && src.epoch == 1:
		if e.Cell != "fra-1" || e.Epoch != 1 || e.State != directory.StateActive {
			t.Errorf("faults %d:%s %d:%s: directory got = %s at %d, want = fra-1 at 1", first, f1, second, f2, e.Cell, e.Epoch)
		}
	default:
		t.Errorf("faults %d:%s %d:%s: cells got = fra-1 %+v, fra-2 %+v (held %v), want = one owner", first, f1, second, f2, src, dst, held)
	}
	if w.locked {
		t.Errorf("faults %d:%s %d:%s: the move lock is still held", first, f1, second, f2)
	}
	return w.sites, resumeFrom, completed
}

// TestChaos moves an organization with a fault at every site the move
// reaches (the orchestrator crashing, the mover killed or failing, a cell
// not answering), then a second fault at every site the first resume
// reaches: a last resume always leaves the organization in exactly one
// cell, which the directory names, and no two cells bill it at any time.
func TestChaos(t *testing.T) {
	dir := directory.New(env.Pool(t), time.Now)
	sites, _, completed := play(t, dir, 0, 0, none, none)
	if !completed {
		t.Fatalf("a move without faults got = rolled back, want = completed; sites %v", sites)
	}
	runs, outcomes := 0, map[bool]int{}
	for i := range sites {
		for _, f1 := range []fault{crash, kill, fail} {
			after, from, done := play(t, dir, i+1, 0, f1, none)
			runs++
			outcomes[done]++
			for j := range len(after) - from {
				for _, f2 := range []fault{crash, kill, fail} {
					_, _, done := play(t, dir, i+1, j+1, f1, f2)
					runs++
					outcomes[done]++
				}
			}
		}
	}
	t.Logf("%d runs over %d sites: %d completed, %d rolled back", runs, len(sites), outcomes[true], outcomes[false])
	if outcomes[true] == 0 || outcomes[false] == 0 {
		t.Errorf("outcomes got = %v, want = both completed and rolled back moves", outcomes)
	}
}

func TestMoveRefusals(t *testing.T) {
	dir := directory.New(env.Pool(t), time.Now)
	ctx := t.Context()
	org := newOrganization(t, dir)
	w := newWorld(org)
	o := moves.New(moves.Config{Directory: dir, Registry: testRegistry(), Cells: w, Mover: w})
	for _, tt := range []struct {
		name, org, target string
		want              error
	}{
		{name: "unknown organization", org: uuid.NewString(), target: "fra-2", want: directory.ErrNotFound},
		{name: "unknown cell", org: org, target: "fra-9", want: moves.ErrInvalid},
		{name: "same cell", org: org, target: "fra-1", want: moves.ErrInvalid},
		{name: "other region", org: org, target: "ams-1", want: moves.ErrInvalid},
		{name: "draining cell", org: org, target: "fra-3", want: moves.ErrInvalid},
	} {
		if _, err := o.Move(ctx, tt.org, tt.target); !errors.Is(err, tt.want) {
			t.Errorf("%s: Move() error got = %v, want = %v", tt.name, err, tt.want)
		}
	}

	// A resume beside a live move leaves it running: the mover's lock
	// refuses the recovery.
	m, err := dir.StartMove(ctx, org, "fra-2")
	if err != nil {
		t.Fatal(err)
	}
	w.locked = true
	if _, err := o.Resume(ctx); !errors.Is(err, moves.ErrUnsettled) || !strings.Contains(err.Error(), errInProgress.Error()) {
		t.Errorf("Resume() beside a live move error got = %v, want = unsettled, in progress", err)
	}
	if got, err := dir.GetMove(ctx, m.ID); err != nil || got.State != directory.MoveRunning || got.Attempts != 1 {
		t.Errorf("move got = %+v (%v), want = running after 1 attempt", got, err)
	}
	w.locked = false
	if got, err := o.Resume(ctx); err != nil || len(got) != 1 || got[0].State != directory.MoveRolledBack {
		t.Errorf("Resume() got = %+v (%v), want = the move rolled back", got, err)
	}
}
