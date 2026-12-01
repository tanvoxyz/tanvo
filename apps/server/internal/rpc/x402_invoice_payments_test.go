package rpc_test

import (
	"context"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/apps/server/internal/rpctest"
	"github.com/tanvoxyz/tanvo/libs/billing/x402pay"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/payment"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/money"
	x402v1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/x402/v1"
)

// The invoice payment link setup: an invoice of 1.05 USD bound to a
// connection on Base Sepolia and Solana devnet, its customer holding an
// x402 wallet.
//
// source: spec/requests/x402/invoice_payments_controller_spec.rb:5-22
const (
	payToken    = "abababababababababababababababababababababababababababababababab"
	payTxHash   = "0xefad33f01282b3a8b18893a9eb0aecbc2fc210ffcfa7fda7ca79f14c8822963a"
	payPayer    = "0xf4a43B9cc729c9E4E139CB86808f48e3eD09Dcb2"
	payVerified = `{"isValid":true,"payer":"` + payPayer + `"}`
	paySettled  = `{"network":"eip155:84532","payer":"` + payPayer + `","success":true,"transaction":"` + payTxHash + `"}`
)

type payLinkSetup struct {
	*connSetup
	conn *x402v1.X402Connection
	cust *customer.Customer
	inv  *invoice.Invoice
}

func newPayLink(t *testing.T, opts ...func(*invoice.Invoice)) *payLinkSetup {
	t.Helper()
	c := newConnSetup(t)
	conn := c.mustCreate(t, func(b *x402v1.X402Connection_builder) {
		b.Networks = []string{"eip155:84532", "solana:EtWTRABZaYq6iMfeYKouRu166VU2xqa1"}
		b.PayoutAddresses = map[string]string{"evm": connEVM, "svm": connSVM}
	})
	p := &payLinkSetup{connSetup: c, conn: conn, cust: c.s.Fixtures.Customer()}
	p.inv = p.invoice(t, opts...)
	c.s.Fixtures.Wallet(p.cust, "0", func(w *wallet.Wallet) { w.X402Enabled = true })
	c.cdp.answer("/platform/v2/x402/verify", 200, payVerified)
	c.cdp.answer("/platform/v2/x402/settle", 200, paySettled)
	return p
}

// invoice stores the bound invoice of the payment token.
func (p *payLinkSetup) invoice(t *testing.T, opts ...func(*invoice.Invoice)) *invoice.Invoice {
	t.Helper()
	connID, err := core.ParseID[core.X402ConnectionID](p.conn.GetId())
	if err != nil {
		t.Fatal(err)
	}
	return p.s.Fixtures.StoredInvoice(p.cust, append([]func(*invoice.Invoice){func(inv *invoice.Invoice) {
		inv.Status, inv.TotalAmount, inv.X402PaymentToken, inv.X402ConnectionID = invoice.StatusFinalized, 105, new(payToken), connID
	}}, opts...)...)
}

// payment is the agent's EVM payment of 1.05 USD.
func (p *payLinkSetup) payment(nonce string) string {
	validBefore := strconv.FormatInt(p.s.Clock.Now().Unix()+60, 10)
	requirements := `{"scheme":"exact","network":"eip155:84532","amount":"1050000",
		"asset":"0x036CbD53842c5426634e7929541eC2318f3dCF7e","payTo":"` + connEVM + `",
		"maxTimeoutSeconds":60,"extra":{"name":"USDC","version":"2"}}`
	return `{"x402Version":2,"accepted":` + requirements + `,
		"payload":{"signature":"0x` + strings.Repeat("ab", 65) + `","authorization":{
			"from":"` + payPayer + `","to":"` + connEVM + `",
			"value":"1050000","validAfter":"0","validBefore":"` + validBefore + `",
			"nonce":"` + nonce + `"}}}`
}

const payNonce = "0x8568d530303a96028f64623cfc5c7bbb166c4aa2889b25bbe09e1d699193f174"

// header encodes a payment as the PAYMENT-SIGNATURE header does.
func payHeader(t *testing.T, payment string) string {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(payment), &v); err != nil {
		t.Fatal(err)
	}
	h, err := x402pay.EncodeHeader(v)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

