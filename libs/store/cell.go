package store

import (
	"context"
	"fmt"

	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// CellLoad is the measured load of the database (cloud §2.3, §6).
type CellLoad struct {
	// Organizations counts the organizations not moved out.
	Organizations int64
	// DataBytes is the size of the database.
	DataBytes int64
}

// CellLoad measures the database's load.
func (s *Store) CellLoad(ctx context.Context) (CellLoad, error) {
	var l CellLoad
	err := s.InTx(ctx, func(ctx context.Context, _ port.Repos) error {
		t := ctx.Value(txKey{}).(*txState)
		if err := t.setScope(ctx, scopeAll); err != nil {
			return err
		}
		return t.tx.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM organizations WHERE lifecycle_state <> 'moved'),
			pg_database_size(current_database())`).Scan(&l.Organizations, &l.DataBytes)
	})
	if err != nil {
		return CellLoad{}, fmt.Errorf("store: cell load: %w", mapErr(err))
	}
	return l, nil
}
