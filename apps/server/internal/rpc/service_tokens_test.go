package rpc_test

import (
	"context"
	"crypto/rand"
	"net/http"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/tanvoxyz/tanvo/apps/server/internal/app"
	"github.com/tanvoxyz/tanvo/apps/server/internal/rpc"
	"github.com/tanvoxyz/tanvo/apps/server/internal/rpctest"
	"github.com/tanvoxyz/tanvo/libs/auth"
	"github.com/tanvoxyz/tanvo/libs/core/permission"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	accessv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1/accessv1connect"
)

func serviceTokensClient(s *rpctest.Server, c rpctest.Credential) accessv1connect.ServiceTokenServiceClient {
	return accessv1connect.NewServiceTokenServiceClient(s.Connect(c))
}

// mcpServer returns a server with service token keys and a verifier of
// its tokens.
func mcpServer(t *testing.T) (*rpctest.Server, *auth.ServiceTokens) {
	t.Helper()
	key, err := auth.GenerateServiceTokenKey(rand.Reader, "k1")
	if err != nil {
		t.Fatal(err)
	}
	s := rpctest.New(t, func(o *app.APIOptions) { o.ServiceTokenKeys = []auth.ServiceTokenKey{key} })
	verifier, err := auth.NewServiceTokens(auth.ServiceTokenConfig{Keys: []auth.ServiceTokenKey{key}}, s.Clock)
	if err != nil {
		t.Fatal(err)
	}
	return s, verifier
}

// mcpToken returns an MCP token of cred.
func mcpToken(t *testing.T, s *rpctest.Server, cred rpctest.Credential, writes bool) rpctest.Credential {
	t.Helper()
	res, err := serviceTokensClient(s, cred).CreateMcpToken(t.Context(), accessv1.CreateMcpTokenRequest_builder{AllowWrites: new(writes)}.Build())
	if err != nil {
		t.Fatalf("CreateMcpToken() error got = %v, want = nil", err)
	}
	return rpctest.Credential{Token: res.GetToken()}
}

func TestCreateMcpToken(t *testing.T) {
	t.Parallel()
	s, verifier := mcpServer(t)
	manager := member(t, s, "manager@tanvo.test", permission.BuiltInRoleManager)
	for _, tt := range []struct {
		name   string
		cred   rpctest.Credential
		req    *accessv1.CreateMcpTokenRequest
		ttl    time.Duration
		writes bool
		code   connect.Code
	}{
		{name: "read-only by default", cred: s.Session, req: &accessv1.CreateMcpTokenRequest{}, ttl: auth.DefaultMCPTokenTTL},
		{name: "writes for an hour", cred: s.Session, req: accessv1.CreateMcpTokenRequest_builder{AllowWrites: new(true), Ttl: durationpb.New(time.Hour)}.Build(), ttl: time.Hour, writes: true},
		{name: "ttl above 30 days", cred: s.Session, req: accessv1.CreateMcpTokenRequest_builder{Ttl: durationpb.New(31 * 24 * time.Hour)}.Build(), code: connect.CodeInvalidArgument},
		// config/permissions.yml: ai_conversations:create is the admin's.
		{name: "manager", cred: session(t, s, manager), req: &accessv1.CreateMcpTokenRequest{}, code: connect.CodePermissionDenied},
		{name: "api key", cred: s.APIKey, req: &accessv1.CreateMcpTokenRequest{}, code: connect.CodePermissionDenied},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res, err := serviceTokensClient(s, tt.cred).CreateMcpToken(t.Context(), tt.req)
			if tt.code != 0 {
				wantCode(t, err, tt.code, "")
				return
			}
			if err != nil {
				t.Fatalf("CreateMcpToken() error got = %v, want = nil", err)
			}
			claims, err := verifier.Verify(res.GetToken(), auth.ServiceTokenAudienceMCP)
			if err != nil {
				t.Fatalf("Verify() error got = %v, want = nil", err)
			}
			if claims.Subject != "user:"+s.User.ID.String() || claims.OrganizationID != s.Org.ID || claims.Has(auth.MCPWrite) != tt.writes || res.GetAllowWrites() != tt.writes {
				t.Errorf("claims got = %+v, want = the admin in the organization, writes %v", claims, tt.writes)
			}
			if got, want := res.GetExpiresAt().AsTime(), s.Clock.Now().Truncate(time.Second).Add(tt.ttl); !got.Equal(want) {
				t.Errorf("expires_at got = %s, want = %s", got, want)
			}
		})
	}
	t.Run("not configured", func(t *testing.T) {
		plain := rpctest.New(t)
		_, err := serviceTokensClient(plain, plain.Session).CreateMcpToken(t.Context(), &accessv1.CreateMcpTokenRequest{})
		wantCode(t, err, connect.CodeFailedPrecondition, rpc.ReasonNotConfigured)
	})
}

