// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package controlplane serves Tanvo Cloud's control plane (cloud §3, §5,
// §6): the directory and its change feed to the regional routers, the
// global claims to the cells and to identity, and to signed-in members
// the organizations they belong to and the creation of new ones, which it
// places in a cell of the region they choose.
package controlplane

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"buf.build/go/protovalidate"
	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"

	"github.com/tanvoxyz/tanvo/ee/cloud/directory"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
	"github.com/tanvoxyz/tanvo/ee/cloud/tokens"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1/cloudv1connect"
)

// errorDomain is the domain of the ErrorInfo details, the core's.
const errorDomain = "tanvo.xyz"

// The reasons of the ErrorInfo details.
const (
	// ReasonClaimConflict refuses a key another owner holds.
	ReasonClaimConflict = "claim_conflict"
	// ReasonNoCapacity refuses an organization no open cell of its region
	// has room for.
	ReasonNoCapacity = "no_capacity"
	// ReasonUnknownRegion refuses a region the registry does not hold.
	ReasonUnknownRegion = "unknown_region"
)

// maxReadBytes bounds request bodies.
const maxReadBytes = 1 << 20

// defaultPollInterval is how often a waiting ListChanges looks again.
const defaultPollInterval = 250 * time.Millisecond

// Config configures the [Server].
type Config struct {
	// Registry holds the regions and cells.
	Registry *registry.Registry
	// Store is the directory.
	Store *directory.Store
	// Callers authenticates the routers, cells and operators.
	Callers *tokens.Static
	// Members verifies identity's access tokens; nil refuses
	// AccountService.
	Members *tokens.AccessVerifier
	// Cells reaches the cells' CellAdminService.
	Cells Cells
	// Loads holds the cells' measured loads.
	Loads *Loads
	// Profiles reads a member's profile from identity.
	Profiles Profiles
	// Billing is the billing organization; nil when Tanvo Cloud bills
	// nothing, and the console shows no Plan and billing page.
	Billing Billing
	// Log logs the server's faults; nil discards.
	Log *slog.Logger
	// PollInterval is how often a waiting ListChanges looks again; 250ms
	// when zero.
	PollInterval time.Duration
}

// Server serves the control plane's services.
type Server struct {
	cfg Config
}

// New returns the server of cfg.
func New(cfg Config) *Server {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = defaultPollInterval
	}
	return &Server{cfg: cfg}
}

// Handler returns the HTTP handler of the services, over the Connect,
// gRPC and gRPC-Web protocols, with /healthz; interceptors run first,
// outermost first.
func (s *Server) Handler(interceptors ...connect.ServerInterceptor) (http.Handler, error) {
	v, err := protovalidate.New()
	if err != nil {
		return nil, fmt.Errorf("controlplane: validator: %w", err)
	}
	server := connect.NewServer(append(interceptors, recoverer(s.cfg.Log), s.auth(), validate(v))...)
	cloudv1connect.RegisterDirectoryServiceHandler(server, &directoryService{s: s})
	cloudv1connect.RegisterClaimsServiceHandler(server, &claimsService{s: s})
	cloudv1connect.RegisterAccountServiceHandler(server, &accountService{s: s})
	mux := http.NewServeMux()
	json := connectproto.NewJSONCodec()
	json.MarshalOptions.UseProtoNames = true
	connecthttp.Mount(mux, server,
		connecthttp.WithCodecs(connectproto.NewBinaryCodec(), json),
		connecthttp.WithReadMaxBytes(maxReadBytes))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	return mux, nil
}

// withReason returns a Connect error of code with an ErrorInfo of reason
// and metadata md (key, value pairs).
func withReason(code connect.Code, reason, msg string, md ...string) *connect.Error {
	e := connect.NewError(code, msg)
	info := &errdetails.ErrorInfo{Reason: reason, Domain: errorDomain}
	if len(md) > 0 {
		info.Metadata = map[string]string{}
		for i := 0; i+1 < len(md); i += 2 {
			info.Metadata[md[i]] = md[i+1]
		}
	}
	if d, err := connectproto.NewErrorDetail(info); err == nil {
		e = e.WithDetail(d)
	}
	return e
}