type payAnswer struct {
	status int
	header http.Header
	body   map[string]any
}

// call calls the payment link of token, routed to the invoice's
// organization.
func (p *payLinkSetup) call(t *testing.T, method, token, signature string) payAnswer {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, p.s.URL+"/x402/invoice_payments/"+core.ScopedToken(p.inv.OrganizationID, token), nil)
	if err != nil {
		t.Fatal(err)
	}
	if signature != "-" {
		req.Header.Set("PAYMENT-SIGNATURE", signature)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	out := payAnswer{status: resp.StatusCode, header: resp.Header}
	if err := json.Unmarshal(raw, &out.body); err != nil {
		t.Fatalf("body %q: %v", raw, err)
	}
	return out
}

// challenge decodes the PAYMENT-REQUIRED header.
func (a payAnswer) challenge() x402.Object {
	return x402pay.DecodeHeader(a.header.Get("PAYMENT-REQUIRED"))
}

func sameAsJSON(t *testing.T, a, b any) bool {
	t.Helper()
	ja, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	jb, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return string(ja) == string(jb)
}

func (p *payLinkSetup) cdpCalls(path string) int {
	n := 0
	for _, c := range p.cdp.calls() {
		if strings.HasSuffix(c, path) {
			n++
		}
	}
	return n
}

// source: spec/requests/x402/invoice_payments_controller_spec.rb:24-47
func TestX402InvoicePaymentChallenge(t *testing.T) {
	p := newPayLink(t)
	got := p.call(t, http.MethodGet, payToken, "-")
	if got.status != http.StatusPaymentRequired {
		t.Fatalf("status: got = %d %v, want = 402", got.status, got.body)
	}
	ch := got.challenge()
	resource := map[string]any{
		"url": rpctest.APIURL + "/x402/invoice_payments/" + core.ScopedToken(p.inv.OrganizationID, payToken), "description": "Invoice " + p.inv.Number, "mimeType": "application/json",
	}
	if !sameAsJSON(t, ch["resource"], resource) || ch["x402Version"] != json.Number("2") {
		t.Errorf("challenge: got = %v, want = version 2 on %v", ch, resource)
	}
	accepts, _ := ch["accepts"].([]any)
	if len(accepts) != 2 {
		t.Fatalf("accepts: got = %v, want = two requirements", ch["accepts"])
	}
	for _, a := range accepts {
		if a.(map[string]any)["amount"] != "1050000" {
			t.Errorf("amount: got = %v, want = 1050000", a)
		}
	}
	if evm := accepts[0].(map[string]any); evm["network"] != "eip155:84532" || evm["payTo"] != connEVM {
		t.Errorf("evm requirement: got = %v, want = Base Sepolia to %s", evm, connEVM)
	}
	if !sameAsJSON(t, got.body, ch) {
		t.Errorf("body: got = %v, want = the challenge %v", got.body, ch)
	}
}

