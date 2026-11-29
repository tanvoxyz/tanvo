package x402pay_test

import (
	"context"
	"regexp"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/x402pay"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// heldToken is the payment token of an invoice already bound.
const heldToken = "abababababababababababababababababababababababababababababababab"

var tokenPattern = regexp.MustCompile(`\A[0-9a-f]{64}\z`)

// linkEnv is a customer with an x402-enabled wallet and a testnet
// connection.
type linkEnv struct {
	*env
	customer *customer.Customer
	wallet   *wallet.Wallet
	conn     *x402.Connection
}

func newLinkEnv(t *testing.T) *linkEnv {
	t.Helper()
	e := newEnv(t, now)
	c := e.h.Customer()
	w := e.h.Wallet(c, "10", func(w *wallet.Wallet) { w.X402Enabled = true })
	return &linkEnv{env: e, customer: c, wallet: w, conn: e.connection([]x402.Network{baseSepolia}, map[x402.Family]string{x402.FamilyEVM: evmPayout})}
}

// invoice stores a finalized USD invoice of 1,000 cents of the customer.
func (e *linkEnv) invoice(opts ...func(*invoice.Invoice)) *invoice.Invoice {
	return e.h.StoredInvoice(e.customer, append([]func(*invoice.Invoice){func(inv *invoice.Invoice) {
		inv.Status, inv.TotalAmount = invoice.StatusFinalized, 1_000
	}}, opts...)...)
}

// boundTo binds the invoice to c with heldToken.
func boundTo(c *x402.Connection) func(*invoice.Invoice) {
	return func(inv *invoice.Invoice) { inv.X402ConnectionID, inv.X402PaymentToken = c.ID, new(heldToken) }
}

func (e *linkEnv) mint(inv *invoice.Invoice, code string) (*invoice.Invoice, error) {
	return e.svc.MintPaymentLink(e.h.Ctx, e.h.OrgID(), inv.ID, code)
}

func (e *linkEnv) reload(inv *invoice.Invoice) *invoice.Invoice {
	e.t.Helper()
	var got *invoice.Invoice
	e.h.Do(func(ctx context.Context, r port.Repos) error {
		var err error
		got, err = r.Invoices.Get(ctx, inv.OrganizationID, inv.ID)
		return err
	})
	return got
}

// wantBinding fails unless inv is bound to c with token, or a fresh
// token when token is "".
func (e *linkEnv) wantBinding(t *testing.T, inv *invoice.Invoice, c core.X402ConnectionID, token string) {
	t.Helper()
	got := e.reload(inv)
	if got.X402ConnectionID != c {
		t.Errorf("connection: got = %v, want = %v", got.X402ConnectionID, c)
	}
	switch {
	case got.X402PaymentToken == nil:
		t.Errorf("token: got = nil, want = %q", token)
	case token == "" && (*got.X402PaymentToken == heldToken || !tokenPattern.MatchString(*got.X402PaymentToken)):
		t.Errorf("token: got = %q, want = a new 64-digit hex token", *got.X402PaymentToken)
	case token != "" && *got.X402PaymentToken != token:
		t.Errorf("token: got = %q, want = %q", *got.X402PaymentToken, token)
	}
}

// wantUnbound fails unless inv still has no token.
func (e *linkEnv) wantUnbound(t *testing.T, inv *invoice.Invoice) {
	t.Helper()
	if got := e.reload(inv); got.X402PaymentToken != nil || !got.X402ConnectionID.IsZero() {
		t.Errorf("binding: got = %v %v, want = none", got.X402ConnectionID, *got.X402PaymentToken)
	}
}

// source: spec/services/x402/invoices/mint_payment_link_service_spec.rb
func TestMintPaymentLink(t *testing.T) {
	t.Parallel()
	// source: spec/services/x402/invoices/mint_payment_link_service_spec.rb:16-23
	t.Run("binds a new token to the connection", func(t *testing.T) {
		t.Parallel()
		e := newLinkEnv(t)
		inv := e.invoice()
		got, err := e.mint(inv, e.conn.Code)
		if err != nil {
			t.Fatalf("MintPaymentLink: %v", err)
		}
		if got.ID != inv.ID || got.X402PaymentToken == nil {
			t.Errorf("invoice: got = %v %v, want = %v with a token", got.ID, got.X402PaymentToken, inv.ID)
		}
		e.wantBinding(t, inv, e.conn.ID, "")
		if *e.reload(inv).X402PaymentToken != *got.X402PaymentToken {
			t.Errorf("returned token: got = %q, want = the stored one", *got.X402PaymentToken)
		}
	})
	// source: spec/services/x402/invoices/mint_payment_link_service_spec.rb:25-34
	t.Run("when the invoice is bound to the connection", func(t *testing.T) {
		t.Parallel()
		e := newLinkEnv(t)
		inv := e.invoice(boundTo(e.conn))
		if _, err := e.mint(inv, e.conn.Code); err != nil {
			t.Fatalf("MintPaymentLink: %v", err)
		}
		e.wantBinding(t, inv, e.conn.ID, heldToken)
	})
	// source: spec/services/x402/invoices/mint_payment_link_service_spec.rb:36-63
	for _, deleted := range []bool{false, true} {
		name := "when the invoice is bound to another connection"
		if deleted {
			name = "when the invoice is bound to a discarded connection"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newLinkEnv(t)
			other := e.connection([]x402.Network{baseSepolia}, map[x402.Family]string{x402.FamilyEVM: evmPayout})
			inv := e.invoice(boundTo(other))
			if deleted {
				if _, err := e.svc.DeleteConnection(e.h.Ctx, e.h.OrgID(), other.Code); err != nil {
					t.Fatalf("DeleteConnection: %v", err)
				}
			}
			if _, err := e.mint(inv, e.conn.Code); err != nil {
				t.Fatalf("MintPaymentLink: %v", err)
			}
			e.wantBinding(t, inv, e.conn.ID, "")
		})
	}
	// source: spec/services/x402/invoices/mint_payment_link_service_spec.rb:65-95
	t.Run("when the organization moved to mainnet", func(t *testing.T) {
		t.Parallel()
		e := newLinkEnv(t)
		testnet := e.conn
		e.mainnet()
		main := e.connection([]x402.Network{x402.NetworkBase}, map[x402.Family]string{x402.FamilyEVM: evmPayout})
		inv := e.invoice(boundTo(testnet))
		if _, err := e.mint(inv, main.Code); err != nil {
			t.Fatalf("MintPaymentLink: %v", err)
		}
		e.wantBinding(t, inv, main.ID, "")

		// with the testnet connection code
		held := e.invoice(boundTo(main))
		_, err := e.mint(held, testnet.Code)
		wantError(t, err, "connection_code: environment_not_enabled")
		e.wantBinding(t, held, main.ID, heldToken)
	})
	// source: spec/services/x402/invoices/mint_payment_link_service_spec.rb:97-121
	for _, deleted := range []bool{false, true} {
		name := "when the organization moved back to testnet"
		if deleted {
			name += " with the mainnet connection deleted"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newLinkEnv(t)
			e.mainnet()
			main := e.connection([]x402.Network{x402.NetworkBase}, map[x402.Family]string{x402.FamilyEVM: evmPayout})
			e.h.Do(func(ctx context.Context, r port.Repos) error {
				o, err := r.Organizations.Get(ctx, e.h.OrgID())
				if err != nil {
					return err
				}
				o.X402Mainnet = false
				return r.Organizations.Update(ctx, o)
			})
			inv := e.invoice(boundTo(main))
			if deleted {
				if _, err := e.svc.DeleteConnection(e.h.Ctx, e.h.OrgID(), main.Code); err != nil {
					t.Fatalf("DeleteConnection: %v", err)
				}
			}
			_, err := e.mint(inv, e.conn.Code)
			wantError(t, err, "connection_code: invoice_bound_to_mainnet")
			e.wantBinding(t, inv, main.ID, heldToken)
		})
	}
	// source: spec/services/x402/invoices/mint_payment_link_service_spec.rb:136-196
	t.Run("refusals", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name string
			code func(e *linkEnv) string
			opts []func(*invoice.Invoice)
			want string
		}{
			{name: "without a connection code", code: func(*linkEnv) string { return "" }, want: "connection_code: value_is_mandatory"},
			{name: "with a blank connection code", code: func(*linkEnv) string { return "  " }, want: "connection_code: value_is_mandatory"},
			{name: "with an unknown connection code", code: func(*linkEnv) string { return "unknown" }, want: "connection_not_found"},
			{name: "with a discarded connection", code: func(e *linkEnv) string {
				if _, err := e.svc.DeleteConnection(e.h.Ctx, e.h.OrgID(), e.conn.Code); err != nil {
					e.t.Fatalf("DeleteConnection: %v", err)
				}
				return e.conn.Code
			}, want: "connection_not_found"},
			{name: "with a non-USD invoice", opts: []func(*invoice.Invoice){func(inv *invoice.Invoice) { inv.Currency = money.MustCurrency("EUR") }}, want: "base: invoice_currency_not_supported"},
			{name: "when the invoice was voided", opts: []func(*invoice.Invoice){func(inv *invoice.Invoice) { inv.Status = invoice.StatusVoided }}, want: "base: invalid_invoice_status_or_payment_status"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				e := newLinkEnv(t)
				inv := e.invoice(tc.opts...)
				code := e.conn.Code
				if tc.code != nil {
					code = tc.code(e)
				}
				_, err := e.mint(inv, code)
				wantError(t, err, tc.want)
				e.wantUnbound(t, inv)
			})
		}
	})
	// source: spec/requests/api/v1/invoices_controller_spec.rb:1460-1468
	t.Run("with an invoice of another organization", func(t *testing.T) {
		t.Parallel()
		e := newLinkEnv(t)
		_, err := e.svc.MintPaymentLink(e.h.Ctx, e.h.OrgID(), core.NewID[core.InvoiceID](e.h.IDs), e.conn.Code)
		wantError(t, err, "invoice_not_found")
	})
	// source: spec/services/x402/invoices/mint_payment_link_service_spec.rb:198-217
	t.Run("with a pending x402 attempt", func(t *testing.T) {
		t.Parallel()
		e := newLinkEnv(t)
		other := e.connection([]x402.Network{baseSepolia}, map[x402.Family]string{x402.FamilyEVM: evmPayout})
		inv := e.invoice(boundTo(e.conn))
		invoicePayment(t, e.env, e.conn, inv)
		_, err := e.mint(inv, other.Code)
		wantError(t, err, "base: invoice_payment_pending")
		e.wantBinding(t, inv, e.conn.ID, heldToken)
	})
	// source: spec/services/x402/invoices/mint_payment_link_service_spec.rb:219-223
	t.Run("with a failed x402 attempt", func(t *testing.T) {
		t.Parallel()
		e := newLinkEnv(t)
		inv := e.invoice()
		invoicePayment(t, e.env, e.conn, inv, func(s *x402.Settlement) { s.Status, s.ReconcileAfter = x402.SettlementStatusFailed, nil })
		if _, err := e.mint(inv, e.conn.Code); err != nil {
			t.Fatalf("MintPaymentLink: %v", err)
		}
	})
}

