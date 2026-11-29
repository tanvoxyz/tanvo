package invoicing_test

import (
	"slices"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
)

// count returns how many times the event was emitted.
func (f *segmentFixture) count(e webhook.EventType) int {
	n := 0
	for _, w := range f.Webhooks() {
		if w == e {
			n++
		}
	}
	return n
}

func TestContractInvoice(t *testing.T) {
	t.Parallel()
	// source: spec/services/billing_segments/process_service_spec.rb:81-92
	t.Run("publishes the contract invoice once", func(t *testing.T) {
		t.Parallel()
		f := newSegmentFixture(t, 0)
		f.segment(f.contract(), f.card, 5, "15.00")
		inv := f.Invoice(f.process()[0].ID)
		if inv.Type != invoice.TypeContract || inv.Status != invoice.StatusFinalized || inv.PaymentStatus != core.PaymentStatusPending {
			t.Errorf("type, status, payment = %s, %s, %s, want = contract, finalized, pending", inv.Type, inv.Status, inv.PaymentStatus)
		}
		f.process()
		if got := f.count(webhook.EventTypeInvoiceCreated); got != 1 {
			t.Errorf("invoice.created = %d, want = 1", got)
		}
	})
	// source: spec/services/invoices/finalize_contract_invoice_service_spec.rb:100-125
	t.Run("pays a zero invoice and publishes nothing once closed", func(t *testing.T) {
		t.Parallel()
		f := newSegmentFixture(t, 0)
		f.UpdateCustomer(f.cust, func(c *customer.Customer) { c.FinalizeZeroAmountInvoice = customer.ZeroAmountFinalizationSkip })
		f.segment(f.contract(), f.card, 5, "0.00")
		inv := f.Invoice(f.process()[0].ID)
		if inv.Status != invoice.StatusClosed || inv.PaymentStatus != core.PaymentStatusSucceeded {
			t.Errorf("status, payment = %s, %s, want = closed, succeeded", inv.Status, inv.PaymentStatus)
		}
		if f.emitted(webhook.EventTypeInvoiceCreated) {
			t.Errorf("webhooks = %v, want = no invoice.created", f.Webhooks())
		}
	})
	// source: spec/services/billing_segments/process_service_spec.rb:1229-1242
	t.Run("drafts the invoice under a grace period", func(t *testing.T) {
		t.Parallel()
		f := newSegmentFixture(t, 0)
		f.UpdateBillingEntity(func(b *organization.BillingEntity) { b.InvoiceGracePeriodDays = 3 })
		c := f.contract()
		f.segment(c, f.card, 5, "15.00")
		inv := f.Invoice(f.process()[0].ID)
		if inv.Status != invoice.StatusDraft || inv.ExpectedFinalizationDate != core.DateOf(billingtest.Date(2026, time.September, 4), time.UTC) {
			t.Errorf("status, expected finalization = %s, %s, want = draft, 2026-09-04", inv.Status, inv.ExpectedFinalizationDate)
		}
		if s := f.segmentsOf(c)[0]; s.Status != subscription.SegmentDone || s.InvoiceID != inv.ID {
			t.Errorf("segment = %s, %s, want = done on the invoice", s.Status, s.InvoiceID)
		}
		got := f.Webhooks()
		if !slices.Contains(got, webhook.EventTypeInvoiceDrafted) || !slices.Contains(got, webhook.EventTypeInvoiceReadyToFinalize) || slices.Contains(got, webhook.EventTypeInvoiceCreated) {
			t.Errorf("webhooks = %v, want = invoice.drafted and invoice.ready_to_finalize", got)
		}
	})
	// source: spec/services/billing_segments/process_service_spec.rb:1283-1296
	t.Run("refreshes the draft from its segments", func(t *testing.T) {
		t.Parallel()
		f := newSegmentFixture(t, 0)
		f.UpdateBillingEntity(func(b *organization.BillingEntity) { b.InvoiceGracePeriodDays = 3 })
		c := f.contract()
		f.segment(c, f.card, 5, "15.00")
		id := f.process()[0].ID
		before := f.Fees(id)
		inv, err := f.svc.RefreshDraft(f.Ctx, f.OrgID(), id)
		if err != nil {
			t.Fatalf("RefreshDraft() error = %v", err)
		}
		fees := f.Fees(id)
		if inv.Status != invoice.StatusDraft || inv.TotalAmount != 7500 || len(fees) != 1 || fees[0].ID == before[0].ID || fees[0].Amount != 7500 {
			t.Errorf("status, total, fees = %s, %d, %+v, want = draft, 7500, one new fee of 7500", inv.Status, inv.TotalAmount, fees)
		}
		if subs := f.invoiceSubscriptions(id); len(subs) != 1 || subs[0].SubscriptionID != c.ID {
			t.Errorf("invoice subscriptions = %+v, want = the contract", subs)
		}
	})
	// The draft is finalized like lago's RefreshDraftAndFinalizeService
	// does a subscription draft, priced again from its segments.
	t.Run("finalizes the draft from its segments", func(t *testing.T) {
		t.Parallel()
		f := newSegmentFixture(t, 0)
		f.UpdateBillingEntity(func(b *organization.BillingEntity) { b.InvoiceGracePeriodDays = 3 })
		f.segment(f.contract(), f.card, 5, "15.00")
		id := f.process()[0].ID
		inv, err := f.svc.FinalizeDraft(f.Ctx, f.OrgID(), id)
		if err != nil {
			t.Fatalf("FinalizeDraft() error = %v", err)
		}
		if inv.Type != invoice.TypeContract || inv.Status != invoice.StatusFinalized || inv.TotalAmount != 7500 || inv.Number == "" {
			t.Errorf("type, status, total, number = %s, %s, %d, %q, want = contract, finalized, 7500, a number", inv.Type, inv.Status, inv.TotalAmount, inv.Number)
		}
		if got := f.count(webhook.EventTypeInvoiceCreated); got != 1 {
			t.Errorf("invoice.created = %d, want = 1", got)
		}
	})
}
