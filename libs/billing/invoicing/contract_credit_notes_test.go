package invoicing_test

import (
	"context"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/creditnote"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// productCreditNote stores an earlier contract invoice of the customer
// with a product fee, and an available credit note of amount crediting it.
func (f *segmentFixture) productCreditNote(amount int64) *creditnote.CreditNote {
	f.T.Helper()
	src := f.StoredInvoice(f.cust, func(inv *invoice.Invoice) {
		inv.Type, inv.Status, inv.TotalAmount = invoice.TypeContract, invoice.StatusFinalized, amount
	})
	fee := f.StoredFee(src, amount, func(fee *invoice.Fee) { fee.Type = core.FeeTypeProduct })
	return f.StoredCreditNote(src, amount, func(cn *creditnote.CreditNote) {
		cn.Items = []creditnote.Item{{ID: core.NewID[core.CreditNoteItemID](f.IDs), FeeID: fee.ID, Amount: amount, PreciseAmount: money.NewFromInt(amount)}}
	})
}

// credited sums the credits of the credit note on the invoice.
func (f *segmentFixture) credited(inv core.InvoiceID, cn core.CreditNoteID) int64 {
	var n int64
	for _, c := range f.InvoiceCredits(inv) {
		if c.CreditNoteID == cn {
			n += c.Amount
		}
	}
	return n
}

func TestContractInvoiceCreditNotes(t *testing.T) {
	t.Parallel()
	// The segment bills 5 units at 15.00: 7500.
	for _, c := range []struct {
		name, source string
		credit       int64
		wantTotal    int64
		wantPayment  core.PaymentStatus
	}{
		{"deducts the credit from the finalized invoice", "spec/services/billing_segments/process_service_spec.rb:746-752", 500, 7000, core.PaymentStatusPending},
		{"pays an invoice the credit covers", "spec/services/billing_segments/process_service_spec.rb:767-775", 7500, 0, core.PaymentStatusSucceeded},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			t.Logf("source: %s", c.source)
			f := newSegmentFixture(t, 0)
			cn := f.productCreditNote(c.credit)
			f.segment(f.contract(), f.card, 5, "15.00")
			inv := f.Invoice(f.process()[0].ID)
			if inv.TotalAmount != c.wantTotal || inv.PaymentStatus != c.wantPayment || inv.CreditNotesAmount != c.credit {
				t.Errorf("total, payment, credit notes = %d, %s, %d, want = %d, %s, %d", inv.TotalAmount, inv.PaymentStatus, inv.CreditNotesAmount, c.wantTotal, c.wantPayment, c.credit)
			}
			if got := f.credited(inv.ID, cn.ID); got != c.credit {
				t.Errorf("credited = %d, want = %d", got, c.credit)
			}
			if got := f.ReloadCreditNote(cn.ID).BalanceAmount; got != 0 {
				t.Errorf("balance = %d, want = 0", got)
			}
		})
	}
	// source: spec/services/billing_segments/process_service_spec.rb:777-797
	t.Run("deducts the credit once over repeated runs", func(t *testing.T) {
		t.Parallel()
		f := newSegmentFixture(t, 0)
		cn := f.productCreditNote(500)
		f.segment(f.contract(), f.card, 5, "15.00")
		id := f.process()[0].ID
		f.process()
		if inv := f.Invoice(id); inv.TotalAmount != 7000 {
			t.Errorf("total = %d, want = 7000", inv.TotalAmount)
		}
		if got := f.credited(id, cn.ID); got != 500 {
			t.Errorf("credited = %d, want = 500", got)
		}
	})
	// The draft takes the credit when finalized, as RefreshDraftService
	// computes its segments in the finalize context.
	//
	// source: spec/services/billing_segments/process_service_spec.rb:777-786
	// source: app/services/invoices/refresh_draft_service.rb:86-102
	t.Run("leaves the credit to the draft's finalization", func(t *testing.T) {
		t.Parallel()
		f := newSegmentFixture(t, 0)
		f.UpdateBillingEntity(func(b *organization.BillingEntity) { b.InvoiceGracePeriodDays = 3 })
		cn := f.productCreditNote(500)
		f.segment(f.contract(), f.card, 5, "15.00")
		id := f.process()[0].ID
		if inv := f.Invoice(id); inv.Status != invoice.StatusDraft || f.credited(id, cn.ID) != 0 || f.ReloadCreditNote(cn.ID).BalanceAmount != 500 {
			t.Errorf("status, credited, balance = %s, %d, %d, want = draft, 0, 500", inv.Status, f.credited(id, cn.ID), f.ReloadCreditNote(cn.ID).BalanceAmount)
		}
		if _, err := f.svc.RefreshDraft(f.Ctx, f.OrgID(), id); err != nil {
			t.Fatalf("RefreshDraft() error = %v", err)
		}
		if got := f.credited(id, cn.ID); got != 0 {
			t.Errorf("credited after a refresh = %d, want = 0", got)
		}
		inv, err := f.svc.FinalizeDraft(f.Ctx, f.OrgID(), id)
		if err != nil {
			t.Fatalf("FinalizeDraft() error = %v", err)
		}
		if inv.Status != invoice.StatusFinalized || inv.TotalAmount != 7000 || f.credited(id, cn.ID) != 500 {
			t.Errorf("status, total, credited = %s, %d, %d, want = finalized, 7000, 500", inv.Status, inv.TotalAmount, f.credited(id, cn.ID))
		}
	})
	// source: spec/services/credits/credit_note_service_spec.rb:202-218
	t.Run("leaves a product credit note of another billing entity", func(t *testing.T) {
		t.Parallel()
		f := newSegmentFixture(t, 0)
		cn := f.productCreditNote(500)
		other := organization.NewBillingEntity(f.OrgID(), core.NewID[core.BillingEntityID](f.IDs), "other", "Other", f.Now())
		f.Do(func(ctx context.Context, r port.Repos) error { return r.BillingEntities.Create(ctx, other) })
		f.segment(f.contract(func(s *subscription.Subscription) { s.BillingEntityID = other.ID }), f.card, 5, "15.00")
		id := f.process()[0].ID
		if inv := f.Invoice(id); inv.TotalAmount != 7500 || f.credited(id, cn.ID) != 0 {
			t.Errorf("total, credited = %d, %d, want = 7500, 0", inv.TotalAmount, f.credited(id, cn.ID))
		}
	})
}
