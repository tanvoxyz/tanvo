package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/tanvoxyz/tanvo/apps/server/internal/rpc"
	"github.com/tanvoxyz/tanvo/libs/auth"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/store"
)

// CellLoader measures a cell's database (libs/store Store.CellLoad).
type CellLoader interface {
	// CellLoad measures the database's load.
	CellLoad(ctx context.Context) (store.CellLoad, error)
}

// cellOrganizations implements [rpc.CellOrganizations] over the store.
type cellOrganizations struct {
	tx    port.Transactor
	load  CellLoader
	orgs  *organizationCreator
	clock core.Clock
}

var _ rpc.CellOrganizations = (*cellOrganizations)(nil)

// Create implements [rpc.CellOrganizations].
func (c *cellOrganizations) Create(ctx context.Context, id core.OrganizationID, name, slug string, epoch int64) (*organization.Organization, error) {
	var out *organization.Organization
	err := c.tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		o, err := r.Organizations.Get(ctx, id)
		if err == nil {
			out = o
			return nil
		}
		if !errors.Is(err, core.ErrNotFound) {
			return err
		}
		o = organization.New(id, strings.TrimSpace(name), c.clock.Now().UTC())
		o.Slug = strings.ToLower(strings.TrimSpace(slug))
		if epoch > 0 {
			o.Placement.Epoch = epoch
		}
		if err := o.Validate(); err != nil {
			return err
		}
		if err := auth.CreateOrganization(ctx, r, o); err != nil {
			if errors.Is(err, core.ErrConflict) {
				var v core.Validator
				v.Add("slug", core.CodeAlreadyExists)
				return v.Err()
			}
			return err
		}
		if _, err := c.orgs.defaultEntity(ctx, r, o); err != nil {
			return err
		}
		out = o
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("create organization: %w", err)
	}
	return out, nil
}

// Placement implements [rpc.CellOrganizations].
func (c *cellOrganizations) Placement(ctx context.Context, id core.OrganizationID) (organization.Placement, error) {
	var p organization.Placement
	err := c.tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		o, err := r.Organizations.Get(ctx, id)
		if err != nil {
			return err
		}
		p = o.Placement.OrDefault()
		return nil
	})
	return p, err
}

// SetPlacement implements [rpc.CellOrganizations].
func (c *cellOrganizations) SetPlacement(ctx context.Context, id core.OrganizationID, state organization.Lifecycle, epoch int64) (organization.Placement, error) {
	return setOrganizationState(ctx, c.tx, id, state, epoch)
}

// Load implements [rpc.CellOrganizations].
func (c *cellOrganizations) Load(ctx context.Context) (rpc.CellLoad, error) {
	l, err := c.load.CellLoad(ctx)
	if err != nil {
		return rpc.CellLoad{}, err
	}
	return rpc.CellLoad{Organizations: l.Organizations, DataBytes: l.DataBytes, MeasuredAt: c.clock.Now().UTC()}, nil
}