func TestMcpTokenAuthentication(t *testing.T) {
	t.Parallel()
	s, _ := mcpServer(t)
	read := mcpToken(t, s, s.Session, false)
	write := mcpToken(t, s, s.Session, true)
	for _, tt := range []struct {
		name         string
		cred         rpctest.Credential
		method, path string
		body         any
		status       int
	}{
		{name: "read-only token reads", cred: read, method: http.MethodGet, path: "/v1/plans", status: http.StatusOK},
		{name: "read-only token writes", cred: read, method: http.MethodPost, path: "/v1/customers", body: `{"external_id":"cus_1"}`, status: http.StatusForbidden},
		{name: "token allowed to write", cred: write, method: http.MethodPost, path: "/v1/customers", body: `{"external_id":"cus_2"}`, status: http.StatusOK},
		{name: "token ignores the organization header", cred: rpctest.Credential{Token: read.Token, Organization: "not-an-id"}, method: http.MethodGet, path: "/v1/plans", status: http.StatusOK},
		{name: "token managing access", cred: write, method: http.MethodPost, path: "/v1/api_keys", body: `{"name":"agent"}`, status: http.StatusForbidden},
		{name: "token issuing a token", cred: write, method: http.MethodPost, path: "/v1/mcp_tokens", body: `{}`, status: http.StatusForbidden},
		{name: "tampered token", cred: rpctest.Credential{Token: read.Token + "x"}, method: http.MethodGet, path: "/v1/plans", status: http.StatusUnauthorized},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if status, body := s.REST(t, tt.cred, tt.method, tt.path, tt.body); status != tt.status {
				t.Errorf("got status = %d (%s), want = %d", status, body, tt.status)
			}
		})
	}
	t.Run("authenticated rpc", func(t *testing.T) {
		_, err := accessv1connect.NewAuthServiceClient(s.Connect(read)).GetCurrentUser(t.Context(), &accessv1.GetCurrentUserRequest{})
		wantCode(t, err, connect.CodePermissionDenied, rpc.ReasonForbidden)
	})
	t.Run("read-only reason", func(t *testing.T) {
		_, err := serviceTokensClient(s, read).CreateMcpToken(t.Context(), &accessv1.CreateMcpTokenRequest{})
		wantCode(t, err, connect.CodePermissionDenied, rpc.ReasonReadOnlyToken)
	})
	t.Run("revoked member", func(t *testing.T) {
		finance := member(t, s, "admin2@tanvo.test", permission.BuiltInRoleAdmin)
		tok := mcpToken(t, s, session(t, s, finance), false)
		if status, _ := s.REST(t, tok, http.MethodGet, "/v1/plans", nil); status != http.StatusOK {
			t.Fatalf("before revocation got status = %d, want = 200", status)
		}
		err := s.Store.InTx(t.Context(), func(ctx context.Context, r port.Repos) error {
			if err := finance.Revoke(s.Clock.Now()); err != nil {
				return err
			}
			return r.Memberships.Update(ctx, finance)
		})
		if err != nil {
			t.Fatal(err)
		}
		if status, body := s.REST(t, tok, http.MethodGet, "/v1/plans", nil); status != http.StatusUnauthorized {
			t.Errorf("after revocation got status = %d (%s), want = 401", status, body)
		}
	})
}
