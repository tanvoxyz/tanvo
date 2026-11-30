// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package fakecore serves a stand-in for the core's PlanService and
// CustomerService in tests: it lists one plan to the bearer of its token,
// refuses others, and records the customers created.
package fakecore

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	catalogv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/catalog/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/catalog/v1/catalogv1connect"
	customerv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/customer/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/customer/v1/customerv1connect"
)

// Core is the fake core.
type Core struct {
	// URL is its base URL.
	URL string
	// Tokens are the tokens it accepts.
	Tokens []string

	mu        sync.Mutex
	customers []string
	filters   []string
}

// Start serves a fake core accepting tokens until the test ends.
func Start(t *testing.T, tokens ...string) *Core {
	t.Helper()
	c := &Core{Tokens: tokens}
	server := connect.NewServer()
	catalogv1connect.RegisterPlanServiceHandler(server, plans{c: c})
	customerv1connect.RegisterCustomerServiceHandler(server, customers{c: c})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c.URL = srv.URL
	return c
}

// Customers returns the external IDs of the customers created.
func (c *Core) Customers() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.customers...)
}

// Filters returns the filters ListPlans received.
func (c *Core) Filters() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.filters...)
}

func (c *Core) authorize(ctx context.Context) error {
	info, ok := connect.CallInfoForServerContext(ctx)
	if ok {
		tok, bearer := strings.CutPrefix(info.RequestHeader().Get("Authorization"), "Bearer ")
		if bearer && slices.Contains(c.Tokens, tok) {
			return nil
		}
	}
	return connect.NewError(connect.CodeUnauthenticated, "invalid token")
}

type plans struct {
	catalogv1connect.UnimplementedPlanServiceHandler
	c *Core
}

func (p plans) ListPlans(ctx context.Context, req *catalogv1.ListPlansRequest) (*catalogv1.ListPlansResponse, error) {
	if err := p.c.authorize(ctx); err != nil {
		return nil, err
	}
	p.c.mu.Lock()
	p.c.filters = append(p.c.filters, req.GetFilter())
	p.c.mu.Unlock()
	var plan catalogv1.Plan
	plan.SetId("pln_1")
	plan.SetCode("starter")
	plan.SetName("Starter")
	var res catalogv1.ListPlansResponse
	res.SetPlans([]*catalogv1.Plan{&plan})
	return &res, nil
}

type customers struct {
	customerv1connect.UnimplementedCustomerServiceHandler
	c *Core
}

func (s customers) CreateCustomer(ctx context.Context, req *customerv1.CreateCustomerRequest) (*customerv1.CreateCustomerResponse, error) {
	if err := s.c.authorize(ctx); err != nil {
		return nil, err
	}
	if req.GetCustomer().GetExternalId() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "customer.external_id is required")
	}
	s.c.mu.Lock()
	s.c.customers = append(s.c.customers, req.GetCustomer().GetExternalId())
	s.c.mu.Unlock()
	var res customerv1.CreateCustomerResponse
	res.SetCustomer(req.GetCustomer())
	return &res, nil
}
