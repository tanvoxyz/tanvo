package rpc_test

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/tanvoxyz/tanvo/apps/server/internal/rpctest"
	"github.com/tanvoxyz/tanvo/libs/auth"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/permission"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/money"
)

var x402LinkPattern = regexp.MustCompile(`\A` + regexp.QuoteMeta(rpctest.APIURL) + `/x402/invoice_payments/[0-9a-f-]{36}\.[0-9a-f]{64}\z`)

// source: spec/requests/api/v1/invoices_controller_spec.rb:1397-1497
func TestGenerateInvoiceX402PaymentURL(t *testing.T) {
	t.Parallel()
	g := newGateSetup(t)
	g.connect(t)
	c := g.s.Fixtures.Customer()
	g.s.Fixtures.Wallet(c, "10", func(w *wallet.Wallet) { w.X402Enabled = true })
	payable := func(opts ...func(*invoice.Invoice)) string {
		return g.s.Fixtures.StoredInvoice(c, append([]func(*invoice.Invoice){func(inv *invoice.Invoice) {
			inv.Status, inv.TotalAmount = invoice.StatusFinalized, 1_000
		}}, opts...)...).ID.String()
	}
	path := func(id string) string { return "/v1/invoices/" + id + ":generate_x402_payment_url" }

	// source: spec/requests/api/v1/invoices_controller_spec.rb:1411-1420
	t.Run("returns the payment url bound to the connection", func(t *testing.T) {
		id := payable()
		status, out := g.s.REST(t, g.s.APIKey, http.MethodPost, path(id), `{"connection_code":"`+g.connection.Code+`"}`)
		if status != http.StatusOK {
			t.Fatalf("got = %d %s, want = 200", status, out)
		}
		var got struct {
			InvoiceID          string `json:"invoice_id"`
			X402ConnectionCode string `json:"x402_connection_code"`
			X402PaymentURL     string `json:"x402_payment_url"`
		}
		if err := json.Unmarshal(out, &got); err != nil {
			t.Fatal(err)
		}
		if got.InvoiceID != id || got.X402ConnectionCode != g.connection.Code || !x402LinkPattern.MatchString(got.X402PaymentURL) {
			t.Errorf("got = %+v, want = %s %s and a payment link", got, id, g.connection.Code)
		}
		status, out = g.s.REST(t, g.s.APIKey, http.MethodGet, "/v1/invoices/"+id, nil)
		if status != http.StatusOK || !strings.Contains(string(out), `"x402_payment_url":"`+got.X402PaymentURL+`"`) {
			t.Errorf("invoice: got = %d %s, want = the payment link %s", status, out, got.X402PaymentURL)
		}
	})
	tests := []struct {
		name, source string
		id           func() string
		body         string
		status       int
		want         string
	}{
		{"with an unknown invoice", "spec/requests/api/v1/invoices_controller_spec.rb:1460-1468", missingInvoice, `{"connection_code":"coinbase_cdp_1"}`, http.StatusNotFound, "invoice_not_found"},
		{"without a connection code", "spec/requests/api/v1/invoices_controller_spec.rb:1480-1489", func() string { return payable() }, `{}`, http.StatusBadRequest, "value_is_mandatory"},
		{"with an unknown connection code", "spec/requests/api/v1/invoices_controller_spec.rb:1491-1499", func() string { return payable() }, `{"connection_code":"unknown"}`, http.StatusNotFound, "connection_not_found"},
		{"with a non-USD invoice", "spec/requests/api/v1/invoices_controller_spec.rb:1501-1510", func() string {
			return payable(func(inv *invoice.Invoice) { inv.Currency = money.MustCurrency("EUR") })
		}, `{"connection_code":"coinbase_cdp_1"}`, http.StatusBadRequest, "invoice_currency_not_supported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Logf("source: %s", tt.source)
			status, out := g.s.REST(t, g.s.APIKey, http.MethodPost, path(tt.id()), tt.body)
			if status != tt.status || !strings.Contains(string(out), tt.want) {
				t.Errorf("got = %d %s, want = %d with %q", status, out, tt.status, tt.want)
			}
		})
	}
	// source: spec/requests/api/v1/invoices_controller_spec.rb:1409
	t.Run("requires API permission invoice write", func(t *testing.T) {
		d := auth.Deps{Tx: g.s.Store, Clock: g.s.Clock, IDs: core.UUIDv7Generator{}, Rand: rand.Reader}
		key := func(level permission.Level) rpctest.Credential {
			k, err := auth.NewAPIKeys(d, nil).Create(t.Context(), g.s.Org.ID, nil, map[permission.APIResource]permission.Level{permission.APIResourceInvoice: level})
			if err != nil {
				t.Fatal(err)
			}
			return rpctest.Credential{Token: k.Secret}
		}
		body := `{"connection_code":"coinbase_cdp_1"}`
		if status, out := g.s.REST(t, key(permission.LevelRead), http.MethodPost, path(missingInvoice()), body); status != http.StatusForbidden {
			t.Errorf("read key: got = %d %s, want = 403", status, out)
		}
		if status, out := g.s.REST(t, key(permission.LevelWrite), http.MethodPost, path(missingInvoice()), body); status != http.StatusNotFound {
			t.Errorf("write key: got = %d %s, want = 404", status, out)
		}
	})
}
