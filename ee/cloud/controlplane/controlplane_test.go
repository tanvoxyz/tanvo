// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package controlplane_test

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tanvoxyz/tanvo/ee/cloud/billing"
	"github.com/tanvoxyz/tanvo/ee/cloud/controlplane"
	"github.com/tanvoxyz/tanvo/ee/cloud/directory"
	"github.com/tanvoxyz/tanvo/ee/cloud/internal/pgtest"
	"github.com/tanvoxyz/tanvo/ee/cloud/placement"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
	"github.com/tanvoxyz/tanvo/ee/cloud/tokens"
	accessv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1"
	cloudv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1/cloudv1connect"
)

var env pgtest.Env

func TestMain(m *testing.M) {
	os.Exit(env.Run(m, func(ctx context.Context, pool *pgxpool.Pool) error {
		return directory.Migrate(ctx, pool, slog.New(slog.DiscardHandler))
	}))
}

// The static tokens of the test's callers.
var (
	routerToken   = strings.Repeat("r", 32)
	cellToken     = strings.Repeat("c", 32)
	operatorToken = strings.Repeat("o", 32)
)

func testRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	reg, err := registry.Load(fstest.MapFS{
		"regions/fra.yaml": {Data: []byte("region: fra\ncity: Frankfurt\nendpoint: https://fra.tanvo.cloud\nhome: true\ncapacity: {organizations: 10}\n")},
		"regions/ams.yaml": {Data: []byte("region: ams\ncity: Amsterdam\nendpoint: https://ams.tanvo.cloud\ncapacity: {organizations: 10}\n")},
		"cells/fra-1.yaml": {Data: []byte("cell: fra-1\nregion: fra\nstate: open\napi: http://fra-1.svc\n")},
		"cells/fra-2.yaml": {Data: []byte("cell: fra-2\nregion: fra\nstate: open\napi: http://fra-2.svc\n")},
		"cells/ams-1.yaml": {Data: []byte("cell: ams-1\nregion: ams\nstate: closed\napi: http://ams-1.svc\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// fakeCells records the organizations created in each cell, and fails
// while failing is set.
type fakeCells struct {
	mu      sync.Mutex
	created map[string][]string
	owners  map[string]controlplane.Profile
	failing bool
}

func (f *fakeCells) CreateOrganization(_ context.Context, cell registry.Cell, e directory.Entry, owner controlplane.Profile) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing {
		return errors.New("cell down")
	}
	f.created[cell.ID] = append(f.created[cell.ID], e.ID)
	f.owners[e.ID] = owner
	return nil
}

func (f *fakeCells) Load(_ context.Context, cell registry.Cell) (placement.Load, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return placement.Load{Organizations: int64(len(f.created[cell.ID]))}, nil
}

type fakeProfiles struct{}

func (fakeProfiles) Profile(context.Context, string) (controlplane.Profile, error) {
	return controlplane.Profile{Email: "ada@example.com", Name: "Ada"}, nil
}

type fixture struct {
	url   string
	store *directory.Store
	cells *fakeCells
	key   ed25519.PrivateKey
}

// newFixture serves a control plane, with the options applied to its
// configuration.
func newFixture(t *testing.T, opts ...func(*controlplane.Config)) *fixture {
	t.Helper()
	reg := testRegistry(t)
	store := directory.New(env.Pool(t), time.Now)
	callers, err := tokens.ParseStatic("router:fra:" + routerToken + ",cell:fra-1:" + cellToken + ",operator:ops:" + operatorToken)
	if err != nil {
		t.Fatal(err)
	}
	_, key, _ := ed25519.GenerateKey(nil)
	pub, _ := key.Public().(ed25519.PublicKey)
	members, err := tokens.ParsePublicKeys("id1:" + base64.RawURLEncoding.EncodeToString(pub))
	if err != nil {
		t.Fatal(err)
	}
	cells := &fakeCells{created: map[string][]string{}, owners: map[string]controlplane.Profile{}}
	cfg := controlplane.Config{
		Registry: reg, Store: store, Callers: callers, Members: tokens.NewAccessVerifier(members, time.Now),
		Cells: cells, Loads: controlplane.NewLoads(reg, cells, nil), Profiles: fakeProfiles{}, PollInterval: 20 * time.Millisecond,
	}
	for _, o := range opts {
		o(&cfg)
	}
	h, err := controlplane.New(cfg).Handler()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &fixture{url: srv.URL, store: store, cells: cells, key: key}
}

// memberToken signs an access token of user the way identity does.
func (f *fixture) memberToken(user string) string {
	claims, _ := proto.MarshalOptions{Deterministic: true}.Marshal(accessv1.AccessTokenClaims_builder{
		Version: new(int32(1)), KeyId: new("id1"), SessionId: new(uuid.NewString()), UserId: new(user), Method: new("email_password"),
		IssuedAt: timestamppb.Now(), ExpiresAt: timestamppb.New(time.Now().Add(10 * time.Minute)),
	}.Build())
	sig := ed25519.Sign(f.key, append([]byte("tanvo.access_token.v1."), claims...))
	return base64.RawURLEncoding.EncodeToString(claims) + "." + base64.RawURLEncoding.EncodeToString(sig)
}

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func (f *fixture) client(token string) *connect.Client {
	return connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: bearer{token}}, f.url))
}

