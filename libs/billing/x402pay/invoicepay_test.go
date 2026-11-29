package x402pay_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/billing/x402pay"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/payment"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// invoicePayCase is an invoice of 1.05 USD bound to the shared connection,
// its customer holding an x402 wallet, and the payment of it.
//
// source: spec/services/x402/invoices/settle_service_spec.rb:9-32
type invoicePayCase struct {
	*settleCase
	inv      *invoice.Invoice
	resource x402.Object
}

func newInvoicePay(t *testing.T, opts ...func(*invoice.Invoice)) *invoicePayCase {
	t.Helper()
	c := newSettle(t)
	cust := c.h.Customer()
	c.h.Wallet(cust, "0", func(w *wallet.Wallet) { w.X402Enabled = true })
	token := strings.Repeat("ab", 32)
	inv := c.h.StoredInvoice(cust, append([]func(*invoice.Invoice){func(inv *invoice.Invoice) {
		inv.Status, inv.TotalAmount, inv.X402PaymentToken, inv.X402ConnectionID = invoice.StatusFinalized, 105, &token, c.connection.ID
	}}, opts...)...)
	c.requirements["amount"] = "1050000"
	authorization(c.payment)["value"] = "1050000"
	return &invoicePayCase{
		settleCase: c, inv: inv,
		resource: x402pay.InvoiceResource("https://api.tanvo.test/x402/invoice_payments/"+token, inv.Number),
	}
}

func (c *invoicePayCase) pay() (*x402.Settlement, error) {
	return c.svc.PayInvoice(c.h.Ctx, c.inv, c.resource, c.payment)
}

