package addons_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/addons"
	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/billing/refs"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
)

// Creating, updating and deleting an add-on each send one webhook whose
// object is the add-on with its taxes; a failed change sends none.
func TestWebhooks(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		do   func(t *testing.T, h *billingtest.Harness, s *addons.Service) (core.AddOnID, error)
		want []webhook.EventType
	}{
		// source: spec/services/add_ons/create_service_spec.rb:51
		// source: spec/services/webhooks/add_ons/created_service_spec.rb:26
		{name: "created", do: func(t *testing.T, h *billingtest.Harness, s *addons.Service) (core.AddOnID, error) {
			h.Tax("vat", "20")
			a, err := s.Create(t.Context(), h.OrgID(), addons.CreateInput{Code: "setup_fee", Name: "Setup fee", Amount: 12000, Currency: billingtest.USD, Taxes: []refs.Ref{refs.ByCode("vat")}})
			if err != nil {
				return core.AddOnID{}, err
			}
			return a.ID, nil
		}, want: []webhook.EventType{webhook.EventTypeAddOnCreated}},
		// source: spec/services/add_ons/update_service_spec.rb:46
		// source: spec/services/webhooks/add_ons/updated_service_spec.rb:26
		{name: "updated", do: func(t *testing.T, h *billingtest.Harness, s *addons.Service) (core.AddOnID, error) {
			a := h.AddOn(500)
			_, err := s.Update(t.Context(), h.OrgID(), a.ID, addons.UpdateInput{Name: core.Some("renamed")})
			return a.ID, err
		}, want: []webhook.EventType{webhook.EventTypeAddOnUpdated}},
		// source: spec/services/add_ons/destroy_service_spec.rb:20
		// source: spec/services/webhooks/add_ons/deleted_service_spec.rb:26
		{name: "deleted", do: func(t *testing.T, h *billingtest.Harness, s *addons.Service) (core.AddOnID, error) {
			a := h.AddOn(500)
			_, err := s.Delete(t.Context(), h.OrgID(), a.ID)
			return a.ID, err
		}, want: []webhook.EventType{webhook.EventTypeAddOnDeleted}},
		// source: tanvo
		{name: "invalid update", do: func(t *testing.T, h *billingtest.Harness, s *addons.Service) (core.AddOnID, error) {
			a := h.AddOn(500)
			_, _ = s.Update(t.Context(), h.OrgID(), a.ID, addons.UpdateInput{Amount: core.Some(int64(-1))})
			return core.AddOnID{}, nil
		}, want: []webhook.EventType{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h, s := setup(t)
			id, err := tt.do(t, h, s)
			if err != nil {
				t.Fatal(err)
			}
			if got := h.Webhooks(); !slices.Equal(got, tt.want) {
				t.Fatalf("webhooks got = %v, want = %v", got, tt.want)
			}
			if len(tt.want) == 0 {
				return
			}
			e := h.Emitted.Events()[0]
			var payload catalog.AddOn
			if err := json.Unmarshal(e.Payload, &payload); err != nil {
				t.Fatal(err)
			}
			if e.ObjectType != addons.Resource || e.ObjectID != id.UUID() || payload.ID != id {
				t.Errorf("event got = %s %s %s, want = add_on %s", e.ObjectType, e.ObjectID, payload.ID, id)
			}
			if tt.name == "created" && len(payload.TaxIDs) != 1 {
				t.Errorf("taxes got = %v, want = [vat]", payload.TaxIDs)
			}
		})
	}
}
