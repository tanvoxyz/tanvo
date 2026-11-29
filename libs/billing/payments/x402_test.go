package payments_test

import (
	"context"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/billing/payments"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/payment"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/period"
)

// x402Fixture is a credit invoice of 10.00 billing an x402 purchase,
// and the settlement that granted it.
type x402Fixture struct {
	h       *billingtest.Harness
	svc     *payments.Service
	credits *recordingCredits
	cust    *customer.Customer
	inv     *invoice.Invoice
	conn    *x402.Connection
	sub     *subscription.Subscription
	wt      *wallet.Transaction
	n       int
}

// recordingCredits records the credit invoices it settles.
type recordingCredits struct{ settled []core.InvoiceID }

func (c *recordingCredits) HandleCreditInvoicePayment(_ context.Context, _ core.OrganizationID, id core.InvoiceID, succeeded bool) error {
	if succeeded {
		c.settled = append(c.settled, id)
	}
	return nil
}

func newX402Fixture(t *testing.T, opts ...func(*invoice.Invoice)) *x402Fixture {
	t.Helper()
	h, svc := newHarness(t)
	f := &x402Fixture{h: h, svc: svc, credits: &recordingCredits{}, cust: h.Customer()}
	svc.WithCreditInvoices(f.credits)
	f.inv = f.creditInvoice(opts...)
	f.conn = &x402.Connection{
		ID: core.NewID[core.X402ConnectionID](h.IDs), OrganizationID: h.OrgID(), Code: "cdp", Name: "CDP",
		Facilitator: x402.FacilitatorCoinbaseCDP, Asset: x402.AssetUSDC, Networks: []x402.Network{"eip155:84532"},
		PayoutAddresses: map[x402.Family]string{x402.FamilyEVM: "0x94bA479439C2f1bA5f5DaCBD06Ea0c129604B4a5"},
		AllowedOrigins:  []string{"https://api.example.com"}, Secrets: []byte("sealed"),
		CreatedAt: h.Now(), UpdatedAt: h.Now(),
	}
	h.Do(func(ctx context.Context, r port.Repos) error { return r.X402Connections.Create(ctx, f.conn) })
	f.sub = h.Subscription(f.cust, h.Plan(period.Monthly, 0))
	f.wt = f.purchase(f.inv.ID)
	return f
}

// creditInvoice stores a finalized, unpaid credit invoice of 10.00.
func (f *x402Fixture) creditInvoice(opts ...func(*invoice.Invoice)) *invoice.Invoice {
	return f.h.StoredInvoice(f.cust, append([]func(*invoice.Invoice){finalized(1000, 0), func(inv *invoice.Invoice) {
		inv.Type, inv.PaymentStatus = invoice.TypeCredit, core.PaymentStatusPending
	}}, opts...)...)
}

// purchase stores a settled x402 purchase billed on the invoice id.
func (f *x402Fixture) purchase(id core.InvoiceID) *wallet.Transaction {
	w := f.h.Wallet(f.cust, "0")
	return f.h.InboundTransaction(w, wallet.TransactionStatusPurchased, "1000", func(t *wallet.Transaction) {
		t.Source, t.InvoiceID, t.Status = wallet.TransactionSourceX402, id, wallet.SettlementStatusSettled
	})
}

// settlement stores a settlement of cents; by default it granted the
// fixture's purchase.
func (f *x402Fixture) settlement(cents int64, opts ...func(*x402.Settlement)) *x402.Settlement {
	f.h.T.Helper()
	f.n++
	hash := "0x" + strings.Repeat("0", 63) + string(rune('0'+f.n))
	s := &x402.Settlement{
		ID: core.NewID[core.X402SettlementID](f.h.IDs), OrganizationID: f.h.OrgID(), ConnectionID: f.conn.ID,
		Kind: x402.SettlementKindCreditPurchase, Status: x402.SettlementStatusSettled, SettledBy: x402.SettledByTanvo,
		Network: "eip155:84532", Asset: "0x036CbD53842c5426634e7929541eC2318f3dCF7e",
		PayerAddress: "0xf4a43B9cc729c9E4E139CB86808f48e3eD09Dcb2", PayeeAddress: f.conn.PayoutAddresses[x402.FamilyEVM],
		SettledAmountAtomic: big.NewInt(cents * 10_000), SettledAmountCents: cents, TransactionHash: &hash,
		PaymentDigest: core.NewID[core.X402SettlementID](f.h.IDs).String(), Payload: x402.Object{},
		PurchaseSettings: x402.Object{"plan_code": "agent_api", "wallet_code": "agent_credits"},
		CustomerID:       f.cust.ID, SubscriptionID: f.sub.ID, WalletTransactionID: f.wt.ID,
		CreatedAt: f.h.Now(), UpdatedAt: f.h.Now(),
	}
	for _, o := range opts {
		o(s)
	}
	s.Normalize()
	f.h.Do(func(ctx context.Context, r port.Repos) error { return r.X402Settlements.Create(ctx, s) })
	return s
}

