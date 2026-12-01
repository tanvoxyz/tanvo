package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	cloudv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1/cloudv1connect"
)

// fakeClaims is a control plane's ClaimsService over a map.
type fakeClaims struct {
	cloudv1connect.UnimplementedClaimsServiceHandler
	held  map[string]string
	token string
	calls int
}

func (f *fakeClaims) Claim(ctx context.Context, req *cloudv1.ClaimRequest) (*cloudv1.ClaimResponse, error) {
	if err := f.auth(ctx); err != nil {
		return nil, err
	}
	f.calls++
	for _, c := range req.GetClaims() {
		if o, ok := f.held[c.GetKind()+":"+c.GetKey()]; ok && o != c.GetOwner() {
			e := connect.NewError(connect.CodeAlreadyExists, "held")
			d, _ := connectproto.NewErrorDetail(&errdetails.ErrorInfo{Reason: ReasonClaimConflict})
			return nil, e.WithDetail(d)
		}
	}
	for _, c := range req.GetClaims() {
		f.held[c.GetKind()+":"+c.GetKey()] = c.GetOwner()
	}
	return &cloudv1.ClaimResponse{}, nil
}

func (f *fakeClaims) Release(ctx context.Context, req *cloudv1.ReleaseRequest) (*cloudv1.ReleaseResponse, error) {
	if err := f.auth(ctx); err != nil {
		return nil, err
	}
	for _, c := range req.GetClaims() {
		if f.held[c.GetKind()+":"+c.GetKey()] == c.GetOwner() {
			delete(f.held, c.GetKind()+":"+c.GetKey())
		}
	}
	return &cloudv1.ReleaseResponse{}, nil
}

func (f *fakeClaims) auth(ctx context.Context) error {
	info, ok := connect.CallInfoForServerContext(ctx)
	if !ok || info.RequestHeader().Get("Authorization") != "Bearer "+f.token {
		return connect.NewError(connect.CodeUnauthenticated, "token")
	}
	return nil
}

func TestCloudClaims(t *testing.T) {
	f := &fakeClaims{held: map[string]string{"organization_slug:taken": "other"}, token: "secret"}
	server := connect.NewServer()
	cloudv1connect.RegisterClaimsServiceHandler(server, f)
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx := t.Context()

	c := newCloudClaims(srv.URL, "secret", nil)
	many := make([]port.GlobalClaim, 150)
	for i := range many {
		many[i] = port.GlobalClaim{Kind: port.ClaimMembership, Key: string(rune('a'+i%26)) + string(rune('0'+i/26)), Owner: "o"}
	}
	for _, tt := range []struct {
		name     string
		c        cloudClaims
		claims   []port.GlobalClaim
		conflict bool
		err      bool
	}{
		{name: "a free key", c: c, claims: []port.GlobalClaim{{Kind: port.ClaimOrganizationSlug, Key: "free", Owner: "o"}}},
		{name: "a held key", c: c, claims: []port.GlobalClaim{{Kind: port.ClaimOrganizationSlug, Key: "taken", Owner: "o"}}, conflict: true},
		{name: "batches of 100", c: c, claims: many},
		{name: "a wrong token", c: newCloudClaims(srv.URL, "wrong", nil), claims: []port.GlobalClaim{{Kind: port.ClaimUserEmail, Key: "a@b.c", Owner: "u"}}, err: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.c.Claim(ctx, tt.claims...)
			if got := errors.Is(err, core.ErrConflict); got != tt.conflict {
				t.Errorf("Claim() conflict got = %v (%v), want = %v", got, err, tt.conflict)
			}
			if got := err != nil && !tt.conflict; got != tt.err {
				t.Errorf("Claim() error got = %v, want error = %v", err, tt.err)
			}
		})
	}
	if f.held["membership:a0"] != "o" || f.held["membership:t5"] != "o" {
		t.Errorf("held got = %d keys, want = every batch claimed", len(f.held))
	}
	if err := c.Release(ctx, port.GlobalClaim{Kind: port.ClaimOrganizationSlug, Key: "free", Owner: "o"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.held["organization_slug:free"]; ok {
		t.Error("Release() got = still held, want = released")
	}
}
