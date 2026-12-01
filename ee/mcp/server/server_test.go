// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package server

import (
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/tanvoxyz/tanvo/ee/mcp/catalog"
	"github.com/tanvoxyz/tanvo/ee/mcp/core"
	"github.com/tanvoxyz/tanvo/ee/mcp/internal/fakecore"
	"github.com/tanvoxyz/tanvo/ee/servicetoken"
	"github.com/tanvoxyz/tanvo/libs/proto/descriptor"
)

// now is the wall clock at the start of the tests: the SDK's bearer token
// middleware checks the token's expiry against time.Now, not the verifier's
// clock, so a fixed date would expire the tokens once it passed.
var now = time.Now().UTC().Truncate(time.Second)

type fixture struct {
	priv     ed25519.PrivateKey
	verifier *servicetoken.Verifier
	core     *fakecore.Core
	server   *Server
	licensed atomic.Bool
	read     string
	write    string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{priv: priv}
	f.licensed.Store(true)
	f.verifier = servicetoken.NewVerifier(servicetoken.Keys{"k1": pub}, servicetoken.AudienceMCP, func() time.Time { return now })
	f.read = f.token(t, servicetoken.AudienceMCP, PermissionRead)
	f.write = f.token(t, servicetoken.AudienceMCP, PermissionRead, PermissionWrite)
	f.core = fakecore.Start(t, f.read, f.write)
	files, err := descriptor.Files()
	if err != nil {
		t.Fatal(err)
	}
	all, err := catalog.New(files)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := all.Select([]string{"catalog", "customer"})
	if err != nil {
		t.Fatal(err)
	}
	f.server, err = New(Options{
		Catalog:  cat,
		Core:     core.New(f.core.URL, http.DefaultClient, files),
		Licensed: f.licensed.Load,
		Version:  "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) token(t *testing.T, audience string, perms ...string) string {
	t.Helper()
	tok, err := servicetoken.Sign(f.priv, "k1", servicetoken.Claims{
		Audience: audience, OrganizationID: "01a22b6f-084b-7802-84f4-3d6603bfc97a", Subject: "user:u1",
		Permissions: perms, ExpiresAt: now.Add(time.Hour),
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// bearer adds a bearer token to each request.
type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

// connectHTTP connects an MCP client to the HTTP handler with token.
func (f *fixture) connectHTTP(t *testing.T, token string) (*mcp.ClientSession, error) {
	t.Helper()
	srv := httptest.NewServer(f.server.HTTPHandler(f.verifier))
	t.Cleanup(srv.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint: srv.URL, HTTPClient: &http.Client{Transport: bearer{token}}, MaxRetries: -1,
	}, nil)
	if err == nil {
		t.Cleanup(func() { _ = cs.Close() })
	}
	return cs, err
}

func toolNames(t *testing.T, cs *mcp.ClientSession) []string {
	t.Helper()
	var names []string
	for tool, err := range cs.Tools(t.Context(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, tool.Name)
	}
	return names
}

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestHTTP(t *testing.T) {
	f := newFixture(t)

	t.Run("read-only token", func(t *testing.T) {
		cs, err := f.connectHTTP(t, f.read)
		if err != nil {
			t.Fatal(err)
		}
		names := toolNames(t, cs)
		if !slices.Contains(names, "list_plans") || slices.Contains(names, "create_customer") {
			t.Errorf("got tools = %v, want list_plans and no create_customer", names)
		}
		res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_plans", Arguments: map[string]any{"filter": "status = \"active\""}})
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError || !strings.Contains(text(res), `"code":"starter"`) {
			t.Errorf("got result = %s (error %v), want the starter plan", text(res), res.IsError)
		}
		if _, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "create_customer", Arguments: map[string]any{}}); err == nil {
			t.Error("got no error calling a hidden write tool, want one")
		}
	})

	t.Run("token allowing writes", func(t *testing.T) {
		cs, err := f.connectHTTP(t, f.write)
		if err != nil {
			t.Fatal(err)
		}
		if names := toolNames(t, cs); !slices.Contains(names, "create_customer") {
			t.Errorf("got tools = %v, want create_customer", names)
		}
		res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "create_customer", Arguments: map[string]any{"customer": map[string]any{"external_id": "cus_9"}}})
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError || !slices.Contains(f.core.Customers(), "cus_9") {
			t.Errorf("got result = %s, customers = %v, want cus_9 created", text(res), f.core.Customers())
		}
	})

	t.Run("errors are results", func(t *testing.T) {
		cs, err := f.connectHTTP(t, f.write)
		if err != nil {
			t.Fatal(err)
		}
		for _, tt := range []struct {
			name string
			args map[string]any
			want string
		}{
			{name: "create_customer", args: map[string]any{"customer": map[string]any{}}, want: "invalid_argument: customer.external_id is required"},
			{name: "list_plans", args: map[string]any{"nope": 1}, want: `invalid arguments`},
		} {
			res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tt.name, Arguments: tt.args})
			if err != nil {
				t.Fatal(err)
			}
			if !res.IsError || !strings.Contains(text(res), tt.want) {
				t.Errorf("%s: got result = %q (error %v), want an error containing %q", tt.name, text(res), res.IsError, tt.want)
			}
		}
	})

	t.Run("refused", func(t *testing.T) {
		for _, tt := range []struct {
			name   string
			token  string
			status int
		}{
			{name: "no token", status: http.StatusUnauthorized},
			{name: "Data API token", token: f.token(t, servicetoken.AudienceDataAPI, PermissionRead), status: http.StatusUnauthorized},
			{name: "token without mcp:read", token: f.token(t, servicetoken.AudienceMCP), status: http.StatusUnauthorized},
			{name: "tampered token", token: f.read + "x", status: http.StatusUnauthorized},
		} {
			srv := httptest.NewServer(f.server.HTTPHandler(f.verifier))
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			if tt.token != "" {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			srv.Close()
			if res.StatusCode != tt.status {
				t.Errorf("%s: got status = %d, want = %d", tt.name, res.StatusCode, tt.status)
			}
		}
	})

	t.Run("license expired", func(t *testing.T) {
		f.licensed.Store(false)
		defer f.licensed.Store(true)
		if _, err := f.connectHTTP(t, f.read); err == nil {
			t.Error("got a session without a license, want an error")
		}
	})
}

func TestRun(t *testing.T) {
	f := newFixture(t)
	claims, err := f.verifier.Verify(f.read)
	if err != nil {
		t.Fatal(err)
	}
	st, ct := mcp.NewInMemoryTransports()
	errc := make(chan error, 1)
	go func() { errc <- f.server.Run(t.Context(), st, f.read, claims) }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	if names := toolNames(t, cs); slices.Contains(names, "create_customer") || !slices.Contains(names, "get_plan") {
		t.Errorf("got tools = %v, want the reads only", names)
	}
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_plans"})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError || !strings.Contains(text(res), `"starter"`) {
		t.Errorf("got result = %s, want the starter plan", text(res))
	}
	f.licensed.Store(false)
	res, err = cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_plans"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || !strings.Contains(text(res), "license") {
		t.Errorf("got result = %s, want a license error", text(res))
	}
	_ = cs.Close()
	if err := <-errc; err != nil {
		t.Errorf("got run error = %v, want none", err)
	}
}
