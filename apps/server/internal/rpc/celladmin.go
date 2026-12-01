package rpc

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	celladminv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/celladmin/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/celladmin/v1/celladminv1connect"
)

// CellLoad is a cell's measured load.
type CellLoad struct {
	// Organizations counts the organizations not moved out.
	Organizations int64
	// DataBytes is the size of the PostgreSQL database.
	DataBytes int64
	// EventsLastDay counts the events stored over the last 24 hours; 0
	// when the event store does not count them.
	EventsLastDay int64
	// MeasuredAt is when the load was measured.
	MeasuredAt time.Time
}

// CellUsage is what an organization used of a cell over a window.
type CellUsage struct {
	// Organization is the organization's ID.
	Organization string
	// EventsIngested counts the events ingested in the window.
	EventsIngested int64
	// InvoicesFinalized counts the invoices finalized in the window.
	InvoicesFinalized int64
	// Customers counts the customers not deleted.
	Customers int64
}

// CellOwner is the member of Tanvo Cloud's identity who becomes a new
// organization's admin (cloud §4.2).
type CellOwner struct {
	// UserID is the user's ID in identity.
	UserID core.UserID
	// Email is their email.
	Email string
	// Name is their name, if any.
	Name string
}

// CellOrganizations creates the organizations of a cell and sets their
// placement (apps/server app).
type CellOrganizations interface {
	// Create creates the organization id named name with slug at epoch
	// (0 is the first epoch) and its default billing entity; an existing
	// organization id is returned as it is. A non-nil owner gets a copy
	// of their profile and an active admin membership, if they lack one.
	Create(ctx context.Context, id core.OrganizationID, name, slug string, epoch int64, owner *CellOwner) (*organization.Organization, error)
	// Placement returns the placement of the organization id.
	Placement(ctx context.Context, id core.OrganizationID) (organization.Placement, error)
	// SetPlacement sets the lifecycle of the organization id and, unless
	// epoch is 0, its epoch, and returns the stored placement.
	SetPlacement(ctx context.Context, id core.OrganizationID, state organization.Lifecycle, epoch int64) (organization.Placement, error)
	// Load measures the cell's load.
	Load(ctx context.Context) (CellLoad, error)
	// Usage measures the usage of the organizations not moved out over
	// [from, to), in the order of their IDs.
	Usage(ctx context.Context, from, to time.Time) ([]CellUsage, error)
}

// CellInfo identifies a cell.
type CellInfo struct {
	// ID is TANVO_CELL_ID.
	ID string
	// Region is TANVO_REGION.
	Region string
	// Version is the server's version.
	Version string
}

// CellAdmin serves tanvo.celladmin.v1.CellAdminService (cloud §7.4) to the
// holders of a cell admin token.
type CellAdmin struct {
	celladminv1connect.UnimplementedCellAdminServiceHandler

	info CellInfo
	orgs CellOrganizations
}

var _ celladminv1connect.CellAdminServiceHandler = (*CellAdmin)(nil)

// NewCellAdmin returns the service of the cell info over orgs.
func NewCellAdmin(info CellInfo, orgs CellOrganizations) *CellAdmin {
	return &CellAdmin{info: info, orgs: orgs}
}

var lifecycleStates = NewEnum(map[organization.Lifecycle]celladminv1.LifecycleState{
	organization.LifecycleActive:   celladminv1.LifecycleState_LIFECYCLE_STATE_ACTIVE,
	organization.LifecycleReadOnly: celladminv1.LifecycleState_LIFECYCLE_STATE_READ_ONLY,
	organization.LifecycleMoved:    celladminv1.LifecycleState_LIFECYCLE_STATE_MOVED,
})

func placementProto(p organization.Placement) *celladminv1.Placement {
	p = p.OrDefault()
	return celladminv1.Placement_builder{State: new(lifecycleStates.Proto(p.Lifecycle)), Epoch: new(p.Epoch)}.Build()
}

