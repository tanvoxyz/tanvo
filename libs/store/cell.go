package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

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

// OrganizationUsage is what an organization used of a cell in a window,
// the usage Tanvo Cloud bills (cloud §11), besides its events, which the
// event store counts.
type OrganizationUsage struct {
	// Organization is the organization's ID.
	Organization string
	// InvoicesFinalized counts the invoices finalized in the window.
	InvoicesFinalized int64
	// Customers counts the customers not deleted, when measured.
	Customers int64
}

// CellUsage measures the usage of the organizations not moved out over
// [from, to), in the order of their IDs.
func (s *Store) CellUsage(ctx context.Context, from, to time.Time) ([]OrganizationUsage, error) {
	var out []OrganizationUsage
	err := s.InTx(ctx, func(ctx context.Context, _ port.Repos) error {
		t := ctx.Value(txKey{}).(*txState)
		if err := t.setScope(ctx, scopeAll); err != nil {
			return err
		}
		rows, err := t.tx.Query(ctx, `SELECT o.id::text,
			(SELECT count(*) FROM invoices i WHERE i.organization_id = o.id AND i.finalized_at >= $1 AND i.finalized_at < $2),
			(SELECT count(*) FROM customers c WHERE c.organization_id = o.id AND c.deleted_at IS NULL)
			FROM organizations o WHERE o.lifecycle_state <> 'moved' ORDER BY o.id`, from.UTC(), to.UTC())
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (OrganizationUsage, error) {
			var u OrganizationUsage
			err := r.Scan(&u.Organization, &u.InvoicesFinalized, &u.Customers)
			return u, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("store: cell usage: %w", mapErr(err))
	}
	return out, nil
}