// source: spec/models/invoice_spec.rb x402_payment_refusal
func TestInvoicePaymentRefusal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(e *linkEnv) *invoice.Invoice
		want  string
	}{
		{name: "payable", setup: func(e *linkEnv) *invoice.Invoice { return e.invoice() }},
		{name: "draft", setup: func(e *linkEnv) *invoice.Invoice {
			return e.invoice(func(inv *invoice.Invoice) { inv.Status = invoice.StatusDraft })
		}, want: x402pay.CodeInvoiceNotPayable},
		{name: "paid", setup: func(e *linkEnv) *invoice.Invoice {
			return e.invoice(func(inv *invoice.Invoice) { inv.PaymentStatus = core.PaymentStatusSucceeded })
		}, want: x402pay.CodeInvoiceNotPayable},
		{name: "nothing due", setup: func(e *linkEnv) *invoice.Invoice {
			return e.invoice(func(inv *invoice.Invoice) { inv.TotalPaidAmount = 1_000 })
		}, want: x402pay.CodeInvoiceNotPayable},
		{name: "not USD", setup: func(e *linkEnv) *invoice.Invoice {
			return e.invoice(func(inv *invoice.Invoice) { inv.Currency = money.MustCurrency("EUR") })
		}, want: "invoice_currency_not_supported"},
		{name: "no x402 wallet", setup: func(e *linkEnv) *invoice.Invoice {
			c := e.h.Customer()
			e.h.Wallet(c, "10")
			return e.h.StoredInvoice(c, func(inv *invoice.Invoice) { inv.Status, inv.TotalAmount = invoice.StatusFinalized, 1_000 })
		}, want: "wallet_not_x402_enabled"},
		{name: "settled attempt with no payment", setup: func(e *linkEnv) *invoice.Invoice {
			inv := e.invoice()
			invoicePayment(e.t, e.env, e.conn, inv, settledAttempt)
			return inv
		}, want: "invoice_payment_pending"},
		{name: "credit invoice of an x402 purchase", setup: func(e *linkEnv) *invoice.Invoice {
			inv := e.invoice(func(inv *invoice.Invoice) { inv.Type = invoice.TypeCredit })
			e.h.InboundTransaction(e.wallet, wallet.TransactionStatusPurchased, "10", func(wt *wallet.Transaction) {
				wt.Source, wt.InvoiceID = wallet.TransactionSourceX402, inv.ID
			})
			return inv
		}, want: "invoice_payment_pending"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newLinkEnv(t)
			inv := tc.setup(e)
			var got string
			e.h.Do(func(ctx context.Context, r port.Repos) error {
				var err error
				got, err = x402pay.InvoicePaymentRefusal(ctx, r, inv)
				return err
			})
			if got != tc.want {
				t.Errorf("InvoicePaymentRefusal() = got = %q, want = %q", got, tc.want)
			}
		})
	}
}
