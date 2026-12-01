package rpc_test

import (
	"context"
	"maps"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tanvoxyz/tanvo/apps/server/internal/app"
	"github.com/tanvoxyz/tanvo/apps/server/internal/rpc"
	"github.com/tanvoxyz/tanvo/apps/server/internal/rpctest"
	"github.com/tanvoxyz/tanvo/libs/core"
	accessv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1/accessv1connect"
	celladminv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/celladmin/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/celladmin/v1/celladminv1connect"
)

// TestCellAdminAuthentication checks that the cell admin service takes
// only cell admin tokens for its own cell, and is absent without keys.
func TestCellAdminAuthentication(t *testing.T) {
	t.Parallel()
	s := rpctest.New(t, rpctest.WithCellAdmin(t))
	for _, tt := range []struct {
		name string
		cred rpctest.Credential
		code connect.Code
	}{
		{"token for the cell", s.CellAdmin(t, rpctest.CellID), 0},
		{"token for any cell", s.CellAdmin(t, ""), 0},
		{"token for another cell", s.CellAdmin(t, "cell-other"), connect.CodeUnauthenticated},
		{"no token", rpctest.Anonymous, connect.CodeUnauthenticated},
		{"api key", s.APIKey, connect.CodeUnauthenticated},
		{"session", s.Session, connect.CodeUnauthenticated},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := celladminv1connect.NewCellAdminServiceClient(s.Connect(tt.cred))
			_, err := c.GetCell(t.Context(), &celladminv1.GetCellRequest{})
			if got := connect.CodeOf(err); err != nil && got != tt.code || err == nil && tt.code != 0 {
				t.Errorf("GetCell() got = %v, want = %v", err, tt.code)
			}
		})
	}

	plain := rpctest.New(t)
	c := celladminv1connect.NewCellAdminServiceClient(plain.Connect(s.CellAdmin(t, "")))
	_, err := c.GetCell(t.Context(), &celladminv1.GetCellRequest{})
	if got := connect.CodeOf(err); got != connect.CodeUnimplemented && got != connect.CodeNotFound {
		t.Errorf("GetCell() without keys got = %v, want = Unimplemented", err)
	}
}

