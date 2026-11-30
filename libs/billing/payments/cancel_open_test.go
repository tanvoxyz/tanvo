package payments_test

import (
	"slices"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/billing/payments"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/payment"
)

// An invoice settled outside its provider payment cancels the provider
// payment still waiting for funds, so that it cannot collect a second
// time; one settled by its own provider payment has none open.
func TestSettlingCancelsOpenPayment(t *testing.T) {
	succeeded, failed := core.PaymentStatusSucceeded, core.PaymentStatusFailed
	tests := []struct {
		name    string
		source  string
		paid    bool          // the invoice was already succeeded
		payment payment.State // the provider payment's state, "" for none
		settle  func(f *manualFixture) error
		want    int
	}{
		{
			name: "marked paid with a payment awaiting funds", source: "spec/services/invoices/update_service_spec.rb:56", payment: payment.StatePending,
			settle: func(f *manualFixture) error { return update(f, &succeeded) }, want: 1,
		},
		{
			name: "marked paid with a processing payment", source: "tanvo", payment: payment.StateProcessing,
			settle: func(f *manualFixture) error { return update(f, &succeeded) }, want: 1,
		},
		{
			name: "already succeeded", source: "spec/services/invoices/update_service_spec.rb:65", paid: true, payment: payment.StatePending,
			settle: func(f *manualFixture) error { return update(f, &succeeded) },
		},
		{
			name: "payment status not succeeded", source: "spec/services/invoices/update_service_spec.rb:73", payment: payment.StatePending,
			settle: func(f *manualFixture) error { return update(f, &failed) },
		},
		{
			name: "settled through its own provider payment", source: "spec/services/invoices/update_service_spec.rb:82", payment: payment.StateSucceeded,
			settle: func(f *manualFixture) error { return update(f, &succeeded) },
		},
		{
			name: "settled by a manual payment", source: "app/services/invoices/update_service.rb:98", payment: payment.StatePending,
			settle: func(f *manualFixture) error { _, err := f.pay("100"); return err }, want: 1,
		},
		{
			name: "partly paid by hand", source: "tanvo", payment: payment.StatePending,
			settle: func(f *manualFixture) error { _, err := f.pay("40"); return err },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Log("source: " + tt.source)
			f := newManualFixture(t, func(inv *invoice.Invoice) {
				if tt.paid {
					inv.PaymentStatus = core.PaymentStatusSucceeded
				}
			})
			if tt.payment != "" {
				f.h.StoredPayment(payment.InvoicePayable(f.inv.ID), f.cust.ID, f.inv.TotalAmount, tt.payment, core.NewID[core.IntegrationID](f.h.IDs))
			}
			f.h.Store.TakeJobs()
			if err := tt.settle(f); err != nil {
				t.Fatal(err)
			}
			if got := countKind(f.h.JobKinds(), kernel.JobCancelPayment); got != tt.want {
				t.Errorf("cancel jobs got = %d, want = %d (jobs %v)", got, tt.want, f.h.JobKinds())
			}
		})
	}
}

func update(f *manualFixture, st *core.PaymentStatus) error {
	_, err := f.svc.UpdateInvoice(f.h.Ctx, f.h.OrgID(), f.inv.ID, payments.InvoiceUpdate{PaymentStatus: st})
	return err
}

func countKind(kinds []string, k string) int {
	return len(slices.DeleteFunc(slices.Clone(kinds), func(s string) bool { return s != k }))
}
