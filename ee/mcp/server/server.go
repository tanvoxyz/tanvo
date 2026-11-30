// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package server serves the tools of the catalog over the Model Context
// Protocol, on Streamable HTTP and on stdio. Each call goes to the core
// with the caller's MCP token, so the core authorizes it as it would the
// member's own request; the tools that write are listed only when the
// token allows writes.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/tanvoxyz/tanvo/ee/mcp/catalog"
	"github.com/tanvoxyz/tanvo/ee/mcp/core"
	"github.com/tanvoxyz/tanvo/ee/servicetoken"
)

// The permissions of an MCP token.
const (
	// PermissionRead lets the token call the RPCs without side effects.
	PermissionRead = "mcp:read"
	// PermissionWrite also lets it call the others.
	PermissionWrite = "mcp:write"
)

// scope is the instrumentation scope of the server's telemetry.
const scope = "github.com/tanvoxyz/tanvo/ee/mcp/server"

// organizationKey is the span and log attribute of the organization, as
// the core names it.
const organizationKey = "tanvo.organization_id"

// instructions tell the model how to use the tools.
const instructions = `Tools of the Tanvo billing API, acting as the member who issued the token, with that member's permissions.
Arguments and results use the protobuf JSON mapping with snake_case field names: decimals and 64-bit integers are strings, times are RFC 3339, enums are their names.
List tools page with page_size and page_token, and filter with an AIP-160 filter where the description lists the fields.
References accept an ID or, where noted, code:<code> or external_id:<id>.`

// Caller calls an RPC of the core with JSON arguments as the bearer of
// an MCP token; [core.Client] implements it.
type Caller interface {
	Call(ctx context.Context, md protoreflect.MethodDescriptor, token string, args []byte) ([]byte, error)
}

// Options configure a [Server].
type Options struct {
	// Catalog is the tools offered.
	Catalog *catalog.Catalog
	// Core calls the core.
	Core Caller
	// Licensed reports whether the license is valid; nil means it is.
	Licensed func() bool
	// Version is the server's version, reported to clients.
	Version string
	// Log is the logger; nil discards.
	Log *slog.Logger
	// Tracer and Meter are the telemetry providers; nil means none.
	Tracer trace.TracerProvider
	Meter  metric.MeterProvider
}

// Server serves the tools.
type Server struct {
	opts     Options
	tracer   trace.Tracer
	duration metric.Float64Histogram
}

// New returns the server of opts.
func New(opts Options) (*Server, error) {
	if opts.Catalog == nil || opts.Core == nil {
		return nil, errors.New("server: a catalog and a core are required")
	}
	if opts.Log == nil {
		opts.Log = slog.New(slog.DiscardHandler)
	}
	s := &Server{opts: opts}
	if opts.Tracer != nil {
		s.tracer = opts.Tracer.Tracer(scope)
	}
	if opts.Meter != nil {
		var err error
		s.duration, err = opts.Meter.Meter(scope).Float64Histogram("mcp.server.operation.duration",
			metric.WithUnit("s"), metric.WithDescription("Duration of the tool calls served."),
			metric.WithExplicitBucketBoundaries(0.01, 0.02, 0.05, 0.1, 0.2, 0.5, 1, 2, 5, 10, 30, 60, 120, 300))
		if err != nil {
			return nil, fmt.Errorf("server: telemetry: %w", err)
		}
	}
	return s, nil
}

// credential is the token of a call and its claims.
type credential struct {
	token  string
	claims servicetoken.Claims
}

// credentialOf returns the credential of a call.
type credentialOf func(*mcp.CallToolRequest) (credential, bool)

// mcpServer returns an MCP server of the tools the caller may call: the
// reads, and the writes when writes is set.
func (s *Server) mcpServer(writes bool, cred credentialOf) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "tanvo", Title: "Tanvo", Version: s.opts.Version},
		&mcp.ServerOptions{Instructions: instructions, Logger: s.opts.Log})
	for _, t := range s.opts.Catalog.Tools() {
		if !t.ReadOnly && !writes {
			continue
		}
		srv.AddTool(&mcp.Tool{
			Name:        t.Name,
			Title:       t.Title,
			Description: t.Description,
			InputSchema: t.InputSchema,
			Annotations: &mcp.ToolAnnotations{
				Title:           t.Title,
				ReadOnlyHint:    t.ReadOnly,
				DestructiveHint: new(t.Destructive),
				IdempotentHint:  t.Idempotent,
				OpenWorldHint:   new(false),
			},
		}, s.handler(t, cred))
	}
	return srv
}

