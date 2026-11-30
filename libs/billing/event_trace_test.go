package billing_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing"
	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/auditlog"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/event"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/period"
)

// The event trace and the event deletion API are a Tanvo addition.

type removedEvents struct{ keys []string }

func (r *removedEvents) RemoveEvent(_ context.Context, _ core.OrganizationID, sub, tx string) error {
	r.keys = append(r.keys, sub+"/"+tx)
	return nil
}

type traceFixture struct {
	*billingtest.Harness
	e       *billing.Engine
	removed *removedEvents
	sub     *subscription.Subscription
	charge  *catalog.Charge
	march   time.Time
}

func newTraceFixture(t *testing.T) *traceFixture {
	t.Helper()
	march := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	h := billingtest.New(t, march.AddDate(0, 1, 10))
	h.LogActivities(auditlog.Actor{Source: auditlog.ActivitySourceSystem})
	removed := &removedEvents{}
	e, err := billing.New(*h.Deps, billing.WithEventRemover(removed))
	if err != nil {
		t.Fatal(err)
	}
	h.Metric("calls", catalog.AggregationTypeCount, "")
	m := h.Metric("storage", catalog.AggregationTypeSum, "gb")
	h.Metric("seats", catalog.AggregationTypeSum, "seats")
	p := h.Plan(period.Monthly, 0)
	c := h.Charge(p, m, catalog.ChargeModelStandard, `{"amount": "1"}`)
	sub := h.Subscription(h.Customer(), p, billingtest.SubscribedAt(march))
	h.UpdateSubscription(sub, func(s *subscription.Subscription) { s.StartedAt = &march })
	return &traceFixture{Harness: h, e: e, removed: removed, sub: sub, charge: c, march: march}
}

func (f *traceFixture) event(tx, code, sub string, ts time.Time, props map[string]string) *event.Event {
	return &event.Event{
		ID: core.NewID[core.EventID](f.IDs), OrganizationID: f.OrgID(), TransactionID: tx, Code: code,
		ExternalSubscriptionID: sub, Timestamp: ts, Properties: props, IngestedAt: ts, CreatedAt: ts, UpdatedAt: ts,
	}
}

// chargeFee stores a charge fee of the fixture's charge for March on an
// invoice in status.
func (f *traceFixture) chargeFee(status invoice.Status) *invoice.Invoice {
	inv := f.StoredInvoice(f.Customer(), func(inv *invoice.Invoice) { inv.Status = status })
	f.StoredFee(inv, 100, billingtest.ChargeFee(f.sub, f.charge.ID), func(fee *invoice.Fee) {
		fee.Properties.ChargesFrom, fee.Properties.ChargesTo = f.march, f.march.AddDate(0, 1, 0)
	})
	return inv
}

func TestTraceEvent(t *testing.T) {
	f := newTraceFixture(t)
	gb := map[string]string{"gb": "2"}
	ext := f.sub.ExternalID
	march, april := f.march.Add(time.Hour), f.march.AddDate(0, 1, 1)
	for _, tt := range []struct {
		name   string
		ev     *event.Event
		before func()
		want   billing.EventBilling
		reason string
	}{
		{"unknown metric", f.event("a", "unknown", ext, march, gb), nil, billing.EventNotBillable, billing.ReasonMetricNotFound},
		{"missing property", f.event("a", "storage", ext, march, nil), nil, billing.EventNotBillable, billing.ReasonMissingProperty},
		{"unknown subscription", f.event("a", "storage", "nope", march, gb), nil, billing.EventNotBillable, billing.ReasonSubscriptionNotFound},
		{"before the subscription", f.event("a", "storage", ext, f.march.Add(-time.Hour), gb), nil, billing.EventNotBillable, billing.ReasonOutsideSubscription},
		{"no charge", f.event("a", "seats", ext, march, map[string]string{"seats": "1"}), nil, billing.EventNotBillable, billing.ReasonNoCharge},
		{"count needs no property", f.event("a", "calls", ext, march, nil), nil, billing.EventNotBillable, billing.ReasonNoCharge},
		{"not invoiced yet", f.event("a", "storage", ext, march, gb), nil, billing.EventPending, ""},
		{"on a draft", f.event("a", "storage", ext, march, gb), func() { f.chargeFee(invoice.StatusDraft) }, billing.EventOnDraft, ""},
		{"invoiced", f.event("a", "storage", ext, march, gb), func() { f.chargeFee(invoice.StatusFinalized) }, billing.EventBilled, ""},
		{"next period", f.event("a", "storage", ext, april, gb), nil, billing.EventPending, ""},
	} {
		// The cases run in order: each sees the fees of those before it.
		if tt.before != nil {
			tt.before()
		}
		got, err := f.e.TraceEvent(f.Ctx, tt.ev)
		if err != nil {
			t.Fatalf("%s: TraceEvent() error got = %v, want = nil", tt.name, err)
		}
		if got.Billing != tt.want || got.Reason != tt.reason {
			t.Errorf("%s: trace got = %s (%s), want = %s (%s)", tt.name, got.Billing, got.Reason, tt.want, tt.reason)
		}
		if tt.want != billing.EventNotBillable && (got.SubscriptionID != f.sub.ID || !slices.Equal(got.ChargeIDs, []core.ChargeID{f.charge.ID})) {
			t.Errorf("%s: trace got = %+v, want = the subscription and its charge", tt.name, got)
		}
		if (tt.want == billing.EventBilled || tt.want == billing.EventOnDraft) && (got.InvoiceID.IsZero() || got.FeeID.IsZero()) {
			t.Errorf("%s: trace got = %+v, want = its invoice and fee", tt.name, got)
		}
	}
}

