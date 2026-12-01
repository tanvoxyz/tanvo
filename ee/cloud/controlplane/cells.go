// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package controlplane

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tanvoxyz/tanvo/ee/cloud/billing"
	"github.com/tanvoxyz/tanvo/ee/cloud/directory"
	"github.com/tanvoxyz/tanvo/ee/cloud/moves"
	"github.com/tanvoxyz/tanvo/ee/cloud/placement"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
	"github.com/tanvoxyz/tanvo/ee/cloud/tokens"
	accessv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1/accessv1connect"
	celladminv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/celladmin/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/celladmin/v1/celladminv1connect"
)

// Profile is a member's profile in identity.
type Profile struct {
	// UserID is their user ID.
	UserID string
	// Email is their email.
	Email string
	// Name is their name, if any.
	Name string
}

// Profiles reads members' profiles from identity.
type Profiles interface {
	// Profile returns the profile of the member of accessToken.
	Profile(ctx context.Context, accessToken string) (Profile, error)
}

// Cells reaches the cells' CellAdminService.
type Cells interface {
	// CreateOrganization creates e in cell, with owner as its admin;
	// creating it again changes nothing.
	CreateOrganization(ctx context.Context, cell registry.Cell, e directory.Entry, owner Profile) error
	// Load measures cell's load.
	Load(ctx context.Context, cell registry.Cell) (placement.Load, error)
}

// CellClients reaches the cells over HTTP with a cell admin token signed
// for each cell.
type CellClients struct {
	signer *tokens.Signer
	http   *http.Client
}

var (
	_ Cells         = (*CellClients)(nil)
	_ moves.Cells   = (*CellClients)(nil)
	_ billing.Cells = (*CellClients)(nil)
)

// NewCellClients returns the clients signing with signer and sending
// with hc.
func NewCellClients(signer *tokens.Signer, hc *http.Client) *CellClients {
	return &CellClients{signer: signer, http: hc}
}

func (c *CellClients) client(cell registry.Cell) (celladminv1connect.CellAdminServiceClient, error) {
	token, err := c.signer.CellAdmin(cell.ID)
	if err != nil {
		return nil, err
	}
	hc := &http.Client{Timeout: c.http.Timeout, Transport: bearerTransport{token: token, next: transport(c.http)}}
	return celladminv1connect.NewCellAdminServiceClient(connect.NewClient(connecthttp.NewTransport(hc, cell.AdminURL()))), nil
}

// CreateOrganization implements [Cells].
func (c *CellClients) CreateOrganization(ctx context.Context, cell registry.Cell, e directory.Entry, owner Profile) error {
	cl, err := c.client(cell)
	if err != nil {
		return err
	}
	_, err = cl.CreateOrganization(ctx, celladminv1.CreateOrganizationRequest_builder{
		OrganizationId: new(e.ID), Name: new(e.Name), Slug: new(e.Slug), Epoch: new(e.Epoch),
		Owner: celladminv1.Owner_builder{UserId: new(owner.UserID), Email: new(owner.Email), Name: new(owner.Name)}.Build(),
	}.Build())
	if err != nil {
		return fmt.Errorf("controlplane: cell %s: create organization: %w", cell.ID, err)
	}
	return nil
}

// Load implements [Cells].
func (c *CellClients) Load(ctx context.Context, cell registry.Cell) (placement.Load, error) {
	cl, err := c.client(cell)
	if err != nil {
		return placement.Load{}, err
	}
	res, err := cl.GetCell(ctx, &celladminv1.GetCellRequest{})
	if err != nil {
		return placement.Load{}, fmt.Errorf("controlplane: cell %s: get cell: %w", cell.ID, err)
	}
	if res.GetCellId() != cell.ID {
		return placement.Load{}, fmt.Errorf("controlplane: cell %s answers as cell %q", cell.ID, res.GetCellId())
	}
	l := res.GetLoad()
	return placement.Load{
		PostgresDataBytes: l.GetPostgresDataBytes(), Organizations: l.GetOrganizations(), EventsPerDay: float64(l.GetEventsLastDay()),
	}, nil
}

// Placement returns org's placement in cell, [moves.Absent] when the cell
// does not hold it; it implements [moves.Cells].
func (c *CellClients) Placement(ctx context.Context, cell registry.Cell, org string) (moves.Placement, error) {
	cl, err := c.client(cell)
	if err != nil {
		return moves.Placement{}, err
	}
	res, err := cl.GetPlacement(ctx, celladminv1.GetPlacementRequest_builder{OrganizationId: new(org)}.Build())
	if connect.CodeOf(err) == connect.CodeNotFound {
		return moves.Placement{}, nil
	}
	if err != nil {
		return moves.Placement{}, fmt.Errorf("controlplane: cell %s: get placement: %w", cell.ID, err)
	}
	p := res.GetPlacement()
	var state moves.Lifecycle
	switch p.GetState() {
	case celladminv1.LifecycleState_LIFECYCLE_STATE_ACTIVE:
		state = moves.Active
	case celladminv1.LifecycleState_LIFECYCLE_STATE_READ_ONLY:
		state = moves.ReadOnly
	case celladminv1.LifecycleState_LIFECYCLE_STATE_MOVED:
		state = moves.Moved
	default:
		return moves.Placement{}, fmt.Errorf("controlplane: cell %s: placement of %s: unknown state %v", cell.ID, org, p.GetState())
	}
	return moves.Placement{State: state, Epoch: p.GetEpoch()}, nil
}