// digest is the digest of the case's payment.
func (c *invoicePayCase) digest(t *testing.T) string {
	t.Helper()
	d, err := x402.ComputeDigest(c.payment, baseSepolia, sepoliaUSDC)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// attempt stores a settlement of the invoice from the shared payer.
func (c *invoicePayCase) attempt(t *testing.T, opts ...func(*x402.Settlement)) *x402.Settlement {
	t.Helper()
	return pendingPurchase(t, c.env, c.connection, evmPayer, x402.SettlementKindInvoicePayment, append([]func(*x402.Settlement){
		func(s *x402.Settlement) { s.InvoiceID = c.inv.ID },
	}, opts...)...)
}

// reset is the case's payment as the challenge resets it.
func (c *invoicePayCase) reset() x402.Object {
	p := maps.Clone(c.payment)
	p["resource"] = c.resource
	return p
}

// sameJSON reports whether a and b render to the same JSON.
func sameJSON(t *testing.T, a, b any) bool {
	t.Helper()
	ja, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	jb, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	var va, vb any
	if err := json.Unmarshal(ja, &va); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(jb, &vb); err != nil {
		t.Fatal(err)
	}
	return cmp.Equal(va, vb)
}

func wantPending(t *testing.T, err error) {
	t.Helper()
	var pe *x402pay.InvoicePaymentError
	if !errors.As(err, &pe) || pe.Kind != x402pay.InvoicePaymentConflict || pe.Code != x402pay.CodeInvoicePaymentPending {
		t.Errorf("error: got = %v, want = conflict invoice_payment_pending", err)
	}
}

func (c *invoicePayCase) invoice(t *testing.T) *invoice.Invoice {
	t.Helper()
	return billingtest.Read(c.h, func(ctx context.Context, r port.Repos) (*invoice.Invoice, error) {
		return r.Invoices.Get(ctx, c.h.OrgID(), c.inv.ID)
	})
}

func TestPayInvoice(t *testing.T) {
	// source: spec/services/x402/invoices/settle_service_spec.rb:38-58
	t.Run("settles and pays the invoice against the challenge", func(t *testing.T) {
		c := newInvoicePay(t)
		st, err := c.pay()
		if err != nil {
			t.Fatalf("PayInvoice: %v", err)
		}
		if st.Status != x402.SettlementStatusSettled || st.TransactionHash == nil || *st.TransactionHash != settledHash {
			t.Errorf("settlement: got = %s %v, want = settled %s", st.Status, st.TransactionHash, settledHash)
		}
		if inv := c.invoice(t); inv.PaymentStatus != core.PaymentStatusSucceeded || inv.TotalPaidAmount != 105 {
			t.Errorf("invoice: got = %s paid %d, want = succeeded paid 105", inv.PaymentStatus, inv.TotalPaidAmount)
		}
		for _, call := range []string{"verify", "settle"} {
			ps, rs := c.fac.sent(call)
			if len(ps) != 1 || !sameJSON(t, ps[0], c.reset()) || !sameJSON(t, rs[0], c.requirements) {
				t.Errorf("%s: got = %v %v, want = the reset payment against %v", call, ps, rs, c.requirements)
			}
		}
	})
	// source: spec/services/x402/invoices/settle_service_spec.rb:60-69
	t.Run("with an accepted carrying other money terms", func(t *testing.T) {
		c := newInvoicePay(t)
		accepted := maps.Clone(c.requirements)
		accepted["amount"], accepted["payTo"] = "1", "0x"+strings.Repeat("22", 20)
		c.payment["accepted"] = accepted
		if _, err := c.pay(); err != nil {
			t.Fatalf("PayInvoice: %v", err)
		}
		if _, rs := c.fac.sent("verify"); len(rs) != 1 || !sameJSON(t, rs[0], c.requirements) {
			t.Errorf("verify requirements: got = %v, want = %v", rs, c.requirements)
		}
	})
	// source: spec/services/x402/invoices/settle_service_spec.rb:71-99
	t.Run("with another resource and a bazaar extension", func(t *testing.T) {
		c := newInvoicePay(t)
		c.payment["resource"] = map[string]any{"url": "https://example.com/listed"}
		c.payment["extensions"] = map[string]any{"bazaar": map[string]any{"info": map[string]any{}}, "other": map[string]any{"id": json.Number("1")}}
		st, err := c.pay()
		if err != nil {
			t.Fatalf("PayInvoice: %v", err)
		}
		want := c.reset()
		want["extensions"] = map[string]any{"other": map[string]any{"id": json.Number("1")}}
		if ps, _ := c.fac.sent("settle"); len(ps) != 1 || !sameJSON(t, ps[0], want) {
			t.Errorf("settle payment: got = %v, want = %v", ps, want)
		}
		if !sameJSON(t, st.Payload["payment"], want) {
			t.Errorf("stored payment: got = %v, want = %v", st.Payload["payment"], want)
		}
	})
	refusals := []struct {
		name, source string
		change       func(c *invoicePayCase)
		want         string
		verifies     bool
	}{
		{"with a payment that is not an object", "102-108", func(c *invoicePayCase) { c.payment = nil }, "payment: invalid_payment", false},
		{"with an accepted that is not an object", "110-116", func(c *invoicePayCase) { c.payment["accepted"] = "eip155:84532" }, "payment_requirements: unsupported_network", false},
		{"with a network the connection does not offer", "118-130", func(c *invoicePayCase) {
			accepted := maps.Clone(c.requirements)
			accepted["network"] = "eip155:8453"
			c.payment["accepted"] = accepted
		}, "payment_requirements: unsupported_network", false},
		{"with an authorization that is not valid UTF-8", "166-171", func(c *invoicePayCase) { authorization(c.payment)["from"] = "0x\xff" }, "payment: invalid_payment", false},
		{"when the facilitator rejects the payment", "210-220", func(c *invoicePayCase) {
			c.fac.verify = func() (x402.VerifyResult, error) {
				return x402.VerifyResult{InvalidReason: "invalid_exact_evm_payload_signature", Response: x402.Object{}}, nil
			}
		}, "payment: invalid_exact_evm_payload_signature", true},
		{"with a payment for another amount", "230-242", func(c *invoicePayCase) { authorization(c.payment)["value"] = "1000000" }, "payment: amount_mismatch", true},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			// source: spec/services/x402/invoices/settle_service_spec.rb:{tt.source}
			c := newInvoicePay(t)
			tt.change(c)
			_, err := c.pay()
			wantError(t, err, tt.want)
			if got := c.fac.count("verify") > 0; got != tt.verifies {
				t.Errorf("verified: got = %t, want = %t", got, tt.verifies)
			}
			if n := c.fac.count("settle"); n != 0 {
				t.Errorf("settle calls: got = %d, want = 0", n)
			}
			if n := c.spy.creates; n != 0 {
				t.Errorf("settlements created: got = %d, want = 0", n)
			}
		})
	}
	// source: spec/services/x402/invoices/settle_service_spec.rb:132-164
	t.Run("with a resent payment that settled", func(t *testing.T) {
		for _, voided := range []bool{false, true} {
			c := newInvoicePay(t, func(inv *invoice.Invoice) {
				if voided {
					inv.Status = invoice.StatusVoided
				}
			})
			prior := c.attempt(t, settledAttempt, func(s *x402.Settlement) { s.PaymentDigest = c.digest(t) })
			st, err := c.pay()
			if err != nil || st.ID != prior.ID {
				t.Fatalf("voided %t: got = %v %v, want = the settled attempt %s", voided, st, err, prior.ID)
			}
			if len(c.fac.calls) != 0 {
				t.Errorf("voided %t: facilitator calls: got = %v, want = none", voided, c.fac.calls)
			}
			if !strings.Contains(c.log.String(), "x402 invoice payment replay") || !strings.Contains(c.log.String(), "status=settled network=eip155:84532") {
				t.Errorf("voided %t: log: got = %q, want = the replay", voided, c.log.String())
			}
		}
	})
	// source: spec/services/x402/invoices/settle_service_spec.rb:173-180
	t.Run("with an invalid authorization and a settled attempt awaiting its payment", func(t *testing.T) {
		c := newInvoicePay(t)
		c.attempt(t, settledAttempt, func(s *x402.Settlement) { s.PaymentDigest = c.digest(t) })
		authorization(c.payment)["from"] = "0x\xff"
		_, err := c.pay()
		wantPending(t, err)
	})
	// source: spec/services/x402/invoices/settle_service_spec.rb:182-196
	t.Run("with a resent payment still pending", func(t *testing.T) {
		c := newInvoicePay(t)
		c.attempt(t, func(s *x402.Settlement) { s.PaymentDigest = c.digest(t) })
		_, err := c.pay()
		wantPending(t, err)
		if n := c.fac.count("verify"); n != 0 {
			t.Errorf("verify calls: got = %d, want = 0", n)
		}
	})
	// source: spec/services/x402/invoices/settle_service_spec.rb:198-208
	t.Run("with a resent payment whose attempt failed", func(t *testing.T) {
		c := newInvoicePay(t)
		c.attempt(t, func(s *x402.Settlement) {
			s.PaymentDigest, s.Status, s.ReconcileAfter = c.digest(t), x402.SettlementStatusFailed, nil
		})
		c.fac.verify = func() (x402.VerifyResult, error) {
			return x402.VerifyResult{InvalidReason: "invalid_exact_evm_payload_signature", Response: x402.Object{}}, nil
		}
		_, err := c.pay()
		wantError(t, err, "payment: invalid_exact_evm_payload_signature")
	})
	// source: spec/services/x402/invoices/settle_service_spec.rb:222-228
	t.Run("when the facilitator is unavailable", func(t *testing.T) {
		c := newInvoicePay(t)
		c.fac.verify = func() (x402.VerifyResult, error) {
			return x402.VerifyResult{}, &x402.FacilitatorError{Kind: x402.ErrFacilitatorUnavailable, Message: "verify: HTTP 503"}
		}
		_, err := c.pay()
		var tp *x402pay.ThirdPartyError
		if !errors.As(err, &tp) || tp.Message != "unavailable_error: verify: HTTP 503" {
			t.Errorf("error: got = %v, want = a third-party unavailable_error", err)
		}
	})
	// source: spec/services/x402/invoices/settle_service_spec.rb:244-256
	t.Run("when the payment is held in another organization", func(t *testing.T) {
		c := newInvoicePay(t)
		c.attempt(t, func(s *x402.Settlement) {
			s.OrganizationID, s.PaymentDigest = core.NewID[core.OrganizationID](c.h.IDs), c.digest(t)
		})
		_, err := c.pay()
		wantError(t, err, "base: payment_already_recorded")
		if n := c.fac.count("settle"); n != 0 {
			t.Errorf("settle calls: got = %d, want = 0", n)
		}
	})
	races := []struct {
		name, source string
		racer        func(c *invoicePayCase, s *x402.Settlement)
		failed       string
	}{
		{"when another attempt wins the race", "258-275", func(_ *invoicePayCase, s *x402.Settlement) { s.PayeeAddress = evmPayout }, ""},
		{"when the same payment wins the race", "277-298", func(c *invoicePayCase, s *x402.Settlement) { s.PaymentDigest = c.digest(t) }, ""},
		{"when the pipeline refuses an invoice that has another attempt", "300-317", func(_ *invoicePayCase, s *x402.Settlement) { settledAttempt(s) }, x402pay.CodeInvoicePaymentPending},
	}
	for _, tt := range races {
		t.Run(tt.name, func(t *testing.T) {
			// source: spec/services/x402/invoices/settle_service_spec.rb:{tt.source}
			c := newInvoicePay(t)
			racer := newPendingSettlement(c.env, c.connection, evmPayer, x402.SettlementKindInvoicePayment, func(s *x402.Settlement) {
				s.InvoiceID = c.inv.ID
				tt.racer(c, s)
			})
			// The racer commits between the verify and the settle.
			c.fac.verify = func() (x402.VerifyResult, error) {
				c.h.Do(func(ctx context.Context, r port.Repos) error { return r.X402Settlements.Create(ctx, racer) })
				return x402.VerifyResult{Valid: true, Payer: evmPayer, Response: x402.Object{"isValid": true}}, nil
			}
			_, err := c.pay()
			wantPending(t, err)
			if n := c.fac.count("settle"); n != 0 {
				t.Errorf("settle calls: got = %d, want = 0", n)
			}
			if tt.failed == "" {
				return
			}
			sts := billingtest.Read(c.h, func(ctx context.Context, r port.Repos) ([]*x402.Settlement, error) {
				return r.X402Settlements.ListByInvoice(ctx, c.h.OrgID(), c.inv.ID)
			})
			i := slices.IndexFunc(sts, func(s *x402.Settlement) bool { return s.PaymentDigest == c.digest(t) })
			if i < 0 || sts[i].Status != x402.SettlementStatusFailed || reason(sts[i]) != tt.failed {
				t.Errorf("attempt: got = %v, want = failed with %s", sts, tt.failed)
			}
		})
	}
	// source: spec/services/x402/invoices/settle_service_spec.rb:319-335
	t.Run("when the finish fails", func(t *testing.T) {
		c := newInvoicePay(t)
		c.svc.WithPayments(failingPayments{})
		_, err := c.pay()
		wantPending(t, err)
		if !strings.Contains(c.log.String(), "reason=finish_failed network=eip155:84532") {
			t.Errorf("log: got = %q, want = reason=finish_failed", c.log.String())
		}
	})
	// source: spec/services/x402/invoices/settle_service_spec.rb:337-347
	t.Run("when the link was rebound before the settle", func(t *testing.T) {
		c := newInvoicePay(t)
		other := c.connection2(t)
		c.spy.onCreate = func(ctx context.Context, r port.Repos) error {
			c.spy.onCreate = nil
			inv, err := r.Invoices.Get(ctx, c.h.OrgID(), c.inv.ID)
			if err != nil {
				return err
			}
			inv.X402ConnectionID = other.ID
			return r.Invoices.Update(ctx, inv)
		}
		_, err := c.pay()
		var nf *core.NotFoundError
		if !errors.As(err, &nf) || nf.Resource != "invoice" {
			t.Errorf("error: got = %v, want = invoice_not_found", err)
		}
	})
	// source: spec/services/x402/invoices/settle_service_spec.rb:349-361
	t.Run("with settlement_pending", func(t *testing.T) {
		c := newInvoicePay(t)
		c.answer(x402.SettleResult{
			Outcome: x402.SettleOutcomeSettlementPending, ErrorReason: "settlement_pending", Network: string(baseSepolia),
			Response: x402.Object{"success": false, "errorReason": "settlement_pending"},
		}, nil)
		_, err := c.pay()
		wantPending(t, err)
		if inv := c.invoice(t); inv.PaymentStatus == core.PaymentStatusSucceeded {
			t.Errorf("invoice payment status: got = %s, want = unpaid", inv.PaymentStatus)
		}
	})
	// source: spec/services/x402/invoices/settle_service_spec.rb:363-384
	t.Run("with a Solana payment", func(t *testing.T) {
		c := newInvoicePay(t, func(inv *invoice.Invoice) { inv.TotalAmount = 1 })
		c.solana(t)
		c.fac.supported = []func() (x402.SupportedResult, error){func() (x402.SupportedResult, error) {
			return supportedWith(devnet, otherSVM), nil
		}}
		c.fac.verify = func() (x402.VerifyResult, error) {
			return x402.VerifyResult{Valid: true, Payer: svmPayer, Response: x402.Object{"isValid": true, "payer": svmPayer}}, nil
		}
		_, _ = c.pay()
		_, rs := c.fac.sent("verify")
		if len(rs) != 1 || !sameJSON(t, rs[0]["extra"], map[string]any{"feePayer": feePayer}) {
			t.Errorf("verify requirements: got = %v, want = the fee payer %s", rs, feePayer)
		}
	})
}

