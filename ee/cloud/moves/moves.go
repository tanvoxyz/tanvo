// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package moves orchestrates the moves of organizations between the cells
// of a region (cloud §7.4).
//
// A [Mover] carries out the data move, `tanvo admin org move` in
// production: it copies the organization, pauses its writes, and switches
// it to the target at the next epoch, marking it moved in the source; a
// failure before the switch rolls the copy back. The orchestrator records
// each move in the directory before it starts, and settles it from what
// the cells report through CellAdminService: when the target owns the
// organization and the source has handed it over, the directory places it
// in the target, in the transaction that marks the move completed;
// otherwise the mover's recovery completes or rolls back what a stopped
// move left, and the move is settled from the cells again. The directory
// changes only once the cells agree, so that a router never sends the
// organization to a cell that does not own it for longer than the
// settling takes, during which it asks clients to retry.
//
// A move whose orchestrator stopped stays running in the directory;
// [Orchestrator.Resume] settles it. The mover's lock, held by the move's
// process and released when it dies, keeps a recovery from running
// beside a live move.
package moves

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/tanvoxyz/tanvo/ee/cloud/directory"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
)

// Lifecycle is an organization's lifecycle state in a cell.
type Lifecycle string

// The states of [Lifecycle].
const (
	// Absent: the cell does not hold the organization.
	Absent Lifecycle = ""
	// Active serves everything.
	Active Lifecycle = "active"
	// ReadOnly serves reads.
	ReadOnly Lifecycle = "read_only"
	// Moved: the organization moved out of the cell.
	Moved Lifecycle = "moved"
)

// Placement is an organization's placement in a cell.
type Placement struct {
	// State is its lifecycle state.
	State Lifecycle
	// Epoch is its epoch; 0 when absent.
	Epoch int64
}

// Cells reads placements from the cells' CellAdminService.
type Cells interface {
	// Placement returns org's placement in cell, [Absent] when the cell
	// does not hold it.
	Placement(ctx context.Context, cell registry.Cell, org string) (Placement, error)
}

// Spec is a move's organization and cells.
type Spec struct {
	// Organization is the organization's ID.
	Organization string
	// Source and Target are the cells.
	Source, Target registry.Cell
}

// Mover carries out moves.
type Mover interface {
	// Move moves the organization of spec; a failure before the switch
	// rolls the copy back.
	Move(ctx context.Context, spec Spec) error
	// Recover finishes a move whose process stopped: it completes a move
	// the target took over, and rolls back any other. It is idempotent,
	// and fails while another process moves the organization.
	Recover(ctx context.Context, spec Spec) error
}

// Errors of the orchestrator.
var (
	// ErrInvalid reports a move the registry does not allow.
	ErrInvalid = errors.New("moves: invalid move")
	// ErrUnsettled reports a move the cells do not agree on yet; it stays
	// running, for [Orchestrator.Resume].
	ErrUnsettled = errors.New("moves: the move is not settled")
)

// Config configures an [Orchestrator].
type Config struct {
	// Directory records the moves and the placements.
	Directory *directory.Store
	// Registry holds the cells.
	Registry *registry.Registry
	// Cells reads the cells' placements.
	Cells Cells
	// Mover carries out the moves.
	Mover Mover
	// Log reports the moves; nil discards.
	Log *slog.Logger
}

// Orchestrator runs and settles moves.
type Orchestrator struct {
	cfg Config
}

// New returns the orchestrator of cfg.
func New(cfg Config) *Orchestrator {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	return &Orchestrator{cfg: cfg}
}

// Move moves the active organization org to the cell target, an open
// cell of its region, and returns the settled move. A move that cannot be
// settled stays running and fails with [ErrUnsettled].
func (o *Orchestrator) Move(ctx context.Context, org, target string) (directory.Move, error) {
	e, err := o.cfg.Directory.Get(ctx, org)
	if err != nil {
		return directory.Move{}, err
	}
	dst, ok := o.cfg.Registry.Cell(target)
	switch {
	case !ok:
		return directory.Move{}, fmt.Errorf("%w: no cell %q", ErrInvalid, target)
	case dst.ID == e.Cell:
		return directory.Move{}, fmt.Errorf("%w: organization %s is in cell %s already", ErrInvalid, org, target)
	case dst.Region != e.Region:
		return directory.Move{}, fmt.Errorf("%w: cell %s is in region %s, the organization in %s", ErrInvalid, target, dst.Region, e.Region)
	case dst.State != registry.CellOpen:
		return directory.Move{}, fmt.Errorf("%w: cell %s is %s, not open", ErrInvalid, target, dst.State)
	}
	m, err := o.cfg.Directory.StartMove(ctx, org, target)
	if err != nil {
		return directory.Move{}, err
	}
	spec, err := o.spec(m)
	if err != nil {
		return m, err
	}
	log := o.cfg.Log.With(slog.String("organization_id", org), slog.Int64("move", m.ID))
	log.InfoContext(ctx, "moves: moving", slog.String("from", m.Source), slog.String("to", m.Target), slog.Int64("epoch", m.SourceEpoch))
	merr := o.cfg.Mover.Move(ctx, spec)
	if merr != nil {
		log.WarnContext(ctx, "moves: the move failed", slog.Any("error", merr))
	}
	return o.settle(ctx, m, spec, merr)
}

