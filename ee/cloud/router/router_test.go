// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package router_test

import (
	"context"
	"encoding/base32"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/google/uuid"

	"github.com/tanvoxyz/tanvo/ee/cloud/router"
	cloudv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1/cloudv1connect"
)

// fakeDirectory is the control plane's DirectoryService over entries the
// test changes; the feed serves only what publish made visible.
type fakeDirectory struct {
	mu        sync.Mutex
	version   int64
	entries   map[string]*cloudv1.DirectoryEntry // the truth, for lookups
	published []*cloudv1.DirectoryEntry          // the feed
	lookups   int
}

func (f *fakeDirectory) put(org, region, cell, cellURL string, epoch int64, publish bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.version++
	e := cloudv1.DirectoryEntry_builder{
		OrganizationId: new(org), Region: new(region), CellId: new(cell), CellUrl: new(cellURL),
		State: cloudv1.LifecycleState_LIFECYCLE_STATE_ACTIVE.Enum(), Epoch: new(epoch), Version: new(f.version),
		Limits: cloudv1.Limits_builder{RequestsPerSecond: new(1.0), Burst: new(int32(2))}.Build(),
	}.Build()
	f.entries[org] = e
	if publish {
		f.published = append(f.published, e)
	}
}

func (f *fakeDirectory) ListRegions(context.Context, *cloudv1.ListRegionsRequest) (*cloudv1.ListRegionsResponse, error) {
	return cloudv1.ListRegionsResponse_builder{Regions: []*cloudv1.Region{
		cloudv1.Region_builder{Code: new("fra"), Endpoint: new("https://fra.tanvo.test")}.Build(),
		cloudv1.Region_builder{Code: new("sgp"), Endpoint: new("https://sgp.tanvo.test")}.Build(),
	}}.Build(), nil
}

func (f *fakeDirectory) GetSnapshot(_ context.Context, req *cloudv1.GetSnapshotRequest) (*cloudv1.GetSnapshotResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	latest := map[string]*cloudv1.DirectoryEntry{}
	var v int64
	for _, e := range f.published {
		if e.GetRegion() == req.GetRegion() {
			latest[e.GetOrganizationId()] = e
		}
		v = max(v, e.GetVersion())
	}
	res := cloudv1.GetSnapshotResponse_builder{Version: new(v)}.Build()
	for _, e := range latest {
		res.SetEntries(append(res.GetEntries(), e))
	}
	return res, nil
}