// internal logs err and returns an Internal error.
func (s *Server) internal(ctx context.Context, err error) error {
	s.cfg.Log.ErrorContext(ctx, "controlplane: rpc failed", "error", err)
	return connect.NewError(connect.CodeInternal, "internal error")
}

func recoverer(log *slog.Logger) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) (err error) {
			defer func() {
				if p := recover(); p != nil {
					log.ErrorContext(ctx, "controlplane: panic", "procedure", spec.Procedure, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
					err = connect.NewError(connect.CodeInternal, "internal error")
				}
			}()
			return next(ctx, spec, stream)
		}
	}
}

type memberCtx struct{}

// member is a signed-in member and their token.
type member struct {
	tokens.Member
	token string
}

func memberOf(ctx context.Context) member {
	m, _ := ctx.Value(memberCtx{}).(member)
	return m
}

// auth authenticates each RPC: AccountService with a member's access
// token, the other services with an internal caller's static token whose
// role the service allows.
func (s *Server) auth() connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			info, _ := connect.CallInfoForServerContext(ctx)
			token, ok := bearer(info)
			if !ok {
				return connect.NewError(connect.CodeUnauthenticated, "missing credential: send Authorization: Bearer <token>")
			}
			service, method := splitProcedure(spec.Procedure)
			if service == cloudv1connect.AccountServiceName {
				if s.cfg.Members == nil {
					return connect.NewError(connect.CodeUnimplemented, "this control plane serves no members")
				}
				m, err := s.cfg.Members.Verify(token)
				if err != nil {
					return connect.NewError(connect.CodeUnauthenticated, "invalid access token")
				}
				return next(context.WithValue(ctx, memberCtx{}, member{Member: m, token: token}), spec, stream)
			}
			c, ok := s.cfg.Callers.Lookup(token)
			if !ok {
				return connect.NewError(connect.CodeUnauthenticated, "invalid token")
			}
			if !allowed(c, service, method) {
				return connect.NewError(connect.CodePermissionDenied, fmt.Sprintf("a %s may not call %s", c.Role, spec.Procedure))
			}
			return next(ctx, spec, stream)
		}
	}
}

// allowed reports whether c may call the method of service: routers read
// the directory, cells make claims and look up organizations, operators
// do both.
func allowed(c tokens.Caller, service, method string) bool {
	switch service {
	case cloudv1connect.DirectoryServiceName:
		return c.Allows(tokens.RoleRouter) || (method == "LookupOrganization" && c.Allows(tokens.RoleCell))
	case cloudv1connect.ClaimsServiceName:
		return c.Allows(tokens.RoleCell)
	}
	return false
}

func bearer(info *connect.CallInfo) (string, bool) {
	if info == nil {
		return "", false
	}
	scheme, token, ok := strings.Cut(strings.TrimSpace(info.RequestHeader().Get("Authorization")), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}

func splitProcedure(p string) (service, method string) {
	p = strings.TrimPrefix(p, "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i], p[i+1:]
	}
	return p, ""
}

// validate checks every request with protovalidate.
func validate(v protovalidate.Validator) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			return next(ctx, spec, &validatingStream{ServerStream: stream, v: v})
		}
	}
}

type validatingStream struct {
	connect.ServerStream
	v protovalidate.Validator
}

func (s *validatingStream) Receive(msg any) error {
	if err := s.ServerStream.Receive(msg); err != nil {
		return err
	}
	m, ok := msg.(proto.Message)
	if !ok {
		return nil
	}
	if err := s.v.Validate(m); err != nil {
		var ve *protovalidate.ValidationError
		if !errors.As(err, &ve) {
			return connect.NewError(connect.CodeInternal, "request validation failed")
		}
		return connect.NewError(connect.CodeInvalidArgument, ve.Error())
	}
	return nil
}
