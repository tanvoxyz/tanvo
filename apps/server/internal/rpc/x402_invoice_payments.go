package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/tanvoxyz/tanvo/libs/billing/x402pay"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// X402InvoicePaymentPath is the path of an invoice's x402 payment link,
// before its routable token ([core.ScopedToken]: the organization, ".",
// the invoice's token); [X402InvoicePaymentPatterns] are its routes.
const X402InvoicePaymentPath = "/x402/invoice_payments/"

// X402InvoicePaymentPatterns are the routes of the invoice payment links:
// a GET challenges, a POST challenges or pays.
var X402InvoicePaymentPatterns = []string{
	"GET " + X402InvoicePaymentPath + "{token}",
	"POST " + X402InvoicePaymentPath + "{token}",
}

// x402InvoiceRefusals are the refusals of a payment answered as errors
// rather than as a fresh challenge: no challenge could pay the invoice.
var x402InvoiceRefusals = []string{x402pay.CodeInvoiceCurrencyNotSupported, x402pay.CodeWalletNotX402Enabled}

// X402InvoicePayments is the public HTTP handler of the invoice payment
// links (lago X402::InvoicePaymentsController), the x402 v2 transport:
//
//   - an unknown token answers 404 invoice_not_found;
//   - without a PAYMENT-SIGNATURE header, a GET or POST answers 402 with
//     the challenge, in the PAYMENT-REQUIRED header and as the body;
//   - a GET with a payment answers 405 payment_requires_post, Allow: POST;
//   - a POST with a payment settles it and answers 200 with the receipt,
//     in the PAYMENT-RESPONSE header and as the body; a refused payment
//     is challenged again, naming the refusal in error, unless no
//     challenge could pay the invoice;
//   - an invoice that cannot be paid answers 410, one with a payment in
//     progress 409, a missing connection 404, the other refusals 422 with
//     their field codes in error_details, a facilitator failure 422
//     third_party_error.
//
// Errors are rendered as lago's: {status, error, code, error_details}.
type X402InvoicePayments struct {
	// Tx finds the invoice of a token in the organization it names.
	Tx port.Transactor
	// X402 challenges and settles the payments.
	X402 *x402pay.Service
	// PaymentURLs is the base of the payment links, the routable token
	// appended.
	PaymentURLs string
	// Log reports the failures.
	Log *slog.Logger
	// Placements, when set, refuses the links of a moved organization, and
	// its payments while it is read-only, with 503 and Retry-After (cloud
	// §7.2).
	Placements PlacementReader
}

// ServeHTTP implements [http.Handler].
func (h *X402InvoicePayments) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	token := r.PathValue("token")
	if org, _, ok := core.SplitScopedToken(token); ok {
		pay := strings.TrimSpace(r.Header.Get(x402pay.HeaderPaymentSignature)) != ""
		if refusePlacement(ctx, w, h.Placements, org, pay) {
			return
		}
	}
	inv, err := h.invoice(ctx, token)
	if err != nil {
		h.renderError(ctx, w, err)
		return
	}
	header := r.Header.Get(x402pay.HeaderPaymentSignature)
	if strings.TrimSpace(header) == "" {
		h.renderChallenge(ctx, w, inv, "")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeLagoError(w, http.StatusMethodNotAllowed, "payment_requires_post", nil)
		return
	}
	st, err := h.X402.PayInvoice(ctx, inv, x402pay.InvoiceResource(h.PaymentURLs+token, inv.Number), x402pay.DecodeHeader(header))
	if err != nil {
		if fes := core.FieldErrors(err); len(fes) > 0 && !slices.Contains(x402InvoiceRefusals, fes[0].Code) {
			h.renderChallenge(ctx, w, inv, fes[0].Code)
			return
		}
		h.renderError(ctx, w, err)
		return
	}
	receipt := x402pay.SettlementResponse(st)
	if !setHeader(w, x402pay.HeaderPaymentResponse, receipt) {
		h.renderError(ctx, w, errors.New("x402 receipt not encodable"))
		return
	}
	writeJSON(w, http.StatusOK, receipt)
}

