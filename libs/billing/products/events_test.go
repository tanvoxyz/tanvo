package products_test

import (
	"encoding/json"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/products"
	"github.com/tanvoxyz/tanvo/libs/billing/refs"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/auditlog"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// payloadOf returns the payload of the last webhook of type t.
func payloadOf(t *testing.T, f *fixture, typ webhook.EventType) map[string]any {
	t.Helper()
	evs := f.h.Emitted.Events()
	for i := len(evs) - 1; i >= 0; i-- {
		if evs[i].Type != typ {
			continue
		}
		var out map[string]any
		if err := json.Unmarshal(evs[i].Payload, &out); err != nil {
			t.Fatalf("decode %s payload: %v", typ, err)
		}
		return out
	}
	t.Fatalf("webhook %s: got = none, want = one", typ)
	return nil
}

// A plan rate card logs and sends its own events, and a change of its
// phases is an update of it, logged with its phases.
//
// source: spec/services/plan_rate_cards/create_service_spec.rb, update_service_spec.rb,
// destroy_service_spec.rb, spec/services/rate_phases/create_service_spec.rb,
// update_service_spec.rb, destroy_service_spec.rb
func TestPlanRateCardEvents(t *testing.T) {
	t.Parallel()
	f := newLoggedFixture(t)
	ctx, org := t.Context(), f.h.OrgID()
	c := f.card(t, "api-usd")
	mark := len(f.h.Webhooks())
	plan := f.attach(t, c)
	pref, cref := refs.ByID(plan.ID), refs.ByCode(c.Code)
	units := money.MustParse("2")
	if _, err := f.s.UpdatePlanRateCard(ctx, org, pref, cref, products.PlanRateCardUpdate{Units: core.Some(&units)}); err != nil {
		t.Fatalf("UpdatePlanRateCard() error = %v", err)
	}
	intro, err := f.s.CreatePhase(ctx, org, pref, cref, products.PhaseInput{Code: "intro", Position: ptr(1), BillingIntervalCycleCount: ptr(1)})
	if err != nil {
		t.Fatalf("CreatePhase() error = %v", err)
	}
	if _, err := f.s.UpdatePhase(ctx, org, pref, cref, refs.ByID(intro.ID), products.PhaseUpdate{Name: core.Some(ptr("Intro"))}); err != nil {
		t.Fatalf("UpdatePhase() error = %v", err)
	}
	if _, err := f.s.DeletePhase(ctx, org, pref, cref, refs.ByID(intro.ID)); err != nil {
		t.Fatalf("DeletePhase() error = %v", err)
	}
	p, err := f.s.DeletePlanRateCard(ctx, org, pref, cref)
	if err != nil {
		t.Fatalf("DeletePlanRateCard() error = %v", err)
	}
	id := p.ID.UUID()
	f.h.WantActivities(
		logged(auditlog.ActivityRateCardCreated, auditlog.ResourceRateCard, c.ID.UUID()),
		logged(auditlog.ActivityPlanRateCardCreated, auditlog.ResourcePlanRateCard, id),
		logged(auditlog.ActivityPlanRateCardUpdated, auditlog.ResourcePlanRateCard, id, "units"),
		logged(auditlog.ActivityPlanRateCardUpdated, auditlog.ResourcePlanRateCard, id, "phases"),
		logged(auditlog.ActivityPlanRateCardUpdated, auditlog.ResourcePlanRateCard, id, "phases"),
		logged(auditlog.ActivityPlanRateCardUpdated, auditlog.ResourcePlanRateCard, id, "phases"),
		logged(auditlog.ActivityPlanRateCardDeleted, auditlog.ResourcePlanRateCard, id),
	)
	wantWebhooks(t, webhooksSince(f, mark),
		webhook.EventTypePlanRateCardCreated, webhook.EventTypePlanRateCardUpdated,
		webhook.EventTypePlanRateCardUpdated, webhook.EventTypePlanRateCardUpdated, webhook.EventTypePlanRateCardUpdated,
		webhook.EventTypePlanRateCardDeleted)
	got := payloadOf(t, f, webhook.EventTypePlanRateCardDeleted)
	if got["PlanCode"] != plan.Code || got["RateCardCode"] != c.Code || got["DeletedAt"] == nil {
		t.Errorf("plan_rate_card.deleted payload = %v, want plan %s, card %s, deleted", got, plan.Code, c.Code)
	}
	if _, ok := got["Phases"]; ok {
		t.Errorf("plan_rate_card.deleted payload phases: got = %v, want = none", got["Phases"])
	}
}

// The payloads carry their parents' codes; a rate card's carries its
// active rate, rates and taxes, a deleted filter's no values.
//
// source: spec/serializers/v2/product_filter_serializer_spec.rb, rate_card_serializer_spec.rb,
// rate_card_rate_serializer_spec.rb, product_serializer_spec.rb
func TestWebhookPayloads(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx, org := t.Context(), f.h.OrgID()
	pf := f.filter(t, "us", "us")
	c := f.card(t, "api-usd", func(in *products.RateCardInput) {
		in.Rates = []products.RateInput{standard(t, "first", now)}
	})
	if _, err := f.s.CreateRate(ctx, org, refs.ByID(c.ID), standard(t, "next", now.AddDate(0, 0, 2))); err != nil {
		t.Fatalf("CreateRate() error = %v", err)
	}
	if _, err := f.s.DeleteFilter(ctx, org, f.product.ID, pf.ID); err != nil {
		t.Fatalf("DeleteFilter() error = %v", err)
	}
	created := payloadOf(t, f, webhook.EventTypeRateCardCreated)
	tests := []struct {
		name string
		got  any
		want any
	}{
		{"product category code", payloadOf(t, f, webhook.EventTypeProductCreated)["ProductCategoryCode"], "compute"},
		{"product metric code", payloadOf(t, f, webhook.EventTypeProductCreated)["BillableMetricCode"], "api_calls"},
		{"filter product code", payloadOf(t, f, webhook.EventTypeProductFilterCreated)["ProductCode"], "api"},
		{"filter category code", payloadOf(t, f, webhook.EventTypeProductFilterCreated)["ProductCategoryCode"], "compute"},
		{"filter values", len(payloadOf(t, f, webhook.EventTypeProductFilterCreated)["Values"].([]any)), 1},
		{"deleted filter values", len(payloadOf(t, f, webhook.EventTypeProductFilterDeleted)["Values"].([]any)), 0},
		{"card product code", created["ProductCode"], "api"},
		{"card rates", len(created["Rates"].([]any)), 1},
		{"card active rate", created["ActiveRate"].(map[string]any)["Code"], "first"},
		{"card taxes", len(created["Taxes"].([]any)), 0},
		{"rate card code", payloadOf(t, f, webhook.EventTypeRateCardRateCreated)["RateCardCode"], "api-usd"},
		{"rate status", payloadOf(t, f, webhook.EventTypeRateCardRateCreated)["Status"], "pending"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s: got = %v, want = %v", tt.name, tt.got, tt.want)
		}
	}
}
