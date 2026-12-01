// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package controlplane

import (
	"context"
	"errors"
	"slices"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"github.com/tanvoxyz/tanvo/ee/cloud/billing"
	"github.com/tanvoxyz/tanvo/ee/cloud/directory"
	"github.com/tanvoxyz/tanvo/ee/cloud/placement"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
	cloudv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1/cloudv1connect"
)

// defaultChangesLimit is the changes ListChanges returns when the request
// sets no limit.
const defaultChangesLimit = 1000

var states = map[directory.State]cloudv1.LifecycleState{
	directory.StateActive:   cloudv1.LifecycleState_LIFECYCLE_STATE_ACTIVE,
	directory.StateReadOnly: cloudv1.LifecycleState_LIFECYCLE_STATE_READ_ONLY,
}

// entryProto returns e as the feed carries it, with its cell's internal
// URL.
func (s *Server) entryProto(e directory.Entry) *cloudv1.DirectoryEntry {
	cell, _ := s.cfg.Registry.Cell(e.Cell)
	return cloudv1.DirectoryEntry_builder{
		OrganizationId: new(e.ID), Region: new(e.Region), CellId: new(e.Cell), CellUrl: new(cell.API),
		State: new(states[e.State]), Epoch: new(e.Epoch), Version: new(e.Version),
		Limits: cloudv1.Limits_builder{
			RequestsPerSecond: new(e.Limits.RequestsPerSecond), Burst: new(e.Limits.Burst), MaxBodyBytes: new(e.Limits.MaxBodyBytes),
		}.Build(),
	}.Build()
}

func (s *Server) regionProto(code string) *cloudv1.Region {
	r, _ := s.cfg.Registry.Region(code)
	return cloudv1.Region_builder{Code: new(r.Code), City: new(r.City), Endpoint: new(r.Endpoint), Home: new(r.Home)}.Build()
}

// directoryService serves tanvo.cloud.v1.DirectoryService.
type directoryService struct {
	cloudv1connect.UnimplementedDirectoryServiceHandler
	s *Server
}

// ListRegions implements [cloudv1connect.DirectoryServiceHandler].
func (d *directoryService) ListRegions(context.Context, *cloudv1.ListRegionsRequest) (*cloudv1.ListRegionsResponse, error) {
	out := make([]*cloudv1.Region, 0, len(d.s.cfg.Registry.Regions))
	for _, r := range d.s.cfg.Registry.Regions {
		out = append(out, d.s.regionProto(r.Code))
	}
	return cloudv1.ListRegionsResponse_builder{Regions: out}.Build(), nil
}

func (d *directoryService) region(code string) error {
	if _, ok := d.s.cfg.Registry.Region(code); !ok {
		return withReason(connect.CodeNotFound, ReasonUnknownRegion, "no region "+code)
	}
	return nil
}

// GetSnapshot implements [cloudv1connect.DirectoryServiceHandler].
func (d *directoryService) GetSnapshot(ctx context.Context, req *cloudv1.GetSnapshotRequest) (*cloudv1.GetSnapshotResponse, error) {
	if err := d.region(req.GetRegion()); err != nil {
		return nil, err
	}
	entries, v, err := d.s.cfg.Store.Snapshot(ctx, req.GetRegion())
	if err != nil {
		return nil, d.s.internal(ctx, err)
	}
	out := make([]*cloudv1.DirectoryEntry, len(entries))
	for i, e := range entries {
		out[i] = d.s.entryProto(e)
	}
	return cloudv1.GetSnapshotResponse_builder{Entries: out, Version: new(v)}.Build(), nil
}

// ListChanges implements [cloudv1connect.DirectoryServiceHandler]: with
// wait, it looks again every poll interval until a change comes or the
// wait ends.
func (d *directoryService) ListChanges(ctx context.Context, req *cloudv1.ListChangesRequest) (*cloudv1.ListChangesResponse, error) {
	if err := d.region(req.GetRegion()); err != nil {
		return nil, err
	}
	limit := int(req.GetLimit())
	if limit == 0 {
		limit = defaultChangesLimit
	}
	deadline := time.Now().Add(req.GetWait().AsDuration())
	for {
		entries, v, err := d.s.cfg.Store.Changes(ctx, req.GetRegion(), req.GetAfterVersion(), limit)
		if err != nil {
			return nil, d.s.internal(ctx, err)
		}
		if len(entries) > 0 || !time.Now().Before(deadline) {
			out := make([]*cloudv1.DirectoryEntry, len(entries))
			for i, e := range entries {
				out[i] = d.s.entryProto(e)
			}
			return cloudv1.ListChangesResponse_builder{Changes: out, Version: new(v)}.Build(), nil
		}
		t := time.NewTimer(min(d.s.cfg.PollInterval, time.Until(deadline)))
		select {
		case <-ctx.Done():
			t.Stop()
			return nil, connect.NewError(connect.CodeCanceled, ctx.Err().Error())
		case <-t.C:
		}
	}
}