// GetCell implements [celladminv1connect.CellAdminServiceHandler].
func (s *CellAdmin) GetCell(ctx context.Context, _ *celladminv1.GetCellRequest) (*celladminv1.GetCellResponse, error) {
	l, err := s.orgs.Load(ctx)
	if err != nil {
		return nil, Error(ctx, err)
	}
	return celladminv1.GetCellResponse_builder{
		CellId: new(s.info.ID), Region: new(s.info.Region), Version: new(s.info.Version),
		Load: celladminv1.CellLoad_builder{
			Organizations: new(l.Organizations), PostgresDataBytes: new(l.DataBytes), EventsLastDay: new(l.EventsLastDay),
			MeasuredAt: timestamppb.New(l.MeasuredAt),
		}.Build(),
	}.Build(), nil
}

// CreateOrganization implements [celladminv1connect.CellAdminServiceHandler].
func (s *CellAdmin) CreateOrganization(ctx context.Context, req *celladminv1.CreateOrganizationRequest) (*celladminv1.CreateOrganizationResponse, error) {
	id, err := ParseID[core.OrganizationID]("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, Error(ctx, err)
	}
	var owner *CellOwner
	if req.HasOwner() {
		uid, err := ParseID[core.UserID]("owner.user_id", req.GetOwner().GetUserId())
		if err != nil {
			return nil, Error(ctx, err)
		}
		owner = &CellOwner{UserID: uid, Email: req.GetOwner().GetEmail(), Name: req.GetOwner().GetName()}
	}
	o, err := s.orgs.Create(ctx, id, req.GetName(), req.GetSlug(), req.GetEpoch(), owner)
	if err != nil {
		return nil, Error(ctx, err)
	}
	return celladminv1.CreateOrganizationResponse_builder{
		OrganizationId: new(o.ID.String()), Slug: new(o.Slug), Placement: placementProto(o.Placement),
	}.Build(), nil
}

// GetPlacement implements [celladminv1connect.CellAdminServiceHandler].
func (s *CellAdmin) GetPlacement(ctx context.Context, req *celladminv1.GetPlacementRequest) (*celladminv1.GetPlacementResponse, error) {
	id, err := ParseID[core.OrganizationID]("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, Error(ctx, err)
	}
	p, err := s.orgs.Placement(ctx, id)
	if err != nil {
		return nil, Error(ctx, err)
	}
	return celladminv1.GetPlacementResponse_builder{Placement: placementProto(p)}.Build(), nil
}

// SetPlacement implements [celladminv1connect.CellAdminServiceHandler]; an
// epoch below the stored one is refused with stale_epoch.
func (s *CellAdmin) SetPlacement(ctx context.Context, req *celladminv1.SetPlacementRequest) (*celladminv1.SetPlacementResponse, error) {
	id, err := ParseID[core.OrganizationID]("organization_id", req.GetOrganizationId())
	if err != nil {
		return nil, Error(ctx, err)
	}
	p, err := s.orgs.SetPlacement(ctx, id, lifecycleStates.Core(req.GetState()), req.GetEpoch())
	if errors.Is(err, core.ErrConflict) {
		return nil, newError(connect.CodeFailedPrecondition, ReasonStaleEpoch, "the epoch is below the stored one")
	}
	if err != nil {
		return nil, Error(ctx, err)
	}
	return celladminv1.SetPlacementResponse_builder{Placement: placementProto(p)}.Build(), nil
}

// ListUsage implements [celladminv1connect.CellAdminServiceHandler].
func (s *CellAdmin) ListUsage(ctx context.Context, req *celladminv1.ListUsageRequest) (*celladminv1.ListUsageResponse, error) {
	from, to := req.GetStartTime().AsTime(), req.GetEndTime().AsTime()
	if !to.After(from) {
		var v core.Validator
		v.Add("end_time", core.CodeInvalid)
		return nil, Error(ctx, v.Err())
	}
	us, err := s.orgs.Usage(ctx, from, to)
	if err != nil {
		return nil, Error(ctx, err)
	}
	out := make([]*celladminv1.OrganizationUsage, len(us))
	for i, u := range us {
		out[i] = celladminv1.OrganizationUsage_builder{
			OrganizationId: new(u.Organization), EventsIngested: new(u.EventsIngested),
			InvoicesFinalized: new(u.InvoicesFinalized), Customers: new(u.Customers),
		}.Build()
	}
	return celladminv1.ListUsageResponse_builder{Usage: out}.Build(), nil
}