// failingPayments fails every x402 payment with a store error.
type failingPayments struct{}

func (failingPayments) CreateX402Payment(context.Context, core.OrganizationID, core.X402SettlementID, core.InvoiceID) (*payment.Payment, error) {
	return nil, errors.New("statement invalid")
}

// source: spec/services/x402/invoices/generate_challenge_service_spec.rb
func TestInvoiceChallenge(t *testing.T) {
	// source: spec/services/x402/invoices/generate_challenge_service_spec.rb:20-27
	t.Run("asks for the amount due on every network of the bound connection", func(t *testing.T) {
		c := newInvoicePay(t)
		rs, err := c.svc.InvoiceChallenge(c.h.Ctx, c.inv)
		if err != nil {
			t.Fatalf("InvoiceChallenge: %v", err)
		}
		got := make([]string, len(rs))
		for i, r := range rs {
			got[i] = string(r.Network) + " " + r.AmountAtomic + " " + r.PayTo
		}
		want := []string{string(baseSepolia) + " 1050000 " + evmPayout, string(devnet) + " 1050000 " + svmPayout}
		if diff := cmp.Diff(want, got); diff != "" || rs[1].Extra["feePayer"] != feePayer {
			t.Errorf("requirements (-want +got):\n%s, fee payer %v", diff, rs[1].Extra)
		}
	})
	// source: spec/services/x402/invoices/generate_challenge_service_spec.rb:29-42
	t.Run("with a partly paid invoice", func(t *testing.T) {
		c := newInvoicePay(t, func(inv *invoice.Invoice) { inv.TotalPaidAmount = 5 })
		rs, err := c.svc.InvoiceChallenge(c.h.Ctx, c.inv)
		if err != nil || rs[0].AmountAtomic != "1000000" {
			t.Errorf("got = %v %v, want = 1000000", rs, err)
		}
	})
	// source: spec/services/x402/invoices/generate_challenge_service_spec.rb:44-56
	t.Run("with a failed payment", func(t *testing.T) {
		c := newInvoicePay(t, func(inv *invoice.Invoice) { inv.PaymentStatus = core.PaymentStatusFailed })
		if _, err := c.svc.InvoiceChallenge(c.h.Ctx, c.inv); err != nil {
			t.Errorf("InvoiceChallenge: %v", err)
		}
	})
	// source: spec/services/x402/invoices/generate_challenge_service_spec.rb:58-70
	t.Run("with a paid invoice", func(t *testing.T) {
		c := newInvoicePay(t, func(inv *invoice.Invoice) { inv.PaymentStatus = core.PaymentStatusSucceeded })
		_, err := c.svc.InvoiceChallenge(c.h.Ctx, c.inv)
		var pe *x402pay.InvoicePaymentError
		if !errors.As(err, &pe) || pe.Kind != x402pay.InvoicePaymentGone || pe.Code != x402pay.CodeInvoiceNotPayable {
			t.Errorf("error: got = %v, want = gone %s", err, x402pay.CodeInvoiceNotPayable)
		}
	})
	// source: spec/services/x402/invoices/generate_challenge_service_spec.rb:72-86
	t.Run("with a pending attempt", func(t *testing.T) {
		c := newInvoicePay(t)
		c.attempt(t)
		_, err := c.svc.InvoiceChallenge(c.h.Ctx, c.inv)
		wantPending(t, err)
		if n := c.fac.count("supported"); n != 0 {
			t.Errorf("supported calls: got = %d, want = 0", n)
		}
	})
	// source: spec/services/x402/invoices/generate_challenge_service_spec.rb:88-96
	t.Run("with a deleted connection", func(t *testing.T) {
		c := newInvoicePay(t)
		if _, err := c.svc.DeleteConnection(c.h.Ctx, c.h.OrgID(), c.connection.Code); err != nil {
			t.Fatal(err)
		}
		_, err := c.svc.InvoiceChallenge(c.h.Ctx, c.inv)
		var nf *core.NotFoundError
		if !errors.As(err, &nf) || nf.Resource != "connection" {
			t.Errorf("error: got = %v, want = connection_not_found", err)
		}
	})
	// source: spec/services/x402/invoices/generate_challenge_service_spec.rb:98-112
	t.Run("with a testnet connection on an organization running on mainnet", func(t *testing.T) {
		c := newInvoicePay(t)
		c.mainnet()
		_, err := c.svc.InvoiceChallenge(c.h.Ctx, c.inv)
		wantError(t, err, "connection_code: environment_not_enabled")
		if n := c.fac.count("supported"); n != 0 {
			t.Errorf("supported calls: got = %d, want = 0", n)
		}
	})
	// source: spec/services/x402/invoices/generate_challenge_service_spec.rb:114-120
	t.Run("when CDP is unavailable", func(t *testing.T) {
		c := newInvoicePay(t)
		c.fac.supported = []func() (x402.SupportedResult, error){func() (x402.SupportedResult, error) {
			return x402.SupportedResult{}, &x402.FacilitatorError{Kind: x402.ErrFacilitatorUnavailable, Message: "supported: HTTP 503"}
		}}
		_, err := c.svc.InvoiceChallenge(c.h.Ctx, c.inv)
		var tp *x402pay.ThirdPartyError
		if !errors.As(err, &tp) {
			t.Errorf("error: got = %v, want = a third-party error", err)
		}
	})
	t.Run("refusals of the invoice", func(t *testing.T) {
		tests := []struct {
			name   string
			change func(*invoice.Invoice)
			want   string
		}{
			{"in another currency", func(inv *invoice.Invoice) { inv.Currency = money.MustCurrency("EUR") }, "base: invoice_currency_not_supported"},
		}
		for _, tt := range tests {
			c := newInvoicePay(t, tt.change)
			_, err := c.svc.InvoiceChallenge(c.h.Ctx, c.inv)
			wantError(t, err, tt.want)
		}
	})
}