// LookupOrganization implements [cloudv1connect.DirectoryServiceHandler].
func (d *directoryService) LookupOrganization(ctx context.Context, req *cloudv1.LookupOrganizationRequest) (*cloudv1.LookupOrganizationResponse, error) {
	e, err := d.s.cfg.Store.Get(ctx, req.GetOrganizationId())
	if errors.Is(err, directory.ErrNotFound) || err == nil && e.State == directory.StateCreating {
		return nil, connect.NewError(connect.CodeNotFound, "no organization "+req.GetOrganizationId())
	}
	if err != nil {
		return nil, d.s.internal(ctx, err)
	}
	return cloudv1.LookupOrganizationResponse_builder{Entry: d.s.entryProto(e)}.Build(), nil
}

// claimsService serves tanvo.cloud.v1.ClaimsService.
type claimsService struct {
	cloudv1connect.UnimplementedClaimsServiceHandler
	s *Server
}

func claimsOf(in []*cloudv1.GlobalClaim) []directory.Claim {
	out := make([]directory.Claim, len(in))
	for i, c := range in {
		out[i] = directory.Claim{Kind: c.GetKind(), Key: c.GetKey(), Owner: c.GetOwner()}
	}
	return out
}

// Claim implements [cloudv1connect.ClaimsServiceHandler].
func (c *claimsService) Claim(ctx context.Context, req *cloudv1.ClaimRequest) (*cloudv1.ClaimResponse, error) {
	err := c.s.cfg.Store.Claim(ctx, claimsOf(req.GetClaims())...)
	if ce, ok := errors.AsType[*directory.ConflictError](err); ok {
		return nil, withReason(connect.CodeAlreadyExists, ReasonClaimConflict, "the key is held by another owner",
			"claim", ce.Claim.Kind+":"+ce.Claim.Key)
	}
	if err != nil {
		return nil, c.s.internal(ctx, err)
	}
	return &cloudv1.ClaimResponse{}, nil
}

// Release implements [cloudv1connect.ClaimsServiceHandler].
func (c *claimsService) Release(ctx context.Context, req *cloudv1.ReleaseRequest) (*cloudv1.ReleaseResponse, error) {
	if err := c.s.cfg.Store.Release(ctx, claimsOf(req.GetClaims())...); err != nil {
		return nil, c.s.internal(ctx, err)
	}
	return &cloudv1.ReleaseResponse{}, nil
}

// accountService serves tanvo.cloud.v1.AccountService.
type accountService struct {
	cloudv1connect.UnimplementedAccountServiceHandler
	s *Server
}

func (a *accountService) organizationProto(e directory.Entry) *cloudv1.AccountOrganization {
	return cloudv1.AccountOrganization_builder{
		Id: new(e.ID), Name: new(e.Name), Slug: new(e.Slug), Region: a.s.regionProto(e.Region), State: new(states[e.State]),
	}.Build()
}

// ListOrganizations implements [cloudv1connect.AccountServiceHandler].
func (a *accountService) ListOrganizations(ctx context.Context, _ *cloudv1.ListOrganizationsRequest) (*cloudv1.ListOrganizationsResponse, error) {
	entries, err := a.s.cfg.Store.MemberOrganizations(ctx, memberOf(ctx).UserID)
	if err != nil {
		return nil, a.s.internal(ctx, err)
	}
	out := make([]*cloudv1.AccountOrganization, len(entries))
	for i, e := range entries {
		out[i] = a.organizationProto(e)
	}
	return cloudv1.ListOrganizationsResponse_builder{Organizations: out}.Build(), nil
}

// CreateOrganization implements [cloudv1connect.AccountServiceHandler]: it
// records the organization in state creating with its slug claimed,
// creates it in its cell with the member as admin, then activates it. A
// retry with the same request_id resumes where the first attempt stopped.
func (a *accountService) CreateOrganization(ctx context.Context, req *cloudv1.CreateOrganizationRequest) (*cloudv1.CreateOrganizationResponse, error) {
	m := memberOf(ctx)
	if _, ok := a.s.cfg.Registry.Region(req.GetRegion()); !ok {
		return nil, withReason(connect.CodeInvalidArgument, ReasonUnknownRegion, "no region "+req.GetRegion())
	}
	e, err := a.s.cfg.Store.ByRequest(ctx, m.UserID, req.GetRequestId())
	if errors.Is(err, directory.ErrNotFound) {
		e, err = a.begin(ctx, m, req)
	}
	if err != nil {
		return nil, err
	}
	if e.State == directory.StateCreating {
		cell, ok := a.s.cfg.Registry.Cell(e.Cell)
		if !ok {
			return nil, a.s.internal(ctx, errors.New("controlplane: the cell of a creating organization left the registry: "+e.Cell))
		}
		owner, err := a.s.cfg.Profiles.Profile(ctx, m.token)
		if err != nil {
			return nil, connect.NewError(connect.CodeUnavailable, "identity is unreachable; retry with the same request_id")
		}
		owner.UserID = m.UserID
		if err := a.s.cfg.Cells.CreateOrganization(ctx, cell, e, owner); err != nil {
			a.s.cfg.Log.WarnContext(ctx, "controlplane: create organization in cell", "cell", cell.ID, "organization", e.ID, "error", err)
			return nil, connect.NewError(connect.CodeUnavailable, "the organization's cell is unreachable; retry with the same request_id")
		}
		if e, err = a.s.cfg.Store.Activate(ctx, e.ID); err != nil {
			return nil, a.s.internal(ctx, err)
		}
		a.s.cfg.Loads.Added(cell.ID)
	}
	return cloudv1.CreateOrganizationResponse_builder{Organization: a.organizationProto(e)}.Build(), nil
}

