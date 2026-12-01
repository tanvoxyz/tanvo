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

// MeteredUntil returns how far cell's usage is metered, false when it was
// never metered.
func (s *Store) MeteredUntil(ctx context.Context, cell string) (time.Time, bool, error) {
	var at time.Time
	err := s.pool.QueryRow(ctx, `SELECT metered_until FROM cloud.metering WHERE cell_id = $1`, cell).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("directory: metered until: %w", err)
	}
	return at.UTC(), true, nil
}

// SetMeteredUntil records that cell's usage is metered until at; it never
// moves backwards.
func (s *Store) SetMeteredUntil(ctx context.Context, cell string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO cloud.metering (cell_id, metered_until, updated_at) VALUES ($1, $2, $3)
		ON CONFLICT (cell_id) DO UPDATE SET metered_until = excluded.metered_until, updated_at = excluded.updated_at
		WHERE cloud.metering.metered_until < excluded.metered_until`, cell, at.UTC(), s.now().UTC())
	if err != nil {
		return fmt.Errorf("directory: set metered until: %w", err)
	}
	return nil
}