func TestX402InvoicePaymentChallengeRefusals(t *testing.T) {
	tests := []struct {
		name, source string
		setup        func(t *testing.T, p *payLinkSetup)
		token        string
		status       int
		body         map[string]any
	}{
		{"with an unknown token", "49-58", nil, strings.Repeat("cd", 32), 404, map[string]any{"code": "invoice_not_found"}},
		{"with a null byte in the token", "60-69", nil, "ab%00cd", 404, map[string]any{"code": "invoice_not_found"}},
		{"with a paid invoice", "91-107", func(t *testing.T, p *payLinkSetup) {
			p.change(t, func(inv *invoice.Invoice) { inv.PaymentStatus = core.PaymentStatusSucceeded })
		}, payToken, 410, map[string]any{"status": json.Number("410"), "error": "Gone", "code": "invalid_invoice_status_or_payment_status"}},
		{"with a voided invoice", "109-119", func(t *testing.T, p *payLinkSetup) {
			p.change(t, func(inv *invoice.Invoice) { inv.Status = invoice.StatusVoided })
		}, payToken, 410, map[string]any{"code": "invalid_invoice_status_or_payment_status"}},
		{"with nothing left to pay", "121-136", func(t *testing.T, p *payLinkSetup) {
			p.change(t, func(inv *invoice.Invoice) { inv.TotalPaidAmount = 105 })
		}, payToken, 410, map[string]any{"code": "invalid_invoice_status_or_payment_status"}},
		{
			"with a pending attempt", "138-148", func(t *testing.T, p *payLinkSetup) { p.pendingAttempt(t, "") },
			payToken, 409,
			map[string]any{"status": json.Number("409"), "error": "Conflict", "code": "invoice_payment_pending"},
		},
		{"with a non-USD invoice", "150-161", func(t *testing.T, p *payLinkSetup) {
			p.change(t, func(inv *invoice.Invoice) { inv.Currency = money.MustCurrency("EUR") })
		}, payToken, 422, map[string]any{"error_details": map[string]any{"base": []any{"invoice_currency_not_supported"}}}},
		{
			"without an x402 wallet", "163-172", func(t *testing.T, p *payLinkSetup) { p.noX402Wallet(t) },
			payToken, 422,
			map[string]any{"error_details": map[string]any{"base": []any{"wallet_not_x402_enabled"}}},
		},
		{"with a deleted connection", "174-189", func(t *testing.T, p *payLinkSetup) {
			p.update(t, p.conn.GetId(), func(c *x402.Connection) { c.DeletedAt = new(p.s.Clock.Now()) })
		}, payToken, 404, map[string]any{"code": "connection_not_found"}},
		{
			"with a testnet connection on an organization running on mainnet", "191-202", func(t *testing.T, p *payLinkSetup) { p.mainnet(t, true) },
			payToken, 422,
			map[string]any{"error_details": map[string]any{"connection_code": []any{"environment_not_enabled"}}},
		},
		{"when CDP is unavailable", "204-218", func(_ *testing.T, p *payLinkSetup) {
			p.cdp.answer("/platform/v2/x402/supported", 503, `{"errorType":"unavailable"}`)
		}, payToken, 422, map[string]any{"code": "third_party_error"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Logf("source: spec/requests/x402/invoice_payments_controller_spec.rb:%s", tt.source)
			p := newPayLink(t)
			if tt.setup != nil {
				tt.setup(t, p)
			}
			p.cdp.calls()
			got := p.call(t, http.MethodGet, tt.token, "-")
			if got.status != tt.status {
				t.Errorf("status: got = %d %v, want = %d", got.status, got.body, tt.status)
			}
			for k, v := range tt.body {
				if !sameAsJSON(t, got.body[k], v) {
					t.Errorf("%s: got = %v, want = %v", k, got.body[k], v)
				}
			}
			if h := got.header.Get("PAYMENT-REQUIRED"); h != "" {
				t.Errorf("PAYMENT-REQUIRED: got = %q, want = none", h)
			}
			if tt.status != 422 || tt.body["code"] == nil {
				if n := p.cdpCalls("/supported"); n != 0 {
					t.Errorf("supported calls: got = %d, want = 0", n)
				}
			}
		})
	}
	// source: spec/requests/x402/invoice_payments_controller_spec.rb:204-218
	t.Run("names the facilitator failure", func(t *testing.T) {
		p := newPayLink(t)
		p.cdp.answer("/platform/v2/x402/supported", 503, `{"errorType":"unavailable"}`)
		got := p.call(t, http.MethodGet, payToken, "-")
		details, _ := got.body["error_details"].(map[string]any)
		if details["third_party"] != "coinbase_cdp" || !strings.HasPrefix(details["thirdparty_error"].(string), "unavailable_error: ") {
			t.Errorf("error_details: got = %v, want = coinbase_cdp unavailable_error", details)
		}
	})
}

// change stores changes to the invoice.
func (p *payLinkSetup) change(t *testing.T, fn func(*invoice.Invoice)) {
	t.Helper()
	if err := p.s.Store.InTx(t.Context(), func(ctx context.Context, r port.Repos) error {
		inv, err := r.Invoices.Get(ctx, p.s.Org.ID, p.inv.ID)
		if err != nil {
			return err
		}
		fn(inv)
		return r.Invoices.Update(ctx, inv)
	}); err != nil {
		t.Fatal(err)
	}
}

