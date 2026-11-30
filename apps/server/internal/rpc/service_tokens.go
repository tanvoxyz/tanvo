package rpc

import (
	"context"

	"connectrpc.com/connect/v2"

	"github.com/tanvoxyz/tanvo/libs/auth"
	"github.com/tanvoxyz/tanvo/libs/core/permission"
	accessv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1/accessv1connect"
)

// ServiceTokens serves tanvo.access.v1.ServiceTokenService: the MCP
// tokens of the MCP server and the billing assistant.
type ServiceTokens struct {
	accessv1connect.UnimplementedServiceTokenServiceHandler

	tokens *auth.ServiceTokens
}

var _ accessv1connect.ServiceTokenServiceHandler = (*ServiceTokens)(nil)

// NewServiceTokens returns the service over tokens; nil tokens leaves
// the MCP tokens unconfigured.
func NewServiceTokens(tokens *auth.ServiceTokens) *ServiceTokens {
	return &ServiceTokens{tokens: tokens}
}

// CreateMcpToken implements ServiceTokenService.CreateMcpToken: a token
// acting as the calling member, read-only unless allow_writes, valid for
// ttl (one day by default). Without service token keys
// (TANVO_SERVICE_TOKEN_KEYS) it fails with FailedPrecondition; a token
// cannot issue another.
func (s *ServiceTokens) CreateMcpToken(ctx context.Context, req *accessv1.CreateMcpTokenRequest) (*accessv1.CreateMcpTokenResponse, error) {
	if s.tokens == nil {
		return nil, newError(connect.CodeFailedPrecondition, ReasonNotConfigured, "MCP tokens are not configured")
	}
	p, ok := Principal(ctx)
	if !ok {
		return nil, Error(ctx, auth.ErrUnauthenticated)
	}
	subject, err := p.ServiceSubject()
	if err != nil {
		return nil, Error(ctx, err)
	}
	ttl := auth.DefaultMCPTokenTTL
	if req.HasTtl() {
		ttl = req.GetTtl().AsDuration()
	}
	perms := []permission.Permission{auth.MCPRead}
	if req.GetAllowWrites() {
		perms = append(perms, auth.MCPWrite)
	}
	tok, claims, err := s.tokens.IssueFor(auth.ServiceTokenAudienceMCP, p.OrganizationID, subject, perms, ttl)
	if err != nil {
		return nil, Error(ctx, err)
	}
	return accessv1.CreateMcpTokenResponse_builder{
		Token: new(tok), ExpiresAt: Timestamp(claims.ExpiresAt), AllowWrites: new(req.GetAllowWrites()),
	}.Build(), nil
}