func (f *x402Fixture) pay(s *x402.Settlement) (*payment.Payment, error) {
	return f.svc.CreateX402Payment(f.h.Ctx, f.h.OrgID(), s.ID, f.inv.ID)
}

func (f *x402Fixture) reload(id core.X402SettlementID) *x402.Settlement {
	return billingtest.Read(f.h, func(ctx context.Context, r port.Repos) (*x402.Settlement, error) {
		return r.X402Settlements.Get(ctx, f.h.OrgID(), id)
	})
}

func (f *x402Fixture) payments() []*payment.Payment {
	return billingtest.Read(f.h, func(ctx context.Context, r port.Repos) ([]*payment.Payment, error) {
		return r.Payments.ListByPayable(ctx, f.h.OrgID(), payment.InvoicePayable(f.inv.ID))
	})
}

// ungranted clears the grant of a settlement.
func ungranted(s *x402.Settlement) {
	s.CustomerID, s.SubscriptionID, s.WalletTransactionID = core.CustomerID{}, core.SubscriptionID{}, core.WalletTransactionID{}
}

// source: spec/services/x402/payments/create_service_spec.rb:18
func TestCreateX402Payment(t *testing.T) {
	f := newX402Fixture(t)
	st := f.settlement(1000)

	p, err := f.pay(st)
	if err != nil {
		t.Fatalf("CreateX402Payment: %v", err)
	}

	if p.Payable != payment.InvoicePayable(f.inv.ID) || p.CustomerID != f.cust.ID || p.Kind != payment.KindX402 ||
		p.Amount != 1000 || p.Currency.Code() != "USD" || p.Status != payment.StateSucceeded ||
		!p.IntegrationID.IsZero() || p.ProviderPaymentID != nil || p.Reference != nil {
		t.Errorf("payment: got = %+v, want = a succeeded x402 payment of 1000 USD", p)
	}
	if got := f.reload(st.ID).PaymentID; got != p.ID {
		t.Errorf("settlement payment: got = %s, want = %s", got, p.ID)
	}
	inv := f.h.Invoice(f.inv.ID)
	if inv.PaymentStatus != core.PaymentStatusSucceeded || inv.TotalPaidAmount != 1000 {
		t.Errorf("invoice: got = %s %d, want = succeeded 1000", inv.PaymentStatus, inv.TotalPaidAmount)
	}
	for _, e := range []webhook.EventType{webhook.EventTypeInvoicePaymentStatusUpdated, webhook.EventTypePaymentSucceeded} {
		if !hasWebhook(f.h, e) {
			t.Errorf("webhooks: got = %v, want = %s", f.h.Webhooks(), e)
		}
	}
	if len(f.credits.settled) != 1 || f.credits.settled[0] != f.inv.ID {
		t.Errorf("settled credit invoices: got = %v, want = [%s]", f.credits.settled, f.inv.ID)
	}
	if receiptOf(f.h, p.ID) == nil {
		t.Error("receipt: got = none, want = one")
	}
}

// source: spec/services/x402/payments/create_service_spec.rb:96
func TestCreateX402PaymentAlreadyPaid(t *testing.T) {
	f := newX402Fixture(t)
	st := f.settlement(1000)
	first, err := f.pay(st)
	if err != nil {
		t.Fatal(err)
	}

	again, err := f.pay(st)
	if err != nil {
		t.Fatalf("CreateX402Payment again: %v", err)
	}

	if again.ID != first.ID || len(f.payments()) != 1 {
		t.Errorf("payment: got = %s (%d payments), want = %s (1 payment)", again.ID, len(f.payments()), first.ID)
	}
}