func TestDeleteEvent(t *testing.T) {
	f := newTraceFixture(t)
	gb := map[string]string{"gb": "2"}
	ext := f.sub.ExternalID
	stored := f.event("stored", "storage", ext, f.march.Add(time.Hour), gb)
	f.Do(func(ctx context.Context, r port.Repos) error {
		_, _, err := r.Events.Append(ctx, f.OrgID(), []*event.Event{stored})
		return err
	})

	// A draft invoice does not hold the deletion back.
	draft := f.chargeFee(invoice.StatusDraft)
	if err := f.e.DeleteEvent(f.Ctx, stored); err != nil {
		t.Fatalf("DeleteEvent(on a draft) error got = %v, want = nil", err)
	}
	if want := []string{ext + "/stored"}; !slices.Equal(f.removed.keys, want) {
		t.Errorf("removed got = %v, want = %v", f.removed.keys, want)
	}
	f.Do(func(ctx context.Context, r port.Repos) error {
		if _, err := r.Events.Get(ctx, f.OrgID(), ext, "stored"); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("Get(deleted) error got = %v, want = %v", err, core.ErrNotFound)
		}
		return nil
	})
	f.WantActivities(billingtest.ActivityWant{
		Type: auditlog.ActivityEventDeleted, ResourceType: auditlog.ResourceEvent, ResourceID: stored.ID.UUID(),
		ExternalCustomerID: f.customerExternalID(), ExternalSubscriptionID: ext,
	})
	f.Do(func(ctx context.Context, r port.Repos) error {
		draft.Status = invoice.StatusVoided
		return r.Invoices.Update(ctx, draft)
	})

	// An event not stored in the raw log (Kafka mode) is deleted too.
	if err := f.e.DeleteEvent(f.Ctx, f.event("kafka", "storage", ext, f.march.Add(time.Hour), gb)); err != nil {
		t.Errorf("DeleteEvent(not in the raw log) error got = %v, want = nil", err)
	}

	f.chargeFee(invoice.StatusFinalized)
	inAdvance := f.StoredInvoice(f.Customer(), func(inv *invoice.Invoice) { inv.Status = invoice.StatusDraft })
	f.StoredFee(inAdvance, 100, billingtest.ChargeFee(f.sub, f.charge.ID), func(fee *invoice.Fee) {
		fee.InvoiceID, fee.PayInAdvance, fee.PayInAdvanceEventTransactionID = core.InvoiceID{}, true, "advance"
	})
	for _, tt := range []struct {
		name string
		ev   *event.Event
	}{
		{"invoiced period", f.event("billed", "storage", ext, f.march.Add(2*time.Hour), gb)},
		{"billed in advance", f.event("advance", "storage", ext, f.march.AddDate(0, 1, 2), gb)},
	} {
		err := f.e.DeleteEvent(f.Ctx, tt.ev)
		var rule *core.RuleError
		if !errors.As(err, &rule) || rule.Code != billing.CodeEventInvoiced {
			t.Errorf("%s: DeleteEvent() error got = %v, want = %s", tt.name, err, billing.CodeEventInvoiced)
		}
	}
	if len(f.removed.keys) != 2 {
		t.Errorf("removed got = %v, want = 2 events", f.removed.keys)
	}
}

func (f *traceFixture) customerExternalID() string {
	return billingtest.Read(f.Harness, func(ctx context.Context, r port.Repos) (string, error) {
		c, err := r.Customers.Get(ctx, f.OrgID(), f.sub.CustomerID)
		if err != nil {
			return "", err
		}
		return c.ExternalID, nil
	})
}
