package stripe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	stripe "github.com/stripe/stripe-go/v84"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/creditnote"
	"github.com/tanvoxyz/tanvo/libs/core/payment"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// RefundReasonOf maps a credit note reason to Stripe's refund reason; ""
// sends none (lago credit_notes/refunds/stripe_service.rb stripe_reason).
func RefundReasonOf(r creditnote.Reason) string {
	switch r {
	case creditnote.ReasonDuplicatedCharge:
		return "duplicate"
	case creditnote.ReasonProductUnsatisfactory, creditnote.ReasonOrderChange, creditnote.ReasonOrderCancellation:
		return "requested_by_customer"
	case creditnote.ReasonFraudulentCharge:
		return "fraudulent"
	default:
		return ""
	}
}

// RefundStatusOf maps a Stripe refund status. Lago copies Stripe's status
// to the credit note, whose refund_status enum accepts only pending,
// succeeded and failed (credit_notes/refunds/stripe_service.rb
// update_status, credit_note.rb:62), so a requires_action or canceled
// refund fails validation and never updates; Tanvo keeps requires_action
// pending and treats canceled as failed, its final outcome. Any other
// status is [payment.ErrUnknownStatus], as lago's validation failure
// (credit_notes/refunds/stripe_service_spec.rb:360): mapping it to
// pending could hide a final state.
func RefundStatusOf(s string) (core.RefundStatus, error) {
	switch s {
	case "succeeded":
		return core.RefundStatusSucceeded, nil
	case "pending", "requires_action":
		return core.RefundStatusPending, nil
	case "failed", "canceled":
		return core.RefundStatusFailed, nil
	default:
		return "", fmt.Errorf("stripe: refund status %q: %w", s, payment.ErrUnknownStatus)
	}
}

// Refund error codes of a refund Stripe would refuse, found before sending
// it (lago credit_notes/refunds/stripe_service.rb:11-14).
const (
	// CodeChargeAlreadyRefunded is a charge with nothing left to refund.
	CodeChargeAlreadyRefunded = "charge_already_refunded"
	// CodeInsufficientRefundableAmount is a charge with less left to
	// refund than asked; Stripe refuses it without a code.
	CodeInsufficientRefundableAmount = "insufficient_refundable_amount"
)

// Refund implements [payment.RefundGateway] (lago
// credit_notes/refunds/stripe_service.rb): a refund of the PaymentIntent
// keyed by the credit note ID. Stripe refusing the request
// (InvalidRequestError: charge_not_refundable, charge_disputed,
// charge_already_refunded…) matches [payment.ErrRejected]; lago marks the
// refund failed for each.
//
// Since v1.57.0 the amount the succeeded charge has left to refund is read
// first (e0127dcd5). When nothing, or less than asked, is left, the refund
// an earlier attempt created for the credit note, whose answer was lost,
// is returned instead; without one the refund is rejected with
// [CodeChargeAlreadyRefunded] or [CodeInsufficientRefundableAmount]. A
// charge that cannot be read does not block the refund: Stripe decides.
// Listing the refunds fails only on an error worth retrying, so that a
// retry can still find a refund Stripe holds.
func (g *Gateway) Refund(ctx context.Context, conn payment.Connection, p payment.RefundParams) (payment.RefundResult, error) {
	var res payment.RefundResult
	if err := p.Validate(); err != nil {
		return res, err
	}
	var statusErr error
	err := g.do(ctx, conn, "refund", func(ctx context.Context, c call) error {
		if code, msg := refundBlocked(ctx, c, p); code != "" {
			r, err := existingRefund(ctx, c, p)
			if err != nil {
				return err
			}
			if r == nil {
				return &payment.ProviderError{Provider: string(Provider), Kind: payment.KindInvalidRequest, Code: code, Message: msg}
			}
			res, statusErr = refundResultOf(r)
			return nil
		}
		params := &stripe.RefundCreateParams{
			PaymentIntent: stripe.String(p.ProviderPaymentID),
			Amount:        stripe.Int64(p.Amount),
			Reason:        optional(RefundReasonOf(p.Reason)),
			Metadata: map[string]string{
				metaCustomerID:   p.CustomerID.String(),
				metaCreditNoteID: p.CreditNoteID.String(),
				metaInvoiceID:    p.InvoiceID.String(),
			},
		}
		params.SetIdempotencyKey(p.IdempotencyKey())
		r, err := c.client.V1Refunds.Create(ctx, params)
		if err != nil {
			return err
		}
		res, statusErr = refundResultOf(r)
		return nil
	})
	if err != nil {
		return res, err
	}
	// The refund exists at Stripe: the result keeps its identifiers, and
	// the caller leaves the refund status as it is until charge.refund.updated.
	return res, statusErr
}

