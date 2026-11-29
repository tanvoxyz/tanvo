package x402pay

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// The headers of the x402 v2 HTTP transport.
const (
	// HeaderPaymentRequired carries the challenge of a 402 answer.
	HeaderPaymentRequired = "PAYMENT-REQUIRED"
	// HeaderPaymentSignature carries the client's payment.
	HeaderPaymentSignature = "PAYMENT-SIGNATURE"
	// HeaderPaymentResponse carries the receipt of a settled payment.
	HeaderPaymentResponse = "PAYMENT-RESPONSE"
)

// resourceMIMEType is the MIME type of an invoice payment resource.
const resourceMIMEType = "application/json"

// EncodeHeader renders v as base64 of its JSON, the encoding of the x402
// headers.
//
// source: app/services/x402/wire/v2_codec.rb encode
func EncodeHeader(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

// DecodeHeader reads an x402 header: standard base64 of a JSON object in
// UTF-8. Anything else, a blank header included, is nil.
//
// source: app/services/x402/wire/v2_codec.rb decode
func DecodeHeader(h string) x402.Object {
	b, err := base64.StdEncoding.Strict().DecodeString(h)
	if err != nil || !utf8.Valid(b) {
		return nil
	}
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.UseNumber()
	var v map[string]any
	if err := d.Decode(&v); err != nil || d.More() {
		return nil
	}
	return v
}

// WireRequirement renders r in the shape of the x402 v2 requirements.
//
// source: app/services/x402/wire/v2_codec.rb requirement
func WireRequirement(r Requirement) x402.Object {
	return x402.Object{
		"scheme": r.Scheme, "network": string(r.Network), "amount": r.AmountAtomic, "asset": r.AssetAddress,
		"payTo": r.PayTo, "maxTimeoutSeconds": r.MaxTimeoutSeconds, "extra": r.Extra,
	}
}

// PaymentRequired is the x402 v2 challenge of resource with requirements;
// a non-empty refusal names why the last payment was refused.
//
// source: app/services/x402/wire/v2_codec.rb payment_required
func PaymentRequired(requirements []Requirement, resource x402.Object, refusal string) x402.Object {
	accepts := make([]any, len(requirements))
	for i, r := range requirements {
		accepts[i] = WireRequirement(r)
	}
	o := x402.Object{"x402Version": x402.Version, "resource": resource, "accepts": accepts}
	if refusal != "" {
		o["error"] = refusal
	}
	return o
}

// InvoiceResource is the resource an invoice payment pays: its payment
// link and number.
//
// source: app/services/x402/wire/v2_codec.rb invoice_resource
func InvoiceResource(paymentURL, number string) x402.Object {
	return x402.Object{"url": paymentURL, "description": "Invoice " + number, "mimeType": resourceMIMEType}
}

// SettlementResponse is the receipt of the settled settlement st.
//
// source: app/services/x402/wire/v2_codec.rb settlement_response
func SettlementResponse(st *x402.Settlement) x402.Object {
	var hash any
	if st.TransactionHash != nil {
		hash = *st.TransactionHash
	}
	return x402.Object{"success": true, "transaction": hash, "network": string(st.Network), "payer": st.PayerAddress}
}
