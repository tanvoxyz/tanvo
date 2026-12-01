// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package directory

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// MoveState is the state of a [Move].
type MoveState string

// The states of [MoveState].
const (
	// MoveRunning is a move not settled yet.
	MoveRunning MoveState = "running"
	// MoveCompleted is a move whose target owns the organization, which
	// the directory places there.
	MoveCompleted MoveState = "completed"
	// MoveRolledBack is a move undone: the source owns the organization
	// at its epoch.
	MoveRolledBack MoveState = "rolled_back"
)

// Errors of the moves.
var (
	// ErrMoveRunning reports an organization with a running move.
	ErrMoveRunning = errors.New("directory: the organization has a running move")
	// ErrNotActive reports an organization that is not active.
	ErrNotActive = errors.New("directory: the organization is not active")
)

// Move is an organization's move between two cells (cloud §7.4).
type Move struct {
	// ID identifies it.
	ID int64
	// Organization is the ID of the organization moved.
	Organization string
	// Source and Target are the IDs of the cells.
	Source, Target string
	// SourceEpoch is the organization's epoch when the move started.
	SourceEpoch int64
	// State is its state.
	State MoveState
	// Epoch is the organization's epoch once settled.
	Epoch int64
	// Error is the last failure.
	Error string
	// Attempts counts the attempts to settle it.
	Attempts int
	// CreatedAt and UpdatedAt are when it started and last changed.
	CreatedAt, UpdatedAt time.Time
}

const moveColumns = `id, organization_id::text, source_cell_id, target_cell_id, source_epoch, state, epoch, error, attempts, created_at, updated_at`

func scanMove(row pgx.Row) (Move, error) {
	var m Move
	err := row.Scan(&m.ID, &m.Organization, &m.Source, &m.Target, &m.SourceEpoch, &m.State, &m.Epoch, &m.Error, &m.Attempts, &m.CreatedAt, &m.UpdatedAt)
	return m, err
}

// StartMove records the move of the active organization id from its cell
// to target, at its current epoch. It fails with [ErrNotFound],
// [ErrNotActive], or [ErrMoveRunning] while another move of it runs.
func (s *Store) StartMove(ctx context.Context, id, target string) (Move, error) {
	var m Move
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		e, err := scanEntry(tx.QueryRow(ctx, `SELECT `+entryColumns+` FROM cloud.organizations WHERE id::text = $1 FOR UPDATE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("directory: start move: %w", err)
		}
		if e.State != StateActive {
			return fmt.Errorf("%w: %s is %s", ErrNotActive, id, e.State)
		}
		now := s.now().UTC()
		m, err = scanMove(tx.QueryRow(ctx, `INSERT INTO cloud.moves
			(organization_id, source_cell_id, target_cell_id, source_epoch, state, created_at, updated_at)
			VALUES ($1, $2, $3, $4, 'running', $5, $5) RETURNING `+moveColumns, e.ID, e.Cell, target, e.Epoch, now))
		if IsUniqueViolation(err) {
			return ErrMoveRunning
		}
		return err
	})
	return m, err
}

// RunningMoves returns the moves not settled, oldest first.
func (s *Store) RunningMoves(ctx context.Context) ([]Move, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+moveColumns+` FROM cloud.moves WHERE state = 'running' ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("directory: running moves: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Move, error) { return scanMove(r) })
	if err != nil {
		return nil, fmt.Errorf("directory: running moves: %w", err)
	}
	return out, nil
}

// GetMove returns the move id, or [ErrNotFound].
func (s *Store) GetMove(ctx context.Context, id int64) (Move, error) {
	m, err := scanMove(s.pool.QueryRow(ctx, `SELECT `+moveColumns+` FROM cloud.moves WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Move{}, ErrNotFound
	}
	if err != nil {
		return Move{}, fmt.Errorf("directory: get move: %w", err)
	}
	return m, nil
}

// FailMove records a failed attempt to settle the running move id.
func (s *Store) FailMove(ctx context.Context, id int64, cause error) (Move, error) {
	m, err := scanMove(s.pool.QueryRow(ctx, `UPDATE cloud.moves SET error = $2, attempts = attempts + 1, updated_at = $3
		WHERE id = $1 RETURNING `+moveColumns, id, cause.Error(), s.now().UTC()))
	if errors.Is(err, pgx.ErrNoRows) {
		return Move{}, ErrNotFound
	}
	return m, err
}

// CompleteMove settles the running move id as completed: the directory
// places its organization active in the target at epoch, in the same
// transaction. Completing a completed move at the same epoch changes
// nothing.
func (s *Store) CompleteMove(ctx context.Context, id, epoch int64) (Move, error) {
	return s.settle(ctx, id, MoveCompleted, epoch, "")
}

// RollBackMove settles the running move id as rolled back, for cause;
// the directory's entry, which a move changes only when it completes,
// stays.
func (s *Store) RollBackMove(ctx context.Context, id int64, cause string) (Move, error) {
	return s.settle(ctx, id, MoveRolledBack, 0, cause)
}

func (s *Store) settle(ctx context.Context, id int64, state MoveState, epoch int64, cause string) (Move, error) {
	var m Move
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		m, err = scanMove(tx.QueryRow(ctx, `SELECT `+moveColumns+` FROM cloud.moves WHERE id = $1 FOR UPDATE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("directory: settle move: %w", err)
		}
		if m.State != MoveRunning {
			if m.State == state && (state != MoveCompleted || m.Epoch == epoch) {
				return nil
			}
			return fmt.Errorf("directory: move %d is %s already", id, m.State)
		}
		now := s.now().UTC()
		if state == MoveCompleted {
			if epoch <= m.SourceEpoch {
				return fmt.Errorf("directory: complete move %d at epoch %d: want above %d: %w", id, epoch, m.SourceEpoch, ErrStaleEpoch)
			}
			v, err := nextVersion(ctx, tx)
			if err != nil {
				return err
			}
			tag, err := tx.Exec(ctx, `UPDATE cloud.organizations SET cell_id = $2, state = 'active', epoch = $3, version = $4, updated_at = $5
				WHERE id::text = $1 AND epoch < $3`, m.Organization, m.Target, epoch, v, now)
			if err != nil {
				return fmt.Errorf("directory: complete move: %w", err)
			}
			if tag.RowsAffected() != 1 {
				return fmt.Errorf("directory: complete move %d: %w", id, ErrStaleEpoch)
			}
		} else {
			epoch = m.SourceEpoch
		}
		m, err = scanMove(tx.QueryRow(ctx, `UPDATE cloud.moves SET state = $2, epoch = $3, error = CASE WHEN $4 = '' THEN error ELSE $4 END, updated_at = $5
			WHERE id = $1 RETURNING `+moveColumns, id, state, epoch, cause, now))
		return err
	})
	return m, err
}