// refundResultOf is the result of Stripe refund r; the error is
// [RefundStatusOf]'s.
func refundResultOf(r *stripe.Refund) (payment.RefundResult, error) {
	res := payment.RefundResult{
		ProviderRefundID: r.ID,
		ProviderStatus:   string(r.Status),
		Amount:           r.Amount,
		Currency:         currencyOf(string(r.Currency)),
	}
	var err error
	res.Status, err = RefundStatusOf(string(r.Status))
	return res, err
}

// refundBlocked returns the code and message of a refund the succeeded
// charge of the PaymentIntent cannot take, or "" when it can or the charge
// cannot be read (stripe_service.rb refund_blocked_error_code).
func refundBlocked(ctx context.Context, c call, p payment.RefundParams) (code, msg string) {
	remaining, ok := refundableAmount(ctx, c, p.ProviderPaymentID)
	switch {
	case !ok:
		return "", ""
	case remaining <= 0:
		return CodeChargeAlreadyRefunded, "The charge has already been fully refunded"
	case remaining < p.Amount:
		return CodeInsufficientRefundableAmount, fmt.Sprintf("The charge has only %d cents left to refund, %d are required", remaining, p.Amount)
	default:
		return "", ""
	}
}

// refundableAmount returns what the succeeded charge of PaymentIntent pi
// has left to refund, and false when it cannot be read: any error is
// ignored, as this check only saves a refund Stripe would refuse
// (stripe_service.rb stripe_charge, stripe_refundable_amount_cents). A
// PaymentIntent can carry failed attempts beside its succeeded charge.
func refundableAmount(ctx context.Context, c call, pi string) (int64, bool) {
	lp := &stripe.ChargeListParams{PaymentIntent: stripe.String(pi)}
	lp.Limit = stripe.Int64(10)
	lp.Single = true
	for ch, err := range c.client.V1Charges.List(ctx, lp) {
		if err != nil {
			return 0, false
		}
		if ch.Status != stripe.ChargeStatusSucceeded {
			continue
		}
		captured := ch.AmountCaptured
		if captured == 0 {
			captured = ch.Amount
		}
		return captured - ch.AmountRefunded, true
	}
	return 0, false
}

// existingRefund returns the refund of the PaymentIntent an earlier
// attempt created for the credit note, or nil. An error worth retrying is
// returned, so that the job retries and can still find the refund; any
// other leaves nil (stripe_service.rb existing_stripe_refund).
func existingRefund(ctx context.Context, c call, p payment.RefundParams) (*stripe.Refund, error) {
	lp := &stripe.RefundListParams{PaymentIntent: stripe.String(p.ProviderPaymentID)}
	lp.Limit = stripe.Int64(100)
	lp.Single = true
	for r, err := range c.client.V1Refunds.List(ctx, lp) {
		if err != nil {
			if err := classify(err); errors.Is(err, payment.ErrRetryable) {
				return nil, err
			}
			return nil, nil
		}
		if r.Metadata[metaCreditNoteID] == p.CreditNoteID.String() {
			return r, nil
		}
	}
	return nil, nil
}

// FundingInstructions implements [payment.FundingGateway] (lago
// payment_provider_customers/stripe/sync_funding_instructions_service.rb):
// the bank details of the customer balance in currency, as Stripe's
// funding instructions object.
func (g *Gateway) FundingInstructions(ctx context.Context, conn payment.Connection, providerCustomerID string, currency money.Currency, customerCountry, billingEntityCountry string) (json.RawMessage, error) {
	var out json.RawMessage
	err := g.do(ctx, conn, "funding_instructions", func(ctx context.Context, c call) error {
		typ, eu, err := transferType(currency.Code(), customerCountry, billingEntityCountry)
		if err != nil {
			return err
		}
		bt := &stripe.CustomerCreateFundingInstructionsBankTransferParams{Type: optional(typ)}
		if eu != "" {
			bt.EUBankTransfer = &stripe.CustomerCreateFundingInstructionsBankTransferEUBankTransferParams{Country: stripe.String(eu)}
		}
		fi, err := c.client.V1Customers.CreateFundingInstructions(ctx, providerCustomerID, &stripe.CustomerCreateFundingInstructionsParams{
			FundingType:  stripe.String("bank_transfer"),
			BankTransfer: bt,
			Currency:     stripe.String(strings.ToLower(currency.Code())),
		})
		if err != nil {
			return err
		}
		if fi.LastResponse != nil {
			out = json.RawMessage(fi.LastResponse.RawJSON)
		}
		return nil
	})
	return out, err
}

// currencyOf parses Stripe's lower-case currency; zero when unknown.
func currencyOf(s string) money.Currency {
	c, err := money.LookupCurrency(strings.ToUpper(s))
	if err != nil {
		return money.Currency{}
	}
	return c
}