func (f *fakeDirectory) ListChanges(ctx context.Context, req *cloudv1.ListChangesRequest) (*cloudv1.ListChangesResponse, error) {
	deadline := time.Now().Add(req.GetWait().AsDuration())
	for {
		f.mu.Lock()
		res := cloudv1.ListChangesResponse_builder{Version: new(req.GetAfterVersion())}.Build()
		for _, e := range f.published {
			if e.GetVersion() > req.GetAfterVersion() && e.GetRegion() == req.GetRegion() {
				res.SetChanges(append(res.GetChanges(), e))
				res.SetVersion(e.GetVersion())
			}
		}
		f.mu.Unlock()
		if len(res.GetChanges()) > 0 || time.Now().After(deadline) {
			return res, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func (f *fakeDirectory) LookupOrganization(_ context.Context, req *cloudv1.LookupOrganizationRequest) (*cloudv1.LookupOrganizationResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookups++
	e, ok := f.entries[req.GetOrganizationId()]
	if !ok {
		return nil, connect.NewError(connect.CodeNotFound, "no such organization")
	}
	return cloudv1.LookupOrganizationResponse_builder{Entry: e}.Build(), nil
}

// cell is a fake cell: it answers what it received, and refuses the
// organizations it no longer serves the way a cell does, with its epoch.
type cell struct {
	id    string
	srv   *httptest.Server
	mu    sync.Mutex
	moved map[string]int64
}

type answer struct {
	Cell, Epoch, Body, Host, XFF string
	Proto                        int
}

func newCell(t *testing.T, id string) *cell {
	c := &cell{id: id, moved: map[string]int64{}}
	c.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		org := r.Header.Get(router.OrganizationHeader)
		c.mu.Lock()
		epoch, moved := c.moved[org]
		c.mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		if moved {
			w.Header().Set(router.CellEpochHeader, strconv.FormatInt(epoch, 10))
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"failed_precondition"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(answer{
			Cell: id, Epoch: r.Header.Get(router.CellEpochHeader), Body: string(body), Host: r.Host,
			XFF: r.Header.Get("X-Forwarded-For"), Proto: r.ProtoMajor,
		})
	}))
	c.srv.Config.Protocols = new(http.Protocols)
	c.srv.Config.Protocols.SetHTTP1(true)
	c.srv.Config.Protocols.SetUnencryptedHTTP2(true)
	c.srv.Start()
	t.Cleanup(c.srv.Close)
	return c
}

type fixture struct {
	dir      *fakeDirectory
	router   *router.Router
	srv      *httptest.Server
	d        *router.Directory
	cells    map[string]*cell
	identity *cell
}

func newFixture(t *testing.T, limiter router.Limiter) *fixture {
	t.Helper()
	f := &fixture{dir: &fakeDirectory{entries: map[string]*cloudv1.DirectoryEntry{}}, cells: map[string]*cell{}}
	server := connect.NewServer()
	cloudv1connect.RegisterDirectoryServiceHandler(server, f.dir)
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	cp := httptest.NewServer(mux)
	t.Cleanup(cp.Close)
	for _, id := range []string{"fra-1", "fra-2"} {
		f.cells[id] = newCell(t, id)
	}
	f.identity = newCell(t, "identity")
	identity, _ := url.Parse(f.identity.srv.URL)
	f.d = router.NewDirectory(cloudv1connect.NewDirectoryServiceClient(connect.NewClient(connecthttp.NewTransport(http.DefaultClient, cp.URL))), "fra", nil)
	f.router = router.New(router.Config{
		Region: "fra", Directory: f.d, Identity: identity, Limiter: limiter,
		Defaults: router.Limits{RequestsPerSecond: 1000, MaxBodyBytes: 1024},
	})
	f.srv = httptest.NewServer(f.router)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fixture) follow(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		f.d.Follow(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	for !f.d.Loaded() {
		time.Sleep(5 * time.Millisecond)
	}
}

func (f *fixture) do(t *testing.T, org, body string, h map[string]string) (*http.Response, answer) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, f.srv.URL+"/tanvo.customer.v1.CustomerService/ListCustomers", r)
	req.Header.Set("Content-Type", "application/json")
	if org != "" {
		req.Header.Set(router.OrganizationHeader, org)
	}
	for k, v := range h {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var a answer
	raw, _ := io.ReadAll(res.Body)
	_ = json.Unmarshal(raw, &a)
	if res.StatusCode == http.StatusOK {
		return res, a
	}
	res.Body = io.NopCloser(strings.NewReader(string(raw)))
	return res, a
}

func reasonOf(t *testing.T, res *http.Response) string {
	t.Helper()
	raw, _ := io.ReadAll(res.Body)
	var e struct {
		Details []struct{ Debug struct{ Reason string } }
	}
	_ = json.Unmarshal(raw, &e)
	if len(e.Details) == 0 {
		return string(raw)
	}
	return e.Details[0].Debug.Reason
}

func TestRouting(t *testing.T) {
	f := newFixture(t, nil)
	a, b, foreign := uuid.NewString(), uuid.NewString(), uuid.NewString()
	f.dir.put(a, "fra", "fra-1", f.cells["fra-1"].srv.URL, 3, true)
	f.dir.put(foreign, "sgp", "sgp-1", "http://sgp-1.invalid", 1, true)
	f.follow(t)

	// Routed by the header, with the epoch, over h2c; the client's epoch
	// is not believed.
	res, got := f.do(t, a, "{}", map[string]string{router.CellEpochHeader: "99", "X-Forwarded-For": "203.0.113.9"})
	if res.StatusCode != http.StatusOK || got.Cell != "fra-1" || got.Epoch != "3" || got.Proto != 2 || got.Body != "{}" ||
		!strings.HasPrefix(got.XFF, "203.0.113.9, ") {
		t.Errorf("routed got = %d %+v, want = fra-1 at epoch 3 over HTTP/2 with the forwarded-for chain", res.StatusCode, got)
	}
	// An organization created after the snapshot: one lookup.
	f.dir.put(b, "fra", "fra-2", f.cells["fra-2"].srv.URL, 1, false)
	if res, got := f.do(t, b, "", nil); res.StatusCode != http.StatusOK || got.Cell != "fra-2" {
		t.Errorf("new organization got = %d %+v, want = fra-2", res.StatusCode, got)
	}
	// No organization: identity.
	if res, got := f.do(t, "", "", map[string]string{"Authorization": "Bearer eyJhbGciOi.signature"}); res.StatusCode != http.StatusOK || got.Cell != "identity" || got.Epoch != "" {
		t.Errorf("no organization got = %d %+v, want = identity without an epoch", res.StatusCode, got)
	}
	for _, tt := range []struct {
		name, org, body string
		status          int
		reason          string
	}{
		{"unknown organization", uuid.NewString(), "", http.StatusNotFound, router.ReasonUnknownOrganization},
		{"wrong region", foreign, "", http.StatusBadRequest, router.ReasonWrongRegion},
		{"body too large", a, strings.Repeat("x", 2000), http.StatusTooManyRequests, router.ReasonBodyTooLarge},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res, _ := f.do(t, tt.org, tt.body, nil)
			if reason := reasonOf(t, res); res.StatusCode != tt.status || reason != tt.reason {
				t.Errorf("got = %d %s, want = %d %s", res.StatusCode, reason, tt.status, tt.reason)
			}
		})
	}
	// A miss is remembered for a while.
	n := f.dir.lookups
	unknown := uuid.NewString()
	f.do(t, unknown, "", nil)
	f.do(t, unknown, "", nil)
	if f.dir.lookups != n+1 {
		t.Errorf("lookups got = %d, want = %d", f.dir.lookups, n+1)
	}
}