func TestAuthorization(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	lookup := cloudv1.LookupOrganizationRequest_builder{OrganizationId: new(uuid.NewString())}.Build()
	claim := cloudv1.ClaimRequest_builder{Claims: []*cloudv1.GlobalClaim{
		cloudv1.GlobalClaim_builder{Kind: new("user_email"), Key: new("a@b.c"), Owner: new("u1")}.Build(),
	}}.Build()
	for _, tt := range []struct {
		name  string
		token string
		call  func(c *connect.Client) error
		want  connect.Code
	}{
		{"router reads the directory", routerToken, func(c *connect.Client) error {
			_, err := cloudv1connect.NewDirectoryServiceClient(c).ListRegions(ctx, &cloudv1.ListRegionsRequest{})
			return err
		}, 0},
		{"router makes no claims", routerToken, func(c *connect.Client) error {
			_, err := cloudv1connect.NewClaimsServiceClient(c).Claim(ctx, claim)
			return err
		}, connect.CodePermissionDenied},
		{"cell makes claims", cellToken, func(c *connect.Client) error {
			_, err := cloudv1connect.NewClaimsServiceClient(c).Claim(ctx, claim)
			return err
		}, 0},
		{"cell looks up an organization", cellToken, func(c *connect.Client) error {
			_, err := cloudv1connect.NewDirectoryServiceClient(c).LookupOrganization(ctx, lookup)
			return err
		}, connect.CodeNotFound},
		{"cell reads no snapshot", cellToken, func(c *connect.Client) error {
			_, err := cloudv1connect.NewDirectoryServiceClient(c).GetSnapshot(ctx, cloudv1.GetSnapshotRequest_builder{Region: new("fra")}.Build())
			return err
		}, connect.CodePermissionDenied},
		{"operator reads a snapshot", operatorToken, func(c *connect.Client) error {
			_, err := cloudv1connect.NewDirectoryServiceClient(c).GetSnapshot(ctx, cloudv1.GetSnapshotRequest_builder{Region: new("fra")}.Build())
			return err
		}, 0},
		{"unknown token", strings.Repeat("x", 32), func(c *connect.Client) error {
			_, err := cloudv1connect.NewDirectoryServiceClient(c).ListRegions(ctx, &cloudv1.ListRegionsRequest{})
			return err
		}, connect.CodeUnauthenticated},
		{"a static token is no member", operatorToken, func(c *connect.Client) error {
			_, err := cloudv1connect.NewAccountServiceClient(c).ListOrganizations(ctx, &cloudv1.ListOrganizationsRequest{})
			return err
		}, connect.CodeUnauthenticated},
		{"a member reads no directory", f.memberToken(uuid.NewString()), func(c *connect.Client) error {
			_, err := cloudv1connect.NewDirectoryServiceClient(c).ListRegions(ctx, &cloudv1.ListRegionsRequest{})
			return err
		}, connect.CodeUnauthenticated},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call(f.client(tt.token))
			if got := connect.CodeOf(err); err != nil && got != tt.want || err == nil && tt.want != 0 {
				t.Errorf("got = %v, want = %v", err, tt.want)
			}
		})
	}
}

