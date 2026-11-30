package addons_test

import (
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/addons"
	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/auditlog"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// The activity log of add-ons is a Tanvo addition: lago-api logs none.
func TestActivityLogs(t *testing.T) {
	h := billingtest.New(t, now)
	h.LogActivities(auditlog.Actor{Source: auditlog.ActivitySourceAPI})
	s, err := addons.New(h.Deps)
	if err != nil {
		t.Fatalf("New() error got = %v, want = nil", err)
	}
	a, err := s.Create(h.Ctx, h.OrgID(), addons.CreateInput{Code: "setup", Name: "Setup", Amount: 1000, Currency: money.MustCurrency("USD")})
	if err != nil {
		t.Fatalf("Create() error got = %v, want = nil", err)
	}
	if _, err := s.Update(h.Ctx, h.OrgID(), a.ID, addons.UpdateInput{Name: core.Some("Onboarding"), Amount: core.Some(int64(2000))}); err != nil {
		t.Fatalf("Update() error got = %v, want = nil", err)
	}
	if _, err := s.Delete(h.Ctx, h.OrgID(), a.ID); err != nil {
		t.Fatalf("Delete() error got = %v, want = nil", err)
	}
	id := a.ID.UUID()
	h.WantActivities(
		billingtest.ActivityWant{Type: auditlog.ActivityAddOnCreated, ResourceType: auditlog.ResourceAddOn, ResourceID: id},
		billingtest.ActivityWant{Type: auditlog.ActivityAddOnUpdated, ResourceType: auditlog.ResourceAddOn, ResourceID: id, Changes: []string{"amount", "name"}},
		billingtest.ActivityWant{Type: auditlog.ActivityAddOnDeleted, ResourceType: auditlog.ResourceAddOn, ResourceID: id},
	)
}
