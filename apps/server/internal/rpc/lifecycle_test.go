package rpc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/tanvoxyz/tanvo/libs/auth"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
)

type placementMap map[core.OrganizationID]organization.Placement

func (m placementMap) Get(_ context.Context, org core.OrganizationID) (organization.Placement, error) {
	p, ok := m[org]
	if !ok {
		return organization.Placement{}, core.NotFound("organization")
	}
	return p, nil
}

// errorInfo returns the ErrorInfo detail of err.
func errorInfo(t *testing.T, err *connect.Error) *errdetails.ErrorInfo {
	t.Helper()
	for _, d := range err.Details() {
		v, derr := connectproto.UnmarshalErrorDetail(d)
		if info, ok := v.(*errdetails.ErrorInfo); derr == nil && ok {
			return info
		}
	}
	t.Fatalf("error %v got = no ErrorInfo, want = one", err)
	return nil
}

func TestCheckPlacement(t *testing.T) {
	active := organization.Placement{Lifecycle: organization.LifecycleActive, Epoch: 3}
	readOnly := organization.Placement{Lifecycle: organization.LifecycleReadOnly, Epoch: 3}
	moved := organization.Placement{Lifecycle: organization.LifecycleMoved, Epoch: 4}
	for _, tt := range []struct {
		name       string
		p          organization.Placement
		epoch      string
		read       bool
		wantCode   connect.Code
		wantReason string
	}{
		{"active write", active, "", false, 0, ""},
		{"active write at its epoch", active, "3", false, 0, ""},
		{"zero placement is active", organization.Placement{}, "1", false, 0, ""},
		{"stale epoch", active, "2", true, connect.CodeFailedPrecondition, ReasonStaleEpoch},
		{"malformed epoch", active, "x", true, connect.CodeFailedPrecondition, ReasonStaleEpoch},
		{"read-only read", readOnly, "", true, 0, ""},
		{"read-only write", readOnly, "3", false, connect.CodeUnavailable, ReasonOrganizationReadOnly},
		{"moved read", moved, "", true, connect.CodeFailedPrecondition, ReasonOrganizationMoved},
		{"moved at the router's epoch", moved, "4", false, connect.CodeFailedPrecondition, ReasonOrganizationMoved},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckPlacement(tt.p, tt.epoch, tt.read)
			if tt.wantReason == "" {
				if err != nil {
					t.Fatalf("CheckPlacement() got = %v, want = nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("CheckPlacement() got = nil, want = %s", tt.wantReason)
			}
			info := errorInfo(t, err)
			if err.Code() != tt.wantCode || info.GetReason() != tt.wantReason {
				t.Errorf("CheckPlacement() got = %v %s, want = %v %s", err.Code(), info.GetReason(), tt.wantCode, tt.wantReason)
			}
			if got, want := info.GetMetadata()["epoch"], "0"; got == "" || got == want {
				t.Errorf("CheckPlacement() epoch metadata got = %q, want = the organization's", got)
			}
		})
	}
}

func TestLifecycle(t *testing.T) {
	org := core.MustParseID[core.OrganizationID]("0192f5d8-8c4e-7a3b-9f1d-2c6b8e0a4d71")
	gone := core.MustParseID[core.OrganizationID]("0192f5d8-8c4e-7a3b-9f1d-2c6b8e0a4d72")
	for _, tt := range []struct {
		name      string
		p         placementMap
		principal *auth.Principal
		idem      connect.IdempotencyLevel
		wantCode  connect.Code
	}{
		{"no principal", placementMap{}, nil, connect.IdempotencyUnknown, 0},
		{"no organization", placementMap{}, &auth.Principal{Kind: auth.PrincipalUser}, connect.IdempotencyUnknown, 0},
		{"active", placementMap{org: organization.ActivePlacement()}, &auth.Principal{OrganizationID: org}, connect.IdempotencyUnknown, 0},
		{"read-only read", placementMap{org: {Lifecycle: organization.LifecycleReadOnly, Epoch: 1}}, &auth.Principal{OrganizationID: org}, connect.IdempotencyNoSideEffects, 0},
		{"read-only write", placementMap{org: {Lifecycle: organization.LifecycleReadOnly, Epoch: 1}}, &auth.Principal{OrganizationID: org}, connect.IdempotencyUnknown, connect.CodeUnavailable},
		{"moved", placementMap{org: {Lifecycle: organization.LifecycleMoved, Epoch: 2}}, &auth.Principal{OrganizationID: org}, connect.IdempotencyNoSideEffects, connect.CodeFailedPrecondition},
		{"not in this cell", placementMap{}, &auth.Principal{OrganizationID: gone}, connect.IdempotencyNoSideEffects, connect.CodeFailedPrecondition},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			if tt.principal != nil {
				ctx = WithPrincipal(ctx, *tt.principal)
			}
			ran := false
			next := func(context.Context, connect.Spec, connect.ServerStream) error { ran = true; return nil }
			err := Lifecycle(tt.p)(next)(ctx, connect.Spec{IdempotencyLevel: tt.idem}, nil)
			if got := connect.CodeOf(err); err != nil && got != tt.wantCode || err == nil && tt.wantCode != 0 {
				t.Fatalf("Lifecycle() got = %v, want = code %v", err, tt.wantCode)
			}
			if ran != (tt.wantCode == 0) {
				t.Errorf("Lifecycle() ran the RPC got = %v, want = %v", ran, tt.wantCode == 0)
			}
		})
	}
}

func TestRefusePlacement(t *testing.T) {
	org := core.MustParseID[core.OrganizationID]("0192f5d8-8c4e-7a3b-9f1d-2c6b8e0a4d71")
	for _, tt := range []struct {
		name  string
		p     PlacementReader
		write bool
		want  bool
	}{
		{"no reader", nil, true, false},
		{"unknown organization", placementMap{}, true, false},
		{"active", placementMap{org: organization.ActivePlacement()}, true, false},
		{"read-only read", placementMap{org: {Lifecycle: organization.LifecycleReadOnly, Epoch: 1}}, false, false},
		{"read-only write", placementMap{org: {Lifecycle: organization.LifecycleReadOnly, Epoch: 1}}, true, true},
		{"moved read", placementMap{org: {Lifecycle: organization.LifecycleMoved, Epoch: 2}}, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			got := refusePlacement(t.Context(), w, tt.p, org, tt.write)
			if got != tt.want {
				t.Fatalf("refusePlacement() got = %v, want = %v", got, tt.want)
			}
			if got && (w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" || w.Header().Get(CellEpochHeader) == "") {
				t.Errorf("refusePlacement() answer got = %d %v, want = 503 with Retry-After and the epoch", w.Code, w.Header())
			}
		})
	}
}
