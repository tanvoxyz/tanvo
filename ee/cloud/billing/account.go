// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package billing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tanvoxyz/tanvo/ee/cloud/directory"
	catalogv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/catalog/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/catalog/v1/catalogv1connect"
	customerv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/customer/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/customer/v1/customerv1connect"
	eventv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/event/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/event/v1/eventv1connect"
	subscriptionv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/subscription/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/subscription/v1/subscriptionv1connect"
)

// PlanInfo names a plan.
type PlanInfo struct {
	// Code is the plan's code.
	Code string
	// Name is its name.
	Name string
}

// APIAccount is the billing organization reached through the public API
// of its cell with one of its API keys.
type APIAccount struct {
	customers     customerv1connect.CustomerServiceClient
	subscriptions subscriptionv1connect.SubscriptionServiceClient
	plans         catalogv1connect.PlanServiceClient
	events        eventv1connect.EventServiceClient

	mu   sync.Mutex
	byID map[string]PlanInfo // by plan ID
}

var _ Account = (*APIAccount)(nil)

// NewAPIAccount returns the account at the API url, authenticated with
// apiKey, sending with hc.
func NewAPIAccount(url, apiKey string, hc *http.Client) *APIAccount {
	next := hc.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	c := connect.NewClient(connecthttp.NewTransport(&http.Client{Timeout: hc.Timeout, Transport: bearer{key: apiKey, next: next}}, url))
	return &APIAccount{
		customers:     customerv1connect.NewCustomerServiceClient(c),
		subscriptions: subscriptionv1connect.NewSubscriptionServiceClient(c),
		plans:         catalogv1connect.NewPlanServiceClient(c),
		events:        eventv1connect.NewEventServiceClient(c),
		byID:          map[string]PlanInfo{},
	}
}

// Plan implements [Account]: the code of the subscription's plan, or of
// the plan it overrides.
func (a *APIAccount) Plan(ctx context.Context, org string) (string, error) {
	p, err := a.PlanOf(ctx, org)
	return p.Code, err
}

// PlanOf returns the plan of org's subscription, or of the plan it
// overrides, or [ErrNoSubscription].
func (a *APIAccount) PlanOf(ctx context.Context, org string) (PlanInfo, error) {
	res, err := a.subscriptions.GetSubscription(ctx, subscriptionv1.GetSubscriptionRequest_builder{SubscriptionId: new("external_id:" + org)}.Build())
	if connect.CodeOf(err) == connect.CodeNotFound {
		return PlanInfo{}, ErrNoSubscription
	}
	if err != nil {
		return PlanInfo{}, fmt.Errorf("billing: get subscription: %w", err)
	}
	id := res.GetSubscription().GetParentPlanId()
	if id == "" {
		id = res.GetSubscription().GetPlanId()
	}
	a.mu.Lock()
	p, ok := a.byID[id]
	a.mu.Unlock()
	if ok {
		return p, nil
	}
	got, err := a.plans.GetPlan(ctx, catalogv1.GetPlanRequest_builder{PlanId: &id}.Build())
	if err != nil {
		return PlanInfo{}, fmt.Errorf("billing: get plan: %w", err)
	}
	p = PlanInfo{Code: got.GetPlan().GetCode(), Name: got.GetPlan().GetName()}
	a.mu.Lock()
	a.byID[id] = p
	a.mu.Unlock()
	return p, nil
}

// PortalURL returns a link to the customer portal of org's customer.
func (a *APIAccount) PortalURL(ctx context.Context, org string) (string, error) {
	res, err := a.customers.GeneratePortalUrl(ctx, customerv1.GeneratePortalUrlRequest_builder{CustomerId: new("external_id:" + org)}.Build())
	if connect.CodeOf(err) == connect.CodeNotFound {
		return "", ErrNoSubscription
	}
	if err != nil {
		return "", fmt.Errorf("billing: generate portal url: %w", err)
	}
	return res.GetPortalUrl(), nil
}

// Subscribe implements [Account].
func (a *APIAccount) Subscribe(ctx context.Context, e directory.Entry, plan string) error {
	_, err := a.customers.CreateCustomer(ctx, customerv1.CreateCustomerRequest_builder{
		Customer: customerv1.Customer_builder{ExternalId: &e.ID, Name: &e.Name}.Build(),
	}.Build())
	if err != nil && connect.CodeOf(err) != connect.CodeAlreadyExists {
		return fmt.Errorf("billing: create customer: %w", err)
	}
	_, err = a.subscriptions.CreateSubscription(ctx, subscriptionv1.CreateSubscriptionRequest_builder{
		Subscription: subscriptionv1.Subscription_builder{
			ExternalId: &e.ID, CustomerId: new("external_id:" + e.ID), PlanId: new("code:" + plan),
		}.Build(),
	}.Build())
	if err != nil && connect.CodeOf(err) != connect.CodeAlreadyExists {
		return fmt.Errorf("billing: create subscription: %w", err)
	}
	return nil
}

// Send implements [Account].
func (a *APIAccount) Send(ctx context.Context, events []Event) error {
	in := make([]*eventv1.Event, len(events))
	for i, e := range events {
		in[i] = eventv1.Event_builder{
			TransactionId: &e.TransactionID, ExternalSubscriptionId: &e.Subscription, Code: &e.Code,
			Timestamp:  timestamppb.New(e.Timestamp),
			Properties: &structpb.Struct{Fields: map[string]*structpb.Value{"value": structpb.NewStringValue(strconv.FormatInt(e.Value, 10))}},
		}.Build()
	}
	res, err := a.events.IngestEvents(ctx, eventv1.IngestEventsRequest_builder{Events: in}.Build())
	if err != nil {
		return fmt.Errorf("billing: ingest events: %w", err)
	}
	var errs []error
	for i, r := range res.GetResults() {
		if len(r.GetErrors()) > 0 {
			errs = append(errs, fmt.Errorf("event %s: %v", events[i].TransactionID, r.GetErrors()))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("billing: ingest events: %w", errors.Join(errs...))
	}
	return nil
}

// bearer authenticates requests with an API key.
type bearer struct {
	key  string
	next http.RoundTripper
}

func (t bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.key)
	return t.next.RoundTrip(r)
}