// noX402Wallet turns the customer's wallets off x402.
func (p *payLinkSetup) noX402Wallet(t *testing.T) {
	t.Helper()
	if err := p.s.Store.InTx(t.Context(), func(ctx context.Context, r port.Repos) error {
		ws, err := r.Wallets.ListActiveForApplication(ctx, p.s.Org.ID, p.cust.ID)
		if err != nil {
			return err
		}
		for _, w := range ws {
			w.X402Enabled = false
			if err := r.Wallets.Update(ctx, w); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// pendingAttempt stores a pending settlement of the invoice; digest ""
// is one of its own.
func (p *payLinkSetup) pendingAttempt(t *testing.T, digest string) {
	t.Helper()
	p.attempt(t, x402.SettlementStatusPending, digest)
}

func (p *payLinkSetup) attempt(t *testing.T, status x402.SettlementStatus, digest string) {
	t.Helper()
	connID, err := core.ParseID[core.X402ConnectionID](p.conn.GetId())
	if err != nil {
		t.Fatal(err)
	}
	now := p.s.Clock.Now()
	id := core.NewID[core.X402SettlementID](p.s.Fixtures.IDs)
	if digest == "" {
		digest = id.String()
	}
	at := now.Add(5 * time.Minute)
	st := &x402.Settlement{
		ID: id, OrganizationID: p.s.Org.ID, ConnectionID: connID, InvoiceID: p.inv.ID,
		Kind: x402.SettlementKindInvoicePayment, Status: status, SettledBy: x402.SettledByTanvo,
		Network: "eip155:84532", Asset: "0x036CbD53842c5426634e7929541eC2318f3dCF7e", PayerAddress: payPayer, PayeeAddress: connEVM,
		SettledAmountAtomic: big.NewInt(1_050_000), SettledAmountCents: 105, PaymentDigest: digest, Payload: x402.Object{},
		CreatedAt: now, UpdatedAt: now,
	}
	if status == x402.SettlementStatusPending {
		st.ReconcileAfter = &at
	} else {
		st.TransactionHash = new(payTxHash)
	}
	st.Normalize()
	if err := p.s.Store.InTx(t.Context(), func(ctx context.Context, r port.Repos) error {
		return r.X402Settlements.Create(ctx, st)
	}); err != nil {
		t.Fatal(err)
	}
}

// source: spec/requests/x402/invoice_payments_controller_spec.rb:221-230
func TestX402InvoicePaymentPostWithoutPayment(t *testing.T) {
	p := newPayLink(t)
	got := p.call(t, http.MethodPost, payToken, "-")
	if accepts, _ := got.challenge()["accepts"].([]any); got.status != http.StatusPaymentRequired || len(accepts) != 2 {
		t.Errorf("got = %d %v, want = 402 with two requirements", got.status, got.body)
	}
}

// source: spec/requests/x402/invoice_payments_controller_spec.rb:232-532
func TestX402InvoicePaymentPay(t *testing.T) {
	receipt := map[string]any{"success": true, "transaction": payTxHash, "network": "eip155:84532", "payer": payPayer}
	// source: spec/requests/x402/invoice_payments_controller_spec.rb:258-281
	t.Run("answers the receipt and pays the invoice", func(t *testing.T) {
		p := newPayLink(t)
		got := p.call(t, http.MethodPost, payToken, payHeader(t, p.payment(payNonce)))
		if got.status != http.StatusOK || !sameAsJSON(t, got.body, receipt) {
			t.Fatalf("got = %d %v, want = 200 %v", got.status, got.body, receipt)
		}
		if h := x402pay.DecodeHeader(got.header.Get("PAYMENT-RESPONSE")); !sameAsJSON(t, h, receipt) {
			t.Errorf("PAYMENT-RESPONSE: got = %v, want = %v", h, receipt)
		}
		inv, ps := p.stored(t)
		if inv.PaymentStatus != core.PaymentStatusSucceeded || inv.TotalPaidAmount != 105 {
			t.Errorf("invoice: got = %s paid %d, want = succeeded paid 105", inv.PaymentStatus, inv.TotalPaidAmount)
		}
		if len(ps) != 1 || ps[0].Kind != payment.KindX402 || ps[0].Amount != 105 {
			t.Errorf("payments: got = %v, want = one x402 payment of 105", ps)
		}
	})
	// source: spec/requests/x402/invoice_payments_controller_spec.rb:283-299
	t.Run("with a GET", func(t *testing.T) {
		p := newPayLink(t)
		got := p.call(t, http.MethodGet, payToken, payHeader(t, p.payment(payNonce)))
		want := map[string]any{"status": json.Number("405"), "error": "Method Not Allowed", "code": "payment_requires_post"}
		if got.status != http.StatusMethodNotAllowed || got.header.Get("Allow") != "POST" || !sameAsJSON(t, got.body, want) {
			t.Errorf("got = %d %v Allow %q, want = 405 %v Allow POST", got.status, got.body, got.header.Get("Allow"), want)
		}
		if n := p.cdpCalls("/verify"); n != 0 {
			t.Errorf("verify calls: got = %d, want = 0", n)
		}
	})
	// source: spec/requests/x402/invoice_payments_controller_spec.rb:301-321
	t.Run("with a resent payment", func(t *testing.T) {
		p := newPayLink(t)
		h := payHeader(t, p.payment(payNonce))
		p.call(t, http.MethodPost, payToken, h)
		got := p.call(t, http.MethodPost, payToken, h)
		if r := x402pay.DecodeHeader(got.header.Get("PAYMENT-RESPONSE")); !sameAsJSON(t, r, receipt) {
			t.Errorf("receipt: got = %d %v, want = %v", got.status, got.body, receipt)
		}
		if n := p.cdpCalls("/settle"); n != 1 {
			t.Errorf("settle calls: got = %d, want = 1", n)
		}
		if _, ps := p.stored(t); len(ps) != 1 {
			t.Errorf("payments: got = %d, want = 1", len(ps))
		}
	})
	// source: spec/requests/x402/invoice_payments_controller_spec.rb:323-357
	t.Run("with a resent payment after a void", func(t *testing.T) {
		p := newPayLink(t, func(inv *invoice.Invoice) { inv.Status = invoice.StatusVoided })
		payment := p.payment(payNonce)
		digest, err := x402.ComputeDigest(x402pay.DecodeHeader(payHeader(t, payment)), "eip155:84532", "0x036CbD53842c5426634e7929541eC2318f3dCF7e")
		if err != nil {
			t.Fatal(err)
		}
		p.attempt(t, x402.SettlementStatusSettled, digest)
		p.cdp.calls()
		got := p.call(t, http.MethodPost, payToken, payHeader(t, payment))
		if got.status != http.StatusOK || !sameAsJSON(t, got.body, receipt) {
			t.Errorf("got = %d %v, want = 200 %v", got.status, got.body, receipt)
		}
		if calls := p.cdp.calls(); len(calls) != 0 {
			t.Errorf("CDP calls: got = %v, want = none", calls)
		}
		other := p.call(t, http.MethodPost, payToken, payHeader(t, p.payment("0x"+strings.Repeat("11", 32))))
		if other.status != http.StatusGone {
			t.Errorf("another payment: got = %d %v, want = 410", other.status, other.body)
		}
	})
	tests := []struct {
		name, source string
		setup        func(t *testing.T, p *payLinkSetup)
		header       func(t *testing.T, p *payLinkSetup) string
		status       int
		body         map[string]any
		verifies     bool
	}{
		{"with a payment a paid invoice never received", "359-373", func(t *testing.T, p *payLinkSetup) {
			p.change(t, func(inv *invoice.Invoice) { inv.PaymentStatus = core.PaymentStatusSucceeded })
		}, nil, 410, map[string]any{"code": "invalid_invoice_status_or_payment_status"}, false},
		{"with settlement_pending", "398-414", func(_ *testing.T, p *payLinkSetup) {
			p.cdp.answer("/platform/v2/x402/settle", 200, `{"success":false,"errorReason":"settlement_pending","network":"eip155:84532","payer":"`+payPayer+`","transaction":""}`)
		}, nil, 409, map[string]any{"code": "invoice_payment_pending"}, true},
		{"with a facilitator rejection", "416-432", func(_ *testing.T, p *payLinkSetup) {
			p.cdp.answer("/platform/v2/x402/verify", 200, `{"isValid":false,"invalidReason":"invalid_exact_evm_payload_signature","payer":"`+payPayer+`"}`)
		}, nil, 402, map[string]any{"error": "invalid_exact_evm_payload_signature"}, true},
		{"when the facilitator is unavailable", "434-448", func(_ *testing.T, p *payLinkSetup) {
			p.cdp.answer("/platform/v2/x402/verify", 503, `{"errorType":"internal_server_error"}`)
		}, nil, 422, map[string]any{"code": "third_party_error"}, true},
		{"with a blank payment header", "450-459", nil, func(*testing.T, *payLinkSetup) string { return "" }, 402, map[string]any{"error": nil}, false},
		{"with a malformed payment header", "461-470", nil, func(*testing.T, *payLinkSetup) string { return "%%%" }, 402, map[string]any{"error": "invalid_payment"}, false},
		{"with a pending attempt", "472-481", func(t *testing.T, p *payLinkSetup) { p.pendingAttempt(t, "") }, nil, 409, map[string]any{"code": "invoice_payment_pending"}, false},
		{"with a non-USD invoice", "483-495", func(t *testing.T, p *payLinkSetup) {
			p.change(t, func(inv *invoice.Invoice) { inv.Currency = money.MustCurrency("EUR") })
		}, nil, 422, map[string]any{"error_details": map[string]any{"base": []any{"invoice_currency_not_supported"}}}, false},
		{
			"without an x402 wallet", "497-507", func(t *testing.T, p *payLinkSetup) { p.noX402Wallet(t) },
			nil, 422,
			map[string]any{"error_details": map[string]any{"base": []any{"wallet_not_x402_enabled"}}},
			false,
		},
		{
			"with a testnet connection on an organization running on mainnet", "509-520", func(t *testing.T, p *payLinkSetup) { p.mainnet(t, true) },
			nil, 422,
			map[string]any{"error_details": map[string]any{"connection_code": []any{"environment_not_enabled"}}},
			false,
		},
		{"with a deleted connection", "522-531", func(t *testing.T, p *payLinkSetup) {
			p.update(t, p.conn.GetId(), func(c *x402.Connection) { c.DeletedAt = new(p.s.Clock.Now()) })
		}, nil, 404, map[string]any{"code": "connection_not_found"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Logf("source: spec/requests/x402/invoice_payments_controller_spec.rb:%s", tt.source)
			p := newPayLink(t)
			if tt.setup != nil {
				tt.setup(t, p)
			}
			p.cdp.calls()
			h := payHeader(t, p.payment(payNonce))
			if tt.header != nil {
				h = tt.header(t, p)
			}
			got := p.call(t, http.MethodPost, payToken, h)
			if got.status != tt.status {
				t.Errorf("status: got = %d %v, want = %d", got.status, got.body, tt.status)
			}
			for k, v := range tt.body {
				if !sameAsJSON(t, got.body[k], v) {
					t.Errorf("%s: got = %v, want = %v", k, got.body[k], v)
				}
			}
			if got.status == http.StatusPaymentRequired && !sameAsJSON(t, got.body, got.challenge()) {
				t.Errorf("challenge: got = %v, want = the body %v", got.challenge(), got.body)
			}
			if got.status != http.StatusOK && got.header.Get("PAYMENT-RESPONSE") != "" {
				t.Errorf("PAYMENT-RESPONSE: got = %q, want = none", got.header.Get("PAYMENT-RESPONSE"))
			}
			if verified := slices.ContainsFunc(p.cdp.calls(), func(c string) bool { return strings.HasSuffix(c, "/verify") }); verified != tt.verifies {
				t.Errorf("verified: got = %t, want = %t", verified, tt.verifies)
			}
		})
	}
}

// stored returns the invoice and its payments.
func (p *payLinkSetup) stored(t *testing.T) (*invoice.Invoice, []*payment.Payment) {
	t.Helper()
	var inv *invoice.Invoice
	var ps []*payment.Payment
	if err := p.s.Store.InTx(t.Context(), func(ctx context.Context, r port.Repos) error {
		var err error
		if inv, err = r.Invoices.Get(ctx, p.s.Org.ID, p.inv.ID); err != nil {
			return err
		}
		ps, err = r.Payments.ListByPayable(ctx, p.s.Org.ID, payment.InvoicePayable(p.inv.ID))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return inv, ps
}