func TestCreateOrganization(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	user := uuid.NewString()
	account := cloudv1connect.NewAccountServiceClient(f.client(f.memberToken(user)))
	create := func(name, region, request string) (*cloudv1.CreateOrganizationResponse, error) {
		return account.CreateOrganization(ctx, cloudv1.CreateOrganizationRequest_builder{Name: new(name), Region: new(region), RequestId: new(request)}.Build())
	}

	// A cell down leaves the organization creating; the retry finishes it.
	f.cells.failing = true
	if _, err := create("Acme", "fra", "request-1"); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("CreateOrganization() with the cell down got = %v, want = Unavailable", err)
	}
	f.cells.failing = false
	got, err := create("Acme", "fra", "request-1")
	if err != nil {
		t.Fatal(err)
	}
	org := got.GetOrganization()
	if org.GetSlug() != "acme" || org.GetRegion().GetEndpoint() != "https://fra.tanvo.cloud" {
		t.Errorf("CreateOrganization() got = %v, want = acme in fra", org)
	}
	if again, err := create("Acme", "fra", "request-1"); err != nil || again.GetOrganization().GetId() != org.GetId() {
		t.Errorf("CreateOrganization() retried got = %v (%v), want = %s", again, err, org.GetId())
	}
	if o := f.cells.owners[org.GetId()]; o.UserID != user || o.Email != "ada@example.com" {
		t.Errorf("owner got = %+v, want = %s ada@example.com", o, user)
	}
	// The second goes to the emptier cell.
	second, err := create("Acme", "fra", "request-2")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.cells.created["fra-1"]) != 1 || len(f.cells.created["fra-2"]) != 1 || second.GetOrganization().GetSlug() != "acme-2" {
		t.Errorf("cells got = %v, slug %s, want = one organization in each, acme-2", f.cells.created, second.GetOrganization().GetSlug())
	}
	for _, tt := range []struct {
		region, reason string
		code           connect.Code
	}{
		{"ams", controlplane.ReasonNoCapacity, connect.CodeResourceExhausted},
		{"xyz", controlplane.ReasonUnknownRegion, connect.CodeInvalidArgument},
	} {
		if _, err := create("Other", tt.region, "request-"+tt.region); connect.CodeOf(err) != tt.code {
			t.Errorf("CreateOrganization() in %s got = %v, want = %v", tt.region, err, tt.code)
		}
	}

	// The cell's membership claim lists it for the member.
	cells := cloudv1connect.NewClaimsServiceClient(f.client(cellToken))
	if _, err := cells.Claim(ctx, cloudv1.ClaimRequest_builder{Claims: []*cloudv1.GlobalClaim{
		cloudv1.GlobalClaim_builder{Kind: new("membership"), Key: new(user + ":" + org.GetId()), Owner: new(org.GetId())}.Build(),
	}}.Build()); err != nil {
		t.Fatal(err)
	}
	list, err := account.ListOrganizations(ctx, &cloudv1.ListOrganizationsRequest{})
	if err != nil || len(list.GetOrganizations()) != 1 || list.GetOrganizations()[0].GetId() != org.GetId() {
		t.Errorf("ListOrganizations() got = %v (%v), want = %s", list, err, org.GetId())
	}
	_, err = cells.Claim(ctx, cloudv1.ClaimRequest_builder{Claims: []*cloudv1.GlobalClaim{
		cloudv1.GlobalClaim_builder{Kind: new("organization_slug"), Key: new("acme"), Owner: new(uuid.NewString())}.Build(),
	}}.Build())
	if connect.CodeOf(err) != connect.CodeAlreadyExists {
		t.Errorf("Claim() of a held slug got = %v, want = AlreadyExists", err)
	}
}