// handler returns the handler of t's calls.
func (s *Server) handler(t *catalog.Tool, credOf credentialOf) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		cred, ok := credOf(req)
		if !ok {
			return nil, errors.New("unauthenticated")
		}
		start := time.Now()
		if s.tracer != nil {
			var span trace.Span
			ctx, span = s.tracer.Start(ctx, "tools/call "+t.Name, trace.WithSpanKind(trace.SpanKindServer),
				trace.WithAttributes(
					attribute.String("mcp.method.name", "tools/call"),
					attribute.String("gen_ai.tool.name", t.Name),
					attribute.String("gen_ai.operation.name", "execute_tool"),
					attribute.String(organizationKey, cred.claims.OrganizationID),
				))
			defer span.End()
		}
		res, errType := s.call(ctx, t, cred, req.Params.Arguments)
		if errType != "" {
			span := trace.SpanFromContext(ctx)
			span.SetAttributes(attribute.String("error.type", errType))
			span.SetStatus(codes.Error, errType)
		}
		if s.duration != nil {
			attrs := []attribute.KeyValue{
				attribute.String("mcp.method.name", "tools/call"),
				attribute.String("gen_ai.tool.name", t.Name),
			}
			if errType != "" {
				attrs = append(attrs, attribute.String("error.type", errType))
			}
			s.duration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(attrs...))
		}
		return res, nil
	}
}

// call calls t and returns its result, and the type of its error if it
// failed. A failure is a result with IsError set, so that the model reads
// why and may correct its arguments.
func (s *Server) call(ctx context.Context, t *catalog.Tool, cred credential, args json.RawMessage) (*mcp.CallToolResult, string) {
	if s.opts.Licensed != nil && !s.opts.Licensed() {
		return failure("The Tanvo MCP server's license is not valid; ask an administrator to renew it."), "license"
	}
	if !t.ReadOnly && !cred.claims.Has(PermissionWrite) {
		return failure("This MCP token is read-only; issue one that allows writes to call " + t.Name + "."), "read_only_token"
	}
	out, err := s.opts.Core.Call(ctx, t.Method, cred.token, args)
	if err == nil {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(out)}}}, ""
	}
	if errors.Is(err, core.ErrArguments) {
		return failure(strings.TrimPrefix(err.Error(), "core: ") + ". Check the tool's input schema."), "invalid_arguments"
	}
	var cerr *connect.Error
	if errors.As(err, &cerr) {
		code := cerr.Code()
		if code == connect.CodeInternal || code == connect.CodeUnknown || code == connect.CodeUnavailable {
			s.opts.Log.ErrorContext(ctx, "tool call failed", "tool", t.Name, "code", code.String(), "error", err,
				organizationKey, cred.claims.OrganizationID)
		}
		return failure(fmt.Sprintf("%s: %s", code, cerr.Message())), code.String()
	}
	s.opts.Log.ErrorContext(ctx, "tool call failed", "tool", t.Name, "error", err, organizationKey, cred.claims.OrganizationID)
	return failure("The call to Tanvo failed; try again later."), "transport"
}

func failure(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: msg}}}
}

// tokenKey is the key of the token in the TokenInfo of an HTTP request.
const tokenKey = "tanvo.token"

// claimsKey is the key of the claims in the TokenInfo of an HTTP request.
const claimsKey = "tanvo.claims"

// HTTPHandler returns the Streamable HTTP handler: it verifies each
// request's bearer token with v and serves the tools its claims allow.
// It is stateless, so that any replica answers any request.
func (s *Server) HTTPHandler(v *servicetoken.Verifier) http.Handler {
	credOf := func(req *mcp.CallToolRequest) (credential, bool) {
		if req.Extra == nil || req.Extra.TokenInfo == nil {
			return credential{}, false
		}
		tok, _ := req.Extra.TokenInfo.Extra[tokenKey].(string)
		claims, ok := req.Extra.TokenInfo.Extra[claimsKey].(servicetoken.Claims)
		return credential{token: tok, claims: claims}, ok && tok != ""
	}
	read, write := s.mcpServer(false, credOf), s.mcpServer(true, credOf)
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		info := auth.TokenInfoFromContext(r.Context())
		if info == nil {
			return nil
		}
		if claims, _ := info.Extra[claimsKey].(servicetoken.Claims); claims.Has(PermissionWrite) {
			return write
		}
		return read
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, Logger: s.opts.Log})
	verify := func(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		claims, err := v.Verify(token)
		if err != nil || !claims.Has(PermissionRead) {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{
			Scopes:     claims.Permissions,
			Expiration: claims.ExpiresAt,
			UserID:     claims.OrganizationID + "/" + claims.Subject,
			Extra:      map[string]any{tokenKey: token, claimsKey: claims},
		}, nil
	}
	authed := auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{})(handler)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.opts.Licensed != nil && !s.opts.Licensed() {
			http.Error(w, "the Tanvo MCP server's license is not valid", http.StatusServiceUnavailable)
			return
		}
		authed.ServeHTTP(w, r)
	})
}

// Run serves the tools to one client over t, such as stdio, as the
// bearer of token, whose claims are claims.
func (s *Server) Run(ctx context.Context, t mcp.Transport, token string, claims servicetoken.Claims) error {
	cred := credential{token: token, claims: claims}
	srv := s.mcpServer(claims.Has(PermissionWrite), func(*mcp.CallToolRequest) (credential, bool) { return cred, true })
	if err := srv.Run(ctx, t); err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("server: %w", err)
	}
	return nil
}
