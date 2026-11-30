package invoicing_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/billing/products"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
)

// The ended segments of a metered in-advance card reconcile the fees paid
// in advance on an advance charges invoice.
func TestReconcileAdvanceSegments(t *testing.T) {
	t.Parallel()
	sep10, oct2 := billingtest.Date(2026, time.September, 10, 12), billingtest.Date(2026, time.October, 2)
	tests := []struct {
		source  string
		name    string
		regroup catalog.RegroupPaidFees
		events  int
		paid    bool
		paidAt  time.Time // when the fee is paid; sep10 when zero
		at      time.Time
		want    subscription.SegmentStatus
		wantInv bool
	}{
		{
			source: "spec/services/billing_segments/process_service_spec.rb:264",
			name:   "creates the advance invoice and completes the segment", regroup: catalog.RegroupPaidFeesInvoice,
			events: 1, paid: true, at: oct2, want: subscription.SegmentDone, wantInv: true,
		},
		{
			source: "spec/services/billing_segments/process_service_spec.rb:180",
			name:   "completes an advance segment without paid fees", regroup: catalog.RegroupPaidFeesInvoice,
			at: oct2, want: subscription.SegmentDone,
		},
		{
			source: "spec/services/billing_segments/process_service_spec.rb:188",
			name:   "leaves a segment not ended pending", regroup: catalog.RegroupPaidFeesInvoice,
			events: 1, paid: true, at: oct2.Add(-time.Hour), want: subscription.SegmentPending,
		},
		{
			source: "spec/services/billing_segments/process_service_spec.rb:406",
			name:   "keeps the paid fees of a card not regrouping them standalone",
			events: 1, paid: true, at: oct2, want: subscription.SegmentDone,
		},
		{
			source: "spec/services/billing_segments/process_service_spec.rb:428",
			name:   "leaves a fee paid after the segment ends", regroup: catalog.RegroupPaidFeesInvoice,
			events: 1, paid: true, paidAt: oct2.Add(time.Hour), at: oct2.Add(2 * time.Hour), want: subscription.SegmentDone,
		},
		{
			source: "spec/services/fees/advance_charges_to_datetime_filter_resolver_spec.rb:65",
			name:   "leaves a fee paid at the segment's exclusive end", regroup: catalog.RegroupPaidFeesInvoice,
			events: 1, paid: true, paidAt: oct2, at: oct2.Add(time.Hour), want: subscription.SegmentDone,
		},
		{
			source: "app/services/fees/advance_charges_to_datetime_filter_resolver.rb:68",
			name:   "leaves a fee not paid", regroup: catalog.RegroupPaidFeesInvoice,
			events: 1, at: oct2, want: subscription.SegmentDone,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newContractAdvance(t)
			rc, card := f.pricedCard("calls", f.metric, false, "", catalog.ChargeModelStandard, `{"amount":"10"}`,
				func(in *products.RateCardInput) { in.RegroupPaidFees = tt.regroup })
			var fees []*invoice.Fee
			for range tt.events {
				fees = append(fees, f.bill(sep10, "region", "eu")...)
			}
			if len(fees) != tt.events {
				t.Fatalf("%s: billed fees got = %d, want = %d", tt.source, len(fees), tt.events)
			}
			if tt.paid {
				at := tt.paidAt
				if at.IsZero() {
					at = sep10
				}
				f.payFees(at, fees...)
			}
			seg := f.renewalSegment(rc, card, billingtest.Date(2026, time.September, 2), oct2)
			invs := f.processAt(tt.at)
			if got := len(invs) > 0; got != tt.wantInv {
				t.Fatalf("%s: invoiced got = %t, want = %t", tt.source, got, tt.wantInv)
			}
			got := f.storedSegment(seg.ID)
			if got.Status != tt.want {
				t.Errorf("%s: status got = %s, want = %s", tt.source, got.Status, tt.want)
			}
			if !tt.wantInv {
				if !got.InvoiceID.IsZero() || len(f.Invoices(f.cust.ID)) != 0 || slices.Contains(f.JobKinds(), kernel.JobRecordAdvanceChargesPayment) {
					t.Errorf("%s: invoice got = %s (%d invoices, jobs %v), want = none", tt.source, got.InvoiceID, len(f.Invoices(f.cust.ID)), f.JobKinds())
				}
				for _, fee := range fees {
					if fee := f.storedFee(fee.ID); !fee.InvoiceID.IsZero() {
						t.Errorf("%s: fee invoice got = %s, want = none", tt.source, fee.InvoiceID)
					}
				}
				return
			}
			inv := f.Invoice(invs[0].ID)
			if inv.Type != invoice.TypeAdvanceCharges || inv.Status != invoice.StatusFinalized ||
				inv.PaymentStatus != core.PaymentStatusSucceeded || inv.TotalAmount != 1000 || got.InvoiceID != inv.ID {
				t.Errorf("%s: invoice got = %s %s %s %d (segment on %s), want = advance_charges finalized succeeded 1000 (on %s)",
					tt.source, inv.Type, inv.Status, inv.PaymentStatus, inv.TotalAmount, got.InvoiceID, inv.ID)
			}
			if onInv := f.Fees(inv.ID); len(onInv) != 1 || onInv[0].ID != fees[0].ID {
				t.Errorf("%s: invoice fees got = %d, want = the paid fee", tt.source, len(onInv))
			}
			if !slices.Contains(f.Webhooks(), webhook.EventTypeInvoiceCreated) || !slices.Contains(f.JobKinds(), kernel.JobRecordAdvanceChargesPayment) {
				t.Errorf("%s: webhooks got = %v, jobs got = %v, want = invoice.created and %s", tt.source, f.Webhooks(), f.JobKinds(), kernel.JobRecordAdvanceChargesPayment)
			}
			// A repeated run neither invoices nor publishes again
			// (process_service_spec.rb:297).
			jobs := f.enqueued(kernel.JobRecordAdvanceChargesPayment)
			if again := f.processAt(tt.at); len(again) != 0 || f.enqueued(kernel.JobRecordAdvanceChargesPayment) != jobs {
				t.Errorf("%s: repeated run got = %d invoices, %d payment jobs, want = none, %d", tt.source, len(again), f.enqueued(kernel.JobRecordAdvanceChargesPayment), jobs)
			}
		})
	}
}

// payFees marks the fees paid at at.
func (f *contractAdvance) payFees(at time.Time, fees ...*invoice.Fee) {
	f.T.Helper()
	f.Do(func(ctx context.Context, r port.Repos) error {
		for _, fee := range fees {
			stored, err := r.Fees.Get(ctx, f.OrgID(), fee.ID)
			if err != nil {
				return err
			}
			stored.PaymentStatus, stored.SucceededAt = invoice.FeePaymentStatusSucceeded, &at
			if err := r.Fees.Update(ctx, stored); err != nil {
				return err
			}
		}
		return nil
	})
}

// storedFee returns the stored fee id.
func (f *contractAdvance) storedFee(id core.FeeID) *invoice.Fee {
	f.T.Helper()
	return billingtest.Read(f.Harness, func(ctx context.Context, r port.Repos) (*invoice.Fee, error) {
		return r.Fees.Get(ctx, f.OrgID(), id)
	})
}