func TestFeed(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	dir := cloudv1connect.NewDirectoryServiceClient(f.client(routerToken))
	snap, err := dir.GetSnapshot(ctx, cloudv1.GetSnapshotRequest_builder{Region: new("fra")}.Build())
	if err != nil || len(snap.GetEntries()) != 0 {
		t.Fatalf("GetSnapshot() got = %v (%v), want = empty", snap, err)
	}
	type result struct {
		res *cloudv1.ListChangesResponse
		err error
	}
	done := make(chan result, 1)
	go func() {
		res, err := dir.ListChanges(ctx, cloudv1.ListChangesRequest_builder{
			Region: new("fra"), AfterVersion: new(snap.GetVersion()), Wait: durationpb.New(10 * time.Second),
		}.Build())
		done <- result{res, err}
	}()
	time.Sleep(100 * time.Millisecond)
	account := cloudv1connect.NewAccountServiceClient(f.client(f.memberToken(uuid.NewString())))
	created, err := account.CreateOrganization(ctx, cloudv1.CreateOrganizationRequest_builder{Name: new("Feed"), Region: new("fra"), RequestId: new("request-feed")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.err != nil || len(r.res.GetChanges()) != 1 {
		t.Fatalf("ListChanges() got = %v (%v), want = one change", r.res, r.err)
	}
	e := r.res.GetChanges()[0]
	if e.GetOrganizationId() != created.GetOrganization().GetId() || e.GetState() != cloudv1.LifecycleState_LIFECYCLE_STATE_ACTIVE ||
		e.GetEpoch() != 1 || !strings.HasPrefix(e.GetCellUrl(), "http://fra-") || e.GetVersion() != r.res.GetVersion() {
		t.Errorf("change got = %v, want = the organization active at epoch 1 with its cell's URL", e)
	}
	start := time.Now()
	empty, err := dir.ListChanges(ctx, cloudv1.ListChangesRequest_builder{
		Region: new("fra"), AfterVersion: new(r.res.GetVersion()), Wait: durationpb.New(200 * time.Millisecond),
	}.Build())
	if err != nil || len(empty.GetChanges()) != 0 || time.Since(start) < 200*time.Millisecond {
		t.Errorf("ListChanges() with nothing new got = %v (%v) after %v, want = none after the wait", empty, err, time.Since(start))
	}
	look, err := dir.LookupOrganization(ctx, cloudv1.LookupOrganizationRequest_builder{OrganizationId: new(e.GetOrganizationId())}.Build())
	if err != nil || look.GetEntry().GetCellId() != e.GetCellId() {
		t.Errorf("LookupOrganization() got = %v (%v), want = %s", look, err, e.GetCellId())
	}
}

// fakeBilling is a billing organization with one plan for every
// organization in plans.
type fakeBilling struct {
	plans map[string]billing.PlanInfo
}

func (f fakeBilling) PlanOf(_ context.Context, org string) (billing.PlanInfo, error) {
	p, ok := f.plans[org]
	if !ok {
		return billing.PlanInfo{}, billing.ErrNoSubscription
	}
	return p, nil
}

func (f fakeBilling) PortalURL(_ context.Context, org string) (string, error) {
	return "https://billing.tanvo.cloud/customer-portal/" + org, nil
}

// TestCapabilities lists the regions, home first, and tells whether the
// organizations are billed.
func TestCapabilities(t *testing.T) {
	for _, tt := range []struct {
		name    string
		billing controlplane.Billing
		want    bool
	}{
		{name: "billed", billing: fakeBilling{}, want: true},
		{name: "not billed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, func(c *controlplane.Config) { c.Billing = tt.billing })
			account := cloudv1connect.NewAccountServiceClient(f.client(f.memberToken(uuid.NewString())))
			got, err := account.GetCapabilities(t.Context(), &cloudv1.GetCapabilitiesRequest{})
			if err != nil {
				t.Fatal(err)
			}
			var codes []string
			for _, r := range got.GetRegions() {
				codes = append(codes, r.GetCode())
			}
			if !slices.Equal(codes, []string{"fra", "ams"}) || !got.GetRegions()[0].GetHome() || got.GetBilling() != tt.want {
				t.Errorf("GetCapabilities() got = %v, want = fra (home), ams, billing %v", got, tt.want)
			}
		})
	}
}

// TestOrganizationBilling returns a member's organization's plan and
// portal, and refuses the others.
func TestOrganizationBilling(t *testing.T) {
	ctx := t.Context()
	bill := fakeBilling{plans: map[string]billing.PlanInfo{}}
	f := newFixture(t, func(c *controlplane.Config) { c.Billing = bill })
	user := uuid.NewString()
	account := cloudv1connect.NewAccountServiceClient(f.client(f.memberToken(user)))
	org, err := account.CreateOrganization(ctx, cloudv1.CreateOrganizationRequest_builder{
		Name: new("Acme"), Region: new("fra"), RequestId: new(uuid.NewString()),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	id := org.GetOrganization().GetId()
	if _, err := cloudv1connect.NewClaimsServiceClient(f.client(cellToken)).Claim(ctx, cloudv1.ClaimRequest_builder{Claims: []*cloudv1.GlobalClaim{
		cloudv1.GlobalClaim_builder{Kind: new("membership"), Key: new(user + ":" + id), Owner: new(id)}.Build(),
	}}.Build()); err != nil {
		t.Fatal(err)
	}
	get := func(c cloudv1connect.AccountServiceClient) (*cloudv1.GetOrganizationBillingResponse, error) {
		return c.GetOrganizationBilling(ctx, cloudv1.GetOrganizationBillingRequest_builder{OrganizationId: new(id)}.Build())
	}
	if _, err := get(account); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("GetOrganizationBilling() before the subscription got = %v, want = NotFound", err)
	}
	bill.plans[id] = billing.PlanInfo{Code: "pro", Name: "Pro"}
	got, err := get(account)
	if err != nil || got.GetPlan() != "pro" || got.GetPlanName() != "Pro" || !strings.HasSuffix(got.GetPortalUrl(), "/"+id) {
		t.Errorf("GetOrganizationBilling() got = %v (%v), want = pro with its portal", got, err)
	}
	stranger := cloudv1connect.NewAccountServiceClient(f.client(f.memberToken(uuid.NewString())))
	if _, err := get(stranger); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("GetOrganizationBilling() of a stranger got = %v, want = PermissionDenied", err)
	}
	if list, err := account.ListOrganizations(ctx, &cloudv1.ListOrganizationsRequest{}); err != nil ||
		list.GetOrganizations()[0].GetState() != cloudv1.LifecycleState_LIFECYCLE_STATE_ACTIVE {
		t.Errorf("ListOrganizations() state got = %v (%v), want = active", list, err)
	}

	unbilled := newFixture(t)
	_, err = get(cloudv1connect.NewAccountServiceClient(unbilled.client(unbilled.memberToken(user))))
	if connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("GetOrganizationBilling() without billing got = %v, want = Unimplemented", err)
	}
}