// begin places a new organization and records it.
func (a *accountService) begin(ctx context.Context, m member, req *cloudv1.CreateOrganizationRequest) (directory.Entry, error) {
	cell, err := placement.Choose(a.s.cfg.Registry, a.s.cfg.Loads.Snapshot(), placement.Request{Region: req.GetRegion()})
	if errors.Is(err, placement.ErrNoCapacity) {
		return directory.Entry{}, withReason(connect.CodeResourceExhausted, ReasonNoCapacity, "the region has no room for a new organization; try again later")
	}
	if err != nil {
		return directory.Entry{}, a.s.internal(ctx, err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return directory.Entry{}, a.s.internal(ctx, err)
	}
	e, _, err := a.s.cfg.Store.Begin(ctx, directory.NewOrganization{
		ID: id.String(), Name: req.GetName(), Region: req.GetRegion(), Cell: cell.ID, Creator: m.UserID, RequestID: req.GetRequestId(),
	})
	if directory.IsUniqueViolation(err) {
		// A concurrent request with the same request_id won.
		e, err = a.s.cfg.Store.ByRequest(ctx, m.UserID, req.GetRequestId())
	}
	if err != nil {
		return directory.Entry{}, a.s.internal(ctx, err)
	}
	return e, nil
}

// Billing is the billing organization, as the console's Plan and billing
// page reads it (cloud §11).
type Billing interface {
	// PlanOf returns the plan of org's subscription, or
	// [billing.ErrNoSubscription].
	PlanOf(ctx context.Context, org string) (billing.PlanInfo, error)
	// PortalURL returns a link to the customer portal of org's customer.
	PortalURL(ctx context.Context, org string) (string, error)
}

// GetCapabilities implements [cloudv1connect.AccountServiceHandler].
func (a *accountService) GetCapabilities(context.Context, *cloudv1.GetCapabilitiesRequest) (*cloudv1.GetCapabilitiesResponse, error) {
	regions := slices.Clone(a.s.cfg.Registry.Regions)
	slices.SortStableFunc(regions, func(x, y registry.Region) int {
		switch {
		case x.Home == y.Home:
			return 0
		case x.Home:
			return -1
		default:
			return 1
		}
	})
	out := make([]*cloudv1.Region, len(regions))
	for i, r := range regions {
		out[i] = a.s.regionProto(r.Code)
	}
	return cloudv1.GetCapabilitiesResponse_builder{Regions: out, Billing: new(a.s.cfg.Billing != nil)}.Build(), nil
}

// GetOrganizationBilling implements [cloudv1connect.AccountServiceHandler]:
// for a member of the organization, its plan and a link to its customer
// portal.
func (a *accountService) GetOrganizationBilling(ctx context.Context, req *cloudv1.GetOrganizationBillingRequest) (*cloudv1.GetOrganizationBillingResponse, error) {
	if a.s.cfg.Billing == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, "Tanvo Cloud bills no organization here")
	}
	entries, err := a.s.cfg.Store.MemberOrganizations(ctx, memberOf(ctx).UserID)
	if err != nil {
		return nil, a.s.internal(ctx, err)
	}
	org := req.GetOrganizationId()
	if !slices.ContainsFunc(entries, func(e directory.Entry) bool { return e.ID == org }) {
		return nil, connect.NewError(connect.CodePermissionDenied, "not a member of the organization")
	}
	plan, err := a.s.cfg.Billing.PlanOf(ctx, org)
	if errors.Is(err, billing.ErrNoSubscription) {
		return nil, connect.NewError(connect.CodeNotFound, "the organization has no subscription yet")
	}
	if err != nil {
		a.s.cfg.Log.WarnContext(ctx, "controlplane: billing plan", "organization", org, "error", err)
		return nil, connect.NewError(connect.CodeUnavailable, "billing is unavailable; retry later")
	}
	portal, err := a.s.cfg.Billing.PortalURL(ctx, org)
	if err != nil && !errors.Is(err, billing.ErrNoSubscription) {
		a.s.cfg.Log.WarnContext(ctx, "controlplane: billing portal", "organization", org, "error", err)
		return nil, connect.NewError(connect.CodeUnavailable, "billing is unavailable; retry later")
	}
	return cloudv1.GetOrganizationBillingResponse_builder{Plan: new(plan.Code), PlanName: new(plan.Name), PortalUrl: new(portal)}.Build(), nil
}