// Usage returns the usage of cell's organizations over [from, to); it
// implements [billing.Cells].
func (c *CellClients) Usage(ctx context.Context, cell registry.Cell, from, to time.Time) ([]billing.Usage, error) {
	cl, err := c.client(cell)
	if err != nil {
		return nil, err
	}
	res, err := cl.ListUsage(ctx, celladminv1.ListUsageRequest_builder{StartTime: timestamppb.New(from), EndTime: timestamppb.New(to)}.Build())
	if err != nil {
		return nil, fmt.Errorf("controlplane: cell %s: list usage: %w", cell.ID, err)
	}
	out := make([]billing.Usage, len(res.GetUsage()))
	for i, u := range res.GetUsage() {
		out[i] = billing.Usage{
			Organization: u.GetOrganizationId(), EventsIngested: u.GetEventsIngested(),
			InvoicesFinalized: u.GetInvoicesFinalized(), Customers: u.GetCustomers(),
		}
	}
	return out, nil
}

// IdentityProfiles reads profiles from identity's AuthService.
type IdentityProfiles struct {
	url  string
	http *http.Client
}

var _ Profiles = (*IdentityProfiles)(nil)

// NewIdentityProfiles returns the reader of the identity at url.
func NewIdentityProfiles(url string, hc *http.Client) *IdentityProfiles {
	return &IdentityProfiles{url: url, http: hc}
}

// Profile implements [Profiles].
func (p *IdentityProfiles) Profile(ctx context.Context, accessToken string) (Profile, error) {
	hc := &http.Client{Timeout: p.http.Timeout, Transport: bearerTransport{token: accessToken, next: transport(p.http)}}
	cl := accessv1connect.NewAuthServiceClient(connect.NewClient(connecthttp.NewTransport(hc, p.url)))
	res, err := cl.GetCurrentUser(ctx, &accessv1.GetCurrentUserRequest{})
	if err != nil {
		return Profile{}, fmt.Errorf("controlplane: identity: current user: %w", err)
	}
	u := res.GetUser()
	return Profile{UserID: u.GetId(), Email: u.GetEmail(), Name: u.GetName()}, nil
}

func transport(hc *http.Client) http.RoundTripper {
	if hc.Transport != nil {
		return hc.Transport
	}
	return http.DefaultTransport
}

// bearerTransport sends a bearer token with every request.
type bearerTransport struct {
	token string
	next  http.RoundTripper
}

// RoundTrip implements [http.RoundTripper].
func (t bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	return t.next.RoundTrip(r)
}

// Loads holds the measured loads of the serving cells, which [Loads.Run]
// refreshes. Between two measures, each organization created in a cell
// counts at once, so that a burst of creations spreads over the cells.
type Loads struct {
	reg   *registry.Registry
	cells Cells
	log   *slog.Logger

	mu    sync.Mutex
	loads map[string]placement.Load
}

// NewLoads returns the loads of reg's cells, measured through cells.
func NewLoads(reg *registry.Registry, cells Cells, log *slog.Logger) *Loads {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Loads{reg: reg, cells: cells, log: log, loads: map[string]placement.Load{}}
}

// Snapshot returns a copy of the loads.
func (l *Loads) Snapshot() map[string]placement.Load {
	l.mu.Lock()
	defer l.mu.Unlock()
	return maps.Clone(l.loads)
}

// Added counts an organization created in cell.
func (l *Loads) Added(cell string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ld := l.loads[cell]
	ld.Organizations++
	l.loads[cell] = ld
}

// Refresh measures every serving cell; a cell that does not answer keeps
// its last load, and is logged.
func (l *Loads) Refresh(ctx context.Context) {
	for _, c := range l.reg.Cells {
		if !c.State.Serves() {
			continue
		}
		ld, err := l.cells.Load(ctx, c)
		if err != nil {
			l.log.WarnContext(ctx, "controlplane: measure cell", "cell", c.ID, "error", err)
			continue
		}
		l.mu.Lock()
		l.loads[c.ID] = ld
		l.mu.Unlock()
	}
}

// Run refreshes the loads every interval until ctx ends.
func (l *Loads) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		l.Refresh(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
