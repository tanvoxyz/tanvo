package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tanvoxyz/tanvo/apps/server/internal/rpc"
	"github.com/tanvoxyz/tanvo/libs/auth"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/access"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/permission"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/eventstore"
	"github.com/tanvoxyz/tanvo/libs/store"
)

// CellMeter measures a cell's database (libs/store Store.CellLoad and
// Store.CellUsage).
type CellMeter interface {
	// CellLoad measures the database's load.
	CellLoad(ctx context.Context) (store.CellLoad, error)
	// CellUsage measures the organizations' usage over [from, to).
	CellUsage(ctx context.Context, from, to time.Time) ([]store.OrganizationUsage, error)
}

// cellOrganizations implements [rpc.CellOrganizations] over the store.
type cellOrganizations struct {
	tx     port.Transactor
	load   CellMeter
	events eventstore.IngestionCounter
	orgs   *organizationCreator
	ids    core.IDGenerator
	clock  core.Clock
}

var _ rpc.CellOrganizations = (*cellOrganizations)(nil)

// Create implements [rpc.CellOrganizations].
func (c *cellOrganizations) Create(ctx context.Context, id core.OrganizationID, name, slug string, epoch int64, owner *rpc.CellOwner) (*organization.Organization, error) {
	var out *organization.Organization
	err := c.tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		o, err := r.Organizations.Get(ctx, id)
		if err == nil {
			out = o
			return c.addOwner(ctx, r, o, owner)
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
		return c.addOwner(ctx, r, o, owner)
	})
	if err != nil {
		return nil, fmt.Errorf("create organization: %w", err)
	}
	return out, nil
}

// addOwner copies owner's profile into the cell, keyed by their identity
// user ID, and gives them an active admin membership of o unless they
// have one; a nil owner does nothing.
func (c *cellOrganizations) addOwner(ctx context.Context, r port.Repos, o *organization.Organization, owner *rpc.CellOwner) error {
	if owner == nil {
		return nil
	}
	now := c.clock.Now().UTC()
	email := access.NormalizeEmail(owner.Email)
	u, err := r.Users.Get(ctx, owner.UserID)
	switch {
	case errors.Is(err, core.ErrNotFound):
		u = access.NewUser(owner.UserID, email, nil, now)
		if owner.Name != "" {
			u.Name = &owner.Name
		}
		if err := u.Validate(); err != nil {
			return err
		}
		if err := auth.CreateUser(ctx, r, u); err != nil {
			return err
		}
	case err != nil:
		return fmt.Errorf("get owner: %w", err)
	case u.Email != email || (owner.Name != "" && (u.Name == nil || *u.Name != owner.Name)):
		u.Email = email
		if owner.Name != "" {
			u.Name = &owner.Name
		}
		if err := r.Users.Update(ctx, u); err != nil {
			return fmt.Errorf("update owner: %w", err)
		}
	}
	if _, err := r.Memberships.GetActiveByUser(ctx, o.ID, u.ID); err == nil {
		return nil
	} else if !errors.Is(err, core.ErrNotFound) {
		return fmt.Errorf("get owner membership: %w", err)
	}
	m := access.NewMembership(core.NewID[core.MembershipID](c.ids), o.ID, u.ID, []core.RoleID{access.BuiltInRoleID(permission.BuiltInRoleAdmin)}, now)
	if err := r.Memberships.Create(ctx, m); err != nil {
		return fmt.Errorf("create owner membership: %w", err)
	}
	return nil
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

// Usage implements [rpc.CellOrganizations]: the database's usage, with
// the events the event stores counted, when they count them.
func (c *cellOrganizations) Usage(ctx context.Context, from, to time.Time) ([]rpc.CellUsage, error) {
	us, err := c.load.CellUsage(ctx, from, to)
	if err != nil {
		return nil, err
	}
	var events map[string]int64
	if c.events != nil {
		if events, err = c.events.IngestedEvents(ctx, from, to); err != nil {
			return nil, err
		}
	}
	out := make([]rpc.CellUsage, len(us))
	for i, u := range us {
		out[i] = rpc.CellUsage{Organization: u.Organization, EventsIngested: events[u.Organization], InvoicesFinalized: u.InvoicesFinalized, Customers: u.Customers}
	}
	return out, nil
}