// invoice returns the invoice of the routable payment token scoped.
func (h *X402InvoicePayments) invoice(ctx context.Context, scoped string) (*invoice.Invoice, error) {
	org, token, ok := core.SplitScopedToken(scoped)
	if !ok || !validPaymentToken(token) {
		return nil, core.NotFound("invoice")
	}
	var inv *invoice.Invoice
	err := h.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		id, err := r.Invoices.FindByX402PaymentToken(ctx, org, token)
		if err != nil {
			return err
		}
		inv, err = r.Invoices.Get(ctx, org, id)
		return err
	})
	if errors.Is(err, core.ErrNotFound) {
		return nil, core.NotFound("invoice")
	}
	return inv, err
}

// validPaymentToken reports whether token has the shape of a payment
// token: 64 lowercase hexadecimal digits.
func validPaymentToken(token string) bool {
	return len(token) == 64 && strings.Trim(token, "0123456789abcdef") == ""
}

// renderChallenge answers 402 with a fresh challenge of inv; refusal
// names why the last payment was refused.
func (h *X402InvoicePayments) renderChallenge(ctx context.Context, w http.ResponseWriter, inv *invoice.Invoice, refusal string) {
	requirements, err := h.X402.InvoiceChallenge(ctx, inv)
	if err != nil {
		h.renderError(ctx, w, err)
		return
	}
	token := ""
	if inv.X402PaymentToken != nil {
		token = core.ScopedToken(inv.OrganizationID, *inv.X402PaymentToken)
	}
	challenge := x402pay.PaymentRequired(requirements, x402pay.InvoiceResource(h.PaymentURLs+token, inv.Number), refusal)
	if !setHeader(w, x402pay.HeaderPaymentRequired, challenge) {
		h.renderError(ctx, w, errors.New("x402 challenge not encodable"))
		return
	}
	writeJSON(w, http.StatusPaymentRequired, challenge)
}

// renderError answers err as lago renders a service failure.
func (h *X402InvoicePayments) renderError(ctx context.Context, w http.ResponseWriter, err error) {
	var pe *x402pay.InvoicePaymentError
	var nf *core.NotFoundError
	var tp *x402pay.ThirdPartyError
	switch {
	case errors.As(err, &pe) && pe.Kind == x402pay.InvoicePaymentGone:
		writeLagoError(w, http.StatusGone, pe.Code, nil)
	case errors.As(err, &pe):
		writeLagoError(w, http.StatusConflict, pe.Code, nil)
	case errors.As(err, &nf):
		writeLagoError(w, http.StatusNotFound, nf.Error(), nil)
	case errors.As(err, &tp):
		writeLagoError(w, http.StatusUnprocessableEntity, "third_party_error",
			map[string]any{"third_party": string(tp.ThirdParty), "thirdparty_error": tp.Message})
	case len(core.FieldErrors(err)) > 0:
		details := map[string][]string{}
		for _, fe := range core.FieldErrors(err) {
			details[fe.Field] = append(details[fe.Field], fe.Code)
		}
		writeLagoError(w, http.StatusUnprocessableEntity, "validation_errors", details)
	default:
		h.Log.ErrorContext(ctx, "x402: invoice payment failed", "error", err)
		writeLagoError(w, http.StatusInternalServerError, "internal_error", nil)
	}
}

// setHeader sets the x402 header name to v; false when v cannot be
// encoded.
func setHeader(w http.ResponseWriter, name string, v x402.Object) bool {
	h, err := x402pay.EncodeHeader(v)
	if err != nil {
		return false
	}
	w.Header().Set(name, h)
	return true
}

// writeLagoError writes lago's error body: the status, its text, the code
// and, when present, the details.
func writeLagoError(w http.ResponseWriter, status int, code string, details any) {
	body := map[string]any{"status": status, "error": http.StatusText(status), "code": code}
	if details != nil {
		body["error_details"] = details
	}
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