func TestFencing(t *testing.T) {
	f := newFixture(t, nil)
	org := uuid.NewString()
	f.dir.put(org, "fra", "fra-1", f.cells["fra-1"].srv.URL, 1, true)
	f.follow(t)
	if _, got := f.do(t, org, "", nil); got.Cell != "fra-1" {
		t.Fatalf("before the move got = %+v, want = fra-1", got)
	}
	// The organization moves to fra-2 at epoch 2 while the feed stalls:
	// fra-1 refuses, the router looks the organization up and resends.
	f.dir.put(org, "fra", "fra-2", f.cells["fra-2"].srv.URL, 2, false)
	f.cells["fra-1"].mu.Lock()
	f.cells["fra-1"].moved[org] = 2
	f.cells["fra-1"].mu.Unlock()
	res, got := f.do(t, org, `{"page":1}`, nil)
	if res.StatusCode != http.StatusOK || got.Cell != "fra-2" || got.Epoch != "2" || got.Body != `{"page":1}` {
		t.Errorf("after the move got = %d %+v, want = fra-2 at epoch 2 with the body", res.StatusCode, got)
	}
	// The directory keeps the new placement.
	if res, got := f.do(t, org, "", nil); res.StatusCode != http.StatusOK || got.Cell != "fra-2" {
		t.Errorf("next request got = %d %+v, want = fra-2", res.StatusCode, got)
	}
	// A refusal without a later placement, as a read-only organization's,
	// reaches the client.
	f.cells["fra-2"].mu.Lock()
	f.cells["fra-2"].moved[org] = 2
	f.cells["fra-2"].mu.Unlock()
	if res, _ := f.do(t, org, "", nil); res.StatusCode != http.StatusBadRequest || res.Header.Get(router.CellEpochHeader) == "" {
		t.Errorf("refusal got = %d %v, want = 400 with the epoch", res.StatusCode, res.Header)
	}
	// A cell past the directory's epoch has switched a move the control
	// plane has not recorded yet: the client is asked to retry.
	f.cells["fra-2"].mu.Lock()
	f.cells["fra-2"].moved[org] = 3
	f.cells["fra-2"].mu.Unlock()
	if res, _ := f.do(t, org, "", nil); res.StatusCode != http.StatusServiceUnavailable || res.Header.Get("Retry-After") == "" ||
		reasonOf(t, res) != router.ReasonOrganizationMoving {
		t.Errorf("cell ahead got = %d %v, want = 503 organization_moving with Retry-After", res.StatusCode, res.Header)
	}
}