// Resume settles the running moves, those of an orchestrator that
// stopped, and returns them; it goes through every move, and joins the
// errors of those it could not settle.
func (o *Orchestrator) Resume(ctx context.Context) ([]directory.Move, error) {
	running, err := o.cfg.Directory.RunningMoves(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]directory.Move, 0, len(running))
	var errs []error
	for _, m := range running {
		spec, err := o.spec(m)
		if err == nil {
			m, err = o.settle(ctx, m, spec, nil)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("move %d of %s: %w", m.ID, m.Organization, err))
		}
		out = append(out, m)
	}
	return out, errors.Join(errs...)
}

func (o *Orchestrator) spec(m directory.Move) (Spec, error) {
	src, ok := o.cfg.Registry.Cell(m.Source)
	if !ok {
		return Spec{}, fmt.Errorf("%w: no cell %q", ErrInvalid, m.Source)
	}
	dst, ok := o.cfg.Registry.Cell(m.Target)
	if !ok {
		return Spec{}, fmt.Errorf("%w: no cell %q", ErrInvalid, m.Target)
	}
	return Spec{Organization: m.Organization, Source: src, Target: dst}, nil
}

// settle settles m from the cells' placements, recovering it through the
// mover unless the target took the organization over cleanly; moved is
// the move's failure, if any.
func (o *Orchestrator) settle(ctx context.Context, m directory.Move, spec Spec, moved error) (directory.Move, error) {
	log := o.cfg.Log.With(slog.String("organization_id", m.Organization), slog.Int64("move", m.ID))
	fail := func(err error) (directory.Move, error) {
		log.WarnContext(ctx, "moves: not settled", slog.Any("error", err))
		if f, ferr := o.cfg.Directory.FailMove(context.WithoutCancel(ctx), m.ID, err); ferr == nil {
			m = f
		}
		return m, fmt.Errorf("%w: %w", ErrUnsettled, err)
	}
	src, dst, err := o.placements(ctx, spec)
	if err != nil {
		return fail(err)
	}
	if !completed(m, src, dst) {
		if err := o.cfg.Mover.Recover(ctx, spec); err != nil {
			return fail(errors.Join(moved, fmt.Errorf("recover: %w", err)))
		}
		if src, dst, err = o.placements(ctx, spec); err != nil {
			return fail(err)
		}
	}
	switch {
	case completed(m, src, dst):
		done, err := o.cfg.Directory.CompleteMove(ctx, m.ID, dst.Epoch)
		if err != nil {
			return fail(err)
		}
		log.InfoContext(ctx, "moves: completed", slog.String("cell", m.Target), slog.Int64("epoch", dst.Epoch))
		return done, nil
	case src.State == Active && src.Epoch == m.SourceEpoch && dst.State == Absent:
		cause := "the move stopped"
		if moved != nil {
			cause = moved.Error()
		}
		done, err := o.cfg.Directory.RollBackMove(ctx, m.ID, cause)
		if err != nil {
			return fail(err)
		}
		log.InfoContext(ctx, "moves: rolled back", slog.String("cell", m.Source), slog.Int64("epoch", src.Epoch))
		return done, nil
	default:
		return fail(fmt.Errorf("the cells disagree after the recovery: %s is %s at epoch %d, %s is %s at epoch %d",
			m.Source, stateName(src.State), src.Epoch, m.Target, stateName(dst.State), dst.Epoch))
	}
}

// completed reports whether the target owns m's organization at a later
// epoch and the source handed it over at that epoch.
func completed(m directory.Move, src, dst Placement) bool {
	return dst.State == Active && dst.Epoch > m.SourceEpoch && src.State == Moved && src.Epoch == dst.Epoch
}

func (o *Orchestrator) placements(ctx context.Context, spec Spec) (src, dst Placement, err error) {
	if src, err = o.cfg.Cells.Placement(ctx, spec.Source, spec.Organization); err != nil {
		return Placement{}, Placement{}, fmt.Errorf("cell %s: %w", spec.Source.ID, err)
	}
	if dst, err = o.cfg.Cells.Placement(ctx, spec.Target, spec.Organization); err != nil {
		return Placement{}, Placement{}, fmt.Errorf("cell %s: %w", spec.Target.ID, err)
	}
	return src, dst, nil
}

func stateName(s Lifecycle) string {
	if s == Absent {
		return "absent"
	}
	return string(s)
}
