package payments_test

import (
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/payment"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
)

// A product catalog invoice is paid with the payment method of its
// earliest contract of the customer, among those it links and those its
// fees bill.
func TestContractInvoicePaymentMethod(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		source string
		setup  func(f *providerFixture, own *payment.Method) // links the contracts
		want   func(def, own *payment.Method) core.PaymentMethodID
	}{
		{
			name: "a contract without a method pays with the default one", source: "286-293",
			setup: func(f *providerFixture, _ *payment.Method) { f.linkContract() },
			want:  func(def, _ *payment.Method) core.PaymentMethodID { return def.ID },
		},
		{
			name: "a contract's own method", source: "295-305",
			setup: func(f *providerFixture, own *payment.Method) {
				f.linkContract(func(s *subscription.Subscription) { s.PaymentMethodID = own.ID })
			},
			want: func(_, own *payment.Method) core.PaymentMethodID { return own.ID },
		},
		{
			name: "a manual contract pays with none", source: "307-316",
			setup: func(f *providerFixture, _ *payment.Method) {
				f.linkContract(func(s *subscription.Subscription) { s.PaymentMethodType = core.PaymentMethodTypeManual })
			},
			want: func(_, _ *payment.Method) core.PaymentMethodID { return core.PaymentMethodID{} },
		},
		{
			name: "the earliest of several contracts", source: "318-332",
			setup: func(f *providerFixture, own *payment.Method) {
				later := storedMethod(f.h, f.cust, false)
				f.linkContract(func(s *subscription.Subscription) { s.PaymentMethodID = later.ID })
				f.linkContract(func(s *subscription.Subscription) {
					s.PaymentMethodID, s.CreatedAt = own.ID, f.h.Now().Add(-48*time.Hour)
				})
			},
			want: func(_, own *payment.Method) core.PaymentMethodID { return own.ID },
		},
		{
			name: "the contract of a product fee without link", source: "360-385",
			setup: func(f *providerFixture, own *payment.Method) {
				ct := f.h.Contract(f.cust, nil, func(s *subscription.Subscription) { s.PaymentMethodID = own.ID })
				f.h.StoredFee(f.inv, 10000, func(fee *invoice.Fee) { fee.Type, fee.SubscriptionID = core.FeeTypeProduct, ct.ID })
			},
			want: func(_, own *payment.Method) core.PaymentMethodID { return own.ID },
		},
		{
			name: "another customer's contract is ignored", source: "334-358",
			setup: func(f *providerFixture, own *payment.Method) {
				ct := f.h.Contract(f.h.Customer(), nil, func(s *subscription.Subscription) { s.PaymentMethodID = own.ID })
				f.h.StoredFee(f.inv, 10000, func(fee *invoice.Fee) { fee.Type, fee.SubscriptionID = core.FeeTypeProduct, ct.ID })
			},
			want: func(_, _ *payment.Method) core.PaymentMethodID { return core.PaymentMethodID{} },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Logf("source: spec/services/payment_methods/determine_service_spec.rb:%s", tt.source)
			f := newProviderFixture(t, func(inv *invoice.Invoice) { inv.Type = invoice.TypeAdvanceCharges })
			def := defaultMethodOf(f)
			own := storedMethod(f.h, f.cust, false)
			tt.setup(f, own)
			if err := f.pay(); err != nil {
				t.Fatalf("CreateInvoicePayment() error = %v", err)
			}
			var got core.PaymentMethodID
			if ps := f.payments(); len(ps) > 0 {
				got = ps[0].PaymentMethodID
			}
			if want := tt.want(def, own); got != want {
				t.Errorf("payment method: got = %s, want = %s", got, want)
			}
		})
	}
}

// linkContract links a new contract of the customer to the invoice, which
// becomes a contract invoice.
func (f *providerFixture) linkContract(opts ...func(*subscription.Subscription)) {
	f.h.T.Helper()
	ct := f.h.Contract(f.cust, nil, opts...)
	f.inv.Type = invoice.TypeContract
	f.h.SaveInvoice(f.inv)
	f.h.LinkSubscription(f.inv, ct, invoice.InvoicingReasonSubscriptionPeriodic, f.h.Now().AddDate(0, -1, 0), f.h.Now())
}
