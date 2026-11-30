package contracts_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/billing/contracts"
	"github.com/tanvoxyz/tanvo/libs/billing/products"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/auditlog"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// contractWebhooks returns the contract and contract rate card webhooks
// sent, in order.
func contractWebhooks(f *fixture) []webhook.EventType {
	return slices.DeleteFunc(f.h.Webhooks(), func(t webhook.EventType) bool {
		return !strings.HasPrefix(string(t), "contract")
	})
}

// A contract and its rate cards log and send their lifecycle events; a
// change of a card's phases is an update of the card, logged with them.
//
// source: spec/services/contracts/create_service_spec.rb:51-55,
// activate_service_spec.rb:20-23, terminate_service_spec.rb,
// update_service_spec.rb, spec/services/contract_rate_cards/create_service_spec.rb,
// update_service_spec.rb, destroy_service_spec.rb,
// spec/services/rate_phases/create_service_spec.rb
func TestContractEvents(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.h.LogActivities(auditlog.Actor{})
	ctx, org := t.Context(), f.h.OrgID()
	f.card(t, "seats", billingtest.USD, func(in *products.RateCardInput) { in.Rates = nil })
	v := f.mustCreate(t, startingIn(48*time.Hour))
	id, ext := v.Contract.ID.UUID(), f.cust.ExternalID
	units := money.NewFromInt(10)
	cv, err := f.svc.CreateCard(ctx, org, "contract-1", contracts.CardInput{RateCardCode: "seats", Units: &units})
	if err != nil {
		t.Fatalf("CreateCard() error = %v", err)
	}
	cid := cv.Card.ID.UUID()
	more := money.NewFromInt(12)
	if _, err := f.svc.UpdateCard(ctx, org, "contract-1", "seats", contracts.CardUpdate{Units: core.Some(&more)}); err != nil {
		t.Fatalf("UpdateCard() error = %v", err)
	}
	one := 1
	if _, err := f.svc.CreatePhase(ctx, org, "contract-1", "seats", products.PhaseInput{Code: "intro", Position: &one, BillingIntervalCycleCount: &one}); err != nil {
		t.Fatalf("CreatePhase() error = %v", err)
	}
	if _, err := f.svc.DeleteCard(ctx, org, "contract-1", "seats"); err != nil {
		t.Fatalf("DeleteCard() error = %v", err)
	}
	name := "Renamed"
	if _, err := f.svc.Update(ctx, org, "contract-1", contracts.UpdateInput{Name: core.Some(&name)}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	f.h.Clock.Advance(72 * time.Hour)
	if ok, err := f.svc.Activate(ctx, org, v.Contract.ID); err != nil || !ok {
		t.Fatalf("Activate() = %v, %v, want = true, nil", ok, err)
	}
	if _, err := f.svc.Terminate(ctx, org, "contract-1"); err != nil {
		t.Fatalf("Terminate() error = %v", err)
	}
	contract := func(a auditlog.ActivityType, changes ...string) billingtest.ActivityWant {
		return billingtest.ActivityWant{Type: a, ResourceType: auditlog.ResourceContract, ResourceID: id, ExternalCustomerID: ext, Changes: changes}
	}
	card := func(a auditlog.ActivityType, changes ...string) billingtest.ActivityWant {
		return billingtest.ActivityWant{Type: a, ResourceType: auditlog.ResourceContractRateCard, ResourceID: cid, ExternalCustomerID: ext, Changes: changes}
	}
	f.h.WantActivities(
		contract(auditlog.ActivityContractCreated),
		card(auditlog.ActivityContractRateCardCreated),
		card(auditlog.ActivityContractRateCardUpdated, "units"),
		card(auditlog.ActivityContractRateCardUpdated, "phases"),
		card(auditlog.ActivityContractRateCardDeleted),
		contract(auditlog.ActivityContractUpdated, "name"),
		contract(auditlog.ActivityContractStarted),
		contract(auditlog.ActivityContractTerminated),
	)
	got, want := contractWebhooks(f), []webhook.EventType{
		webhook.EventTypeContractCreated, webhook.EventTypeContractRateCardCreated,
		webhook.EventTypeContractRateCardUpdated, webhook.EventTypeContractRateCardUpdated,
		webhook.EventTypeContractRateCardDeleted, webhook.EventTypeContractUpdated,
		webhook.EventTypeContractStarted, webhook.EventTypeContractTerminated,
	}
	if !slices.Equal(got, want) {
		t.Errorf("webhooks: got = %v, want = %v", got, want)
	}
}

// A contract created active also starts, and terminating a pending one
// cancels it; the payload carries the customer's external ID.
//
// source: spec/services/contracts/create_service_spec.rb:51-55,
// terminate_service_spec.rb:35
func TestContractStartAndCancelEvents(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		opts []func(*contracts.CreateInput)
		want []webhook.EventType
	}{
		{"active", nil, []webhook.EventType{webhook.EventTypeContractCreated, webhook.EventTypeContractStarted, webhook.EventTypeContractTerminated}},
		{"pending", []func(*contracts.CreateInput){startingIn(24 * time.Hour)}, []webhook.EventType{webhook.EventTypeContractCreated, webhook.EventTypeContractCanceled}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.mustCreate(t, tt.opts...)
			if _, err := f.svc.Terminate(t.Context(), f.h.OrgID(), "contract-1"); err != nil {
				t.Fatalf("Terminate() error = %v", err)
			}
			if got := contractWebhooks(f); !slices.Equal(got, tt.want) {
				t.Errorf("webhooks: got = %v, want = %v", got, tt.want)
			}
			evs := f.h.Emitted.Events()
			var payload map[string]any
			if err := json.Unmarshal(evs[len(evs)-1].Payload, &payload); err != nil {
				t.Fatalf("decode payload: %v", err)
			}
			if payload["ExternalCustomerID"] != f.cust.ExternalID || payload["ExternalID"] != "contract-1" {
				t.Errorf("payload = %v, want customer %s, contract-1", payload, f.cust.ExternalID)
			}
		})
	}
}