// TestCellAdmin creates an organization as the control plane would,
// reads the cell's load and moves the organization's placement.
func TestCellAdmin(t *testing.T) {
	t.Parallel()
	s := rpctest.New(t, rpctest.WithCellAdmin(t))
	c := celladminv1connect.NewCellAdminServiceClient(s.Connect(s.CellAdmin(t, rpctest.CellID)))
	ctx := t.Context()

	cell, err := c.GetCell(ctx, &celladminv1.GetCellRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if cell.GetCellId() != rpctest.CellID || cell.GetRegion() != "fra" || cell.GetLoad().GetOrganizations() != 1 || cell.GetLoad().GetPostgresDataBytes() <= 0 {
		t.Errorf("GetCell() got = %v, want = cell %s in fra with 1 organization", cell, rpctest.CellID)
	}

	id := core.NewID[core.OrganizationID](core.UUIDv7Generator{}).String()
	create := celladminv1.CreateOrganizationRequest_builder{OrganizationId: &id, Name: new("Globex"), Slug: new("Globex"), Epoch: new(int64(3))}.Build()
	for range 2 {
		got, err := c.CreateOrganization(ctx, create)
		if err != nil {
			t.Fatal(err)
		}
		if got.GetOrganizationId() != id || got.GetSlug() != "globex" || got.GetPlacement().GetEpoch() != 3 ||
			got.GetPlacement().GetState() != celladminv1.LifecycleState_LIFECYCLE_STATE_ACTIVE {
			t.Errorf("CreateOrganization() got = %v, want = %s globex active at epoch 3", got, id)
		}
	}
	other := core.NewID[core.OrganizationID](core.UUIDv7Generator{}).String()
	_, err = c.CreateOrganization(ctx, celladminv1.CreateOrganizationRequest_builder{OrganizationId: &other, Name: new("Other"), Slug: new("globex")}.Build())
	if got := rpc.ErrorViolations(err); len(got) != 1 || got[0].Field != "slug" || got[0].Reason != core.CodeAlreadyExists {
		t.Errorf("CreateOrganization() with a held slug got = %v, want = slug already_exists", err)
	}
	// An owner from identity gets a profile copy and an admin membership,
	// once however often the creation is retried.
	owned := core.NewID[core.OrganizationID](core.UUIDv7Generator{}).String()
	ownerID := core.NewID[core.UserID](core.UUIDv7Generator{})
	owner := celladminv1.Owner_builder{UserId: new(ownerID.String()), Email: new("Owner@Example.com"), Name: new("Ada")}.Build()
	for range 2 {
		if _, err := c.CreateOrganization(ctx, celladminv1.CreateOrganizationRequest_builder{
			OrganizationId: &owned, Name: new("Owned"), Slug: new("owned"), Owner: owner,
		}.Build()); err != nil {
			t.Fatal(err)
		}
	}
	cred := s.SessionOf(t, ownerID)
	cred.Organization = owned
	ms, err := accessv1connect.NewMemberServiceClient(s.Connect(cred)).ListMemberships(ctx, &accessv1.ListMembershipsRequest{})
	if err != nil || len(ms.GetMemberships()) != 1 || ms.GetMemberships()[0].GetUser().GetEmail() != "owner@example.com" {
		t.Errorf("ListMemberships() as the owner got = %v (%v), want = one membership of owner@example.com", ms, err)
	}
	if cell, err = c.GetCell(ctx, &celladminv1.GetCellRequest{}); err != nil || cell.GetLoad().GetOrganizations() != 3 {
		t.Errorf("GetCell() organizations got = %d (%v), want = 3", cell.GetLoad().GetOrganizations(), err)
	}

	set := func(state celladminv1.LifecycleState, epoch int64) (*celladminv1.SetPlacementResponse, error) {
		return c.SetPlacement(ctx, celladminv1.SetPlacementRequest_builder{OrganizationId: &id, State: &state, Epoch: &epoch}.Build())
	}
	for _, tt := range []struct {
		name      string
		state     celladminv1.LifecycleState
		epoch     int64
		wantEpoch int64
		reason    string
	}{
		{"read-only keeps the epoch", celladminv1.LifecycleState_LIFECYCLE_STATE_READ_ONLY, 0, 3, ""},
		{"moved at the next epoch", celladminv1.LifecycleState_LIFECYCLE_STATE_MOVED, 4, 4, ""},
		{"a lower epoch is refused", celladminv1.LifecycleState_LIFECYCLE_STATE_ACTIVE, 2, 0, rpc.ReasonStaleEpoch},
	} {
		got, err := set(tt.state, tt.epoch)
		if tt.reason != "" {
			if connect.CodeOf(err) != connect.CodeFailedPrecondition || rpc.ErrorReason(err) != tt.reason {
				t.Errorf("%s: SetPlacement() got = %v, want = %s", tt.name, err, tt.reason)
			}
			continue
		}
		if err != nil || got.GetPlacement().GetState() != tt.state || got.GetPlacement().GetEpoch() != tt.wantEpoch {
			t.Errorf("%s: SetPlacement() got = %v (%v), want = %v at %d", tt.name, got, err, tt.state, tt.wantEpoch)
		}
	}
	p, err := c.GetPlacement(ctx, celladminv1.GetPlacementRequest_builder{OrganizationId: &id}.Build())
	if err != nil || p.GetPlacement().GetState() != celladminv1.LifecycleState_LIFECYCLE_STATE_MOVED || p.GetPlacement().GetEpoch() != 4 {
		t.Errorf("GetPlacement() got = %v (%v), want = moved at 4", p, err)
	}
	if cell, err = c.GetCell(ctx, &celladminv1.GetCellRequest{}); err != nil || cell.GetLoad().GetOrganizations() != 2 {
		t.Errorf("GetCell() organizations after the move got = %d (%v), want = 2", cell.GetLoad().GetOrganizations(), err)
	}
	missing := core.NewID[core.OrganizationID](core.UUIDv7Generator{}).String()
	if _, err := c.GetPlacement(ctx, celladminv1.GetPlacementRequest_builder{OrganizationId: &missing}.Build()); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("GetPlacement() of a missing organization got = %v, want = NotFound", err)
	}
}

// ingested is an event store's count of fixed events.
type ingested map[string]int64

func (i ingested) IngestedEvents(context.Context, time.Time, time.Time) (map[string]int64, error) {
	return maps.Clone(i), nil
}

// TestCellAdminListUsage lists the usage of the cell's organizations, with
// the events the event stores count, and refuses an empty window.
func TestCellAdminListUsage(t *testing.T) {
	t.Parallel()
	events := ingested{}
	s := rpctest.New(t, rpctest.WithCellAdmin(t), func(o *app.APIOptions) { o.CellEvents = events })
	org := s.Org.ID.String()
	events[org] = 42
	c := celladminv1connect.NewCellAdminServiceClient(s.Connect(s.CellAdmin(t, rpctest.CellID)))
	ctx := t.Context()
	now := time.Now()
	got, err := c.ListUsage(ctx, celladminv1.ListUsageRequest_builder{
		StartTime: timestamppb.New(now.Add(-time.Hour)), EndTime: timestamppb.New(now.Add(time.Hour)),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.GetUsage()) != 1 || got.GetUsage()[0].GetOrganizationId() != org || got.GetUsage()[0].GetEventsIngested() != 42 {
		t.Errorf("ListUsage() got = %v, want = %s with 42 events", got, org)
	}

	_, err = c.ListUsage(ctx, celladminv1.ListUsageRequest_builder{
		StartTime: timestamppb.New(now), EndTime: timestamppb.New(now),
	}.Build())
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("ListUsage() of an empty window got = %v, want = InvalidArgument", err)
	}
}
