package x402pay_test

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/tanvoxyz/tanvo/libs/billing/x402pay"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// wireEntry is the requirement of the codec spec.
//
// source: spec/services/x402/wire/v2_codec_spec.rb:6-17
var wireEntry = x402pay.Requirement{
	Scheme: "exact", Network: baseSepolia, Asset: "usdc", AssetAddress: sepoliaUSDC,
	Extra: map[string]any{"name": "USDC", "version": "2"}, PayTo: evmPayout, AmountAtomic: "1050000", MaxTimeoutSeconds: 60,
}

func TestDecodeHeader(t *testing.T) {
	b64 := base64.StdEncoding.EncodeToString
	tests := []struct {
		name, source, header string
		want                 x402.Object
	}{
		{"an object", "22-24", b64([]byte(`{"x402Version":2}`)), x402.Object{"x402Version": json.Number("2")}},
		{"a header that is not base64", "26-30", "not base64!", nil},
		{"a header that is not JSON", "32-36", b64([]byte("{")), nil},
		{"a JSON array", "38-42", b64([]byte("[]")), nil},
		{"a string that is not UTF-8", "44-48", b64([]byte("{\"from\":\"0x\xff\"}")), nil},
		{"no header", "50-54", "", nil},
		{"two values", "", b64([]byte(`{} {}`)), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// source: spec/services/x402/wire/v2_codec_spec.rb:{tt.source}
			if diff := cmp.Diff(tt.want, x402pay.DecodeHeader(tt.header)); diff != "" {
				t.Errorf("DecodeHeader (-want +got):\n%s", diff)
			}
		})
	}
}

// source: spec/services/x402/wire/v2_codec_spec.rb:57-61
func TestEncodeHeaderRoundTrips(t *testing.T) {
	h, err := x402pay.EncodeHeader(x402.Object{"success": true})
	if err != nil {
		t.Fatal(err)
	}
	if got := x402pay.DecodeHeader(h); !cmp.Equal(got, x402.Object{"success": true}) {
		t.Errorf("got = %v, want = {success: true}", got)
	}
}

// source: spec/services/x402/wire/v2_codec_spec.rb:63-76
func TestWireRequirement(t *testing.T) {
	want := x402.Object{
		"scheme": "exact", "network": "eip155:84532", "amount": "1050000", "asset": sepoliaUSDC,
		"payTo": evmPayout, "maxTimeoutSeconds": 60, "extra": map[string]any{"name": "USDC", "version": "2"},
	}
	if diff := cmp.Diff(want, x402pay.WireRequirement(wireEntry)); diff != "" {
		t.Errorf("WireRequirement (-want +got):\n%s", diff)
	}
}

// source: spec/services/x402/wire/v2_codec_spec.rb:78-100
func TestPaymentRequired(t *testing.T) {
	resource := x402.Object{"url": "https://api.example.com/x402/invoice_payments/abc", "description": "Invoice 1", "mimeType": "application/json"}
	want := x402.Object{"x402Version": 2, "resource": resource, "accepts": []any{x402pay.WireRequirement(wireEntry)}}
	if diff := cmp.Diff(want, x402pay.PaymentRequired([]x402pay.Requirement{wireEntry}, resource, "")); diff != "" {
		t.Errorf("without a refusal (-want +got):\n%s", diff)
	}
	if got := x402pay.PaymentRequired([]x402pay.Requirement{wireEntry}, resource, "amount_mismatch")["error"]; got != "amount_mismatch" {
		t.Errorf("error: got = %v, want = amount_mismatch", got)
	}
}

// source: spec/services/x402/wire/v2_codec_spec.rb:102-112
func TestInvoiceResource(t *testing.T) {
	url := "https://api.tanvo.test/x402/invoice_payments/" + strings.Repeat("ab", 32)
	want := x402.Object{"url": url, "description": "Invoice INV-001", "mimeType": "application/json"}
	if diff := cmp.Diff(want, x402pay.InvoiceResource(url, "INV-001")); diff != "" {
		t.Errorf("InvoiceResource (-want +got):\n%s", diff)
	}
}

// source: spec/services/x402/wire/v2_codec_spec.rb:114-123
func TestSettlementResponse(t *testing.T) {
	hash := "0x" + strings.Repeat("ef", 32)
	st := &x402.Settlement{TransactionHash: &hash, Network: baseSepolia, PayerAddress: evmPayer}
	want := x402.Object{"success": true, "transaction": hash, "network": "eip155:84532", "payer": evmPayer}
	if diff := cmp.Diff(want, x402pay.SettlementResponse(st)); diff != "" {
		t.Errorf("SettlementResponse (-want +got):\n%s", diff)
	}
}