func TestFeed(t *testing.T) {
	f := newFixture(t, nil)
	f.follow(t)
	org := uuid.NewString()
	f.dir.put(org, "fra", "fra-2", f.cells["fra-2"].srv.URL, 1, true)
	deadline := time.Now().Add(5 * time.Second)
	for f.d.Version() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	n := f.dir.lookups
	if res, got := f.do(t, org, "", nil); res.StatusCode != http.StatusOK || got.Cell != "fra-2" || f.dir.lookups != n {
		t.Errorf("got = %d %+v after %d lookups, want = fra-2 from the feed", res.StatusCode, got, f.dir.lookups-n)
	}
}

func TestThrottling(t *testing.T) {
	f := newFixture(t, router.NewLocalLimiter())
	org := uuid.NewString()
	f.dir.put(org, "fra", "fra-1", f.cells["fra-1"].srv.URL, 1, true)
	f.follow(t)
	var codes []int
	for range 3 {
		res, _ := f.do(t, org, "", nil)
		codes = append(codes, res.StatusCode)
		if res.StatusCode == http.StatusTooManyRequests && (res.Header.Get("Retry-After") == "" || reasonOf(t, res) != router.ReasonRateLimited) {
			t.Errorf("throttled got = %v, want = Retry-After and rate_limited", res.Header)
		}
	}
	if codes[0] != http.StatusOK || codes[1] != http.StatusOK || codes[2] != http.StatusTooManyRequests {
		t.Errorf("statuses got = %v, want = 200 200 429 (burst 2)", codes)
	}
	// Another organization has its own bucket.
	other := uuid.NewString()
	f.dir.put(other, "fra", "fra-1", f.cells["fra-1"].srv.URL, 1, true)
	if res, _ := f.do(t, other, "", nil); res.StatusCode != http.StatusOK {
		t.Errorf("another organization got = %d, want = 200", res.StatusCode)
	}
}

func TestOrganizationOf(t *testing.T) {
	org := uuid.New()
	id := org.String()
	key := "tnv_" + base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding).EncodeToString(org[:]) + "_secret"
	for _, tt := range []struct {
		name, path, auth, header string
		want                     string
	}{
		{name: "api key", path: "/v1/customers", auth: "Bearer " + key, want: id},
		{name: "scoped token", path: "/v1/portal", auth: "Bearer " + id + ".payload.mac", want: id},
		{name: "session header", path: "/v1/customers", auth: "Bearer claims.signature", header: strings.ToUpper(id), want: id},
		{name: "access token alone", path: "/v1/me", auth: "Bearer claims.signature"},
		{name: "webhook", path: "/webhooks/stripe/" + id + "/" + uuid.NewString(), want: id},
		{name: "x402 link", path: "/x402/invoice_payments/" + id + ".token", want: id},
		{name: "file link", path: "/files/" + id + "/ref", want: id},
		{name: "oauth state", path: "/integrations/xero/callback?state=" + id + ".nonce", want: id},
		{name: "malformed key", path: "/v1/customers", auth: "Bearer tnv_short_secret"},
		{name: "nil organization", path: "/files/00000000-0000-0000-0000-000000000000/ref"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, tt.path, nil)
			if tt.auth != "" {
				r.Header.Set("Authorization", tt.auth)
			}
			if tt.header != "" {
				r.Header.Set(router.OrganizationHeader, tt.header)
			}
			got, ok := router.OrganizationOf(r)
			if got != tt.want || ok != (tt.want != "") {
				t.Errorf("OrganizationOf() got = %q %v, want = %q", got, ok, tt.want)
			}
		})
	}
}