// source: spec/services/x402/payments/create_service_spec.rb:115-260
func TestCreateX402PaymentRefusals(t *testing.T) {
	for _, tc := range []struct {
		name     string
		make     func(*x402Fixture) *x402.Settlement
		draft    bool
		want     string
		wantRule string
	}{
		{name: "paid another invoice", make: func(f *x402Fixture) *x402.Settlement {
			other := f.creditInvoice()
			p := f.h.StoredPayment(payment.InvoicePayable(other.ID), f.cust.ID, 1000, payment.StateSucceeded, core.IntegrationID{})
			f.h.Do(func(ctx context.Context, r port.Repos) error {
				p.Kind = payment.KindX402
				return r.Payments.Update(ctx, p)
			})
			return f.settlement(1000, func(s *x402.Settlement) { s.PaymentID = p.ID })
		}, want: "base:settlement_invoice_mismatch"},
		{name: "purchase billed on another invoice", make: func(f *x402Fixture) *x402.Settlement {
			wt := f.purchase(f.creditInvoice().ID)
			return f.settlement(1000, func(s *x402.Settlement) { s.WalletTransactionID = wt.ID })
		}, want: "base:settlement_invoice_mismatch"},
		{name: "purchase not granted", make: func(f *x402Fixture) *x402.Settlement {
			return f.settlement(1000, ungranted)
		}, want: "base:settlement_invoice_mismatch"},
		{name: "pending settlement", make: func(f *x402Fixture) *x402.Settlement {
			return f.settlement(1000, ungranted, func(s *x402.Settlement) {
				at := f.h.Now().Add(time.Minute)
				s.Status, s.TransactionHash, s.ReconcileAfter = x402.SettlementStatusPending, nil, &at
			})
		}, want: "base:settlement_not_settled"},
		{name: "amount differs from the total", make: func(f *x402Fixture) *x402.Settlement {
			return f.settlement(999)
		}, want: "amount:" + payment.CodeInvalidAmount},
		{name: "draft invoice", make: func(f *x402Fixture) *x402.Settlement {
			return f.settlement(1000)
		}, draft: true, wantRule: payments.CodePaymentStatusUpdateOnDraftInvoice},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var opts []func(*invoice.Invoice)
			if tc.draft {
				opts = append(opts, func(inv *invoice.Invoice) { inv.Status = invoice.StatusDraft })
			}
			f := newX402Fixture(t, opts...)
			st := tc.make(f)

			_, err := f.pay(st)

			if tc.wantRule != "" {
				wantRule(t, err, tc.wantRule)
			} else {
				wantFields(t, err, tc.want)
			}
			if n := len(f.payments()); n != 0 {
				t.Errorf("payments: got = %d, want = 0", n)
			}
			if got := f.reload(st.ID).PaymentID; !got.IsZero() && tc.name != "paid another invoice" {
				t.Errorf("settlement payment: got = %s, want = none", got)
			}
			if inv := f.h.Invoice(f.inv.ID); inv.PaymentStatus == core.PaymentStatusSucceeded {
				t.Errorf("invoice payment status: got = %s, want = unpaid", inv.PaymentStatus)
			}
		})
	}
}

// source: spec/services/x402/payments/create_service_spec.rb:236-260
func TestCreateX402InvoicePayment(t *testing.T) {
	f := newX402Fixture(t, func(inv *invoice.Invoice) { inv.Type = invoice.TypeSubscription })
	invoicePayment := func(id core.InvoiceID) func(*x402.Settlement) {
		return func(s *x402.Settlement) {
			ungranted(s)
			s.Kind, s.InvoiceID, s.PurchaseSettings = x402.SettlementKindInvoicePayment, id, nil
		}
	}

	_, err := f.pay(f.settlement(1000, invoicePayment(f.creditInvoice().ID)))
	wantFields(t, err, "base:settlement_invoice_mismatch")

	if _, err := f.pay(f.settlement(1000, invoicePayment(f.inv.ID))); err != nil {
		t.Fatalf("CreateX402Payment: %v", err)
	}
	if inv := f.h.Invoice(f.inv.ID); inv.PaymentStatus != core.PaymentStatusSucceeded {
		t.Errorf("invoice payment status: got = %s, want = succeeded", inv.PaymentStatus)
	}
	if len(f.credits.settled) != 0 {
		t.Errorf("settled credit invoices: got = %v, want = none", f.credits.settled)
	}
}

// source: spec/jobs/x402/credit_purchases/create_payment_job_spec.rb
func TestPayX402CreditInvoice(t *testing.T) {
	f := newX402Fixture(t)
	st := f.settlement(1000)

	if err := f.svc.PayX402CreditInvoice(f.h.Ctx, f.h.OrgID(), kernel.X402PaymentArgs{InvoiceID: f.inv.ID, WalletTransactionID: f.wt.ID}); err != nil {
		t.Fatalf("PayX402CreditInvoice: %v", err)
	}
	if f.reload(st.ID).PaymentID.IsZero() {
		t.Error("settlement payment: got = none, want = one")
	}

	other := newX402Fixture(t)
	other.settlement(1000, ungranted)
	err := other.svc.PayX402CreditInvoice(other.h.Ctx, other.h.OrgID(), kernel.X402PaymentArgs{InvoiceID: other.inv.ID, WalletTransactionID: other.wt.ID})
	if !strings.Contains(errText(err), "not found") {
		t.Errorf("error without a settlement: got = %v, want = not found", err)
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
