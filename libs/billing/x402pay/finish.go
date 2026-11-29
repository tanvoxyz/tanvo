package x402pay

import (
	"context"
	"errors"
	"fmt"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/payment"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// InvoicePayments records the payment an x402 settlement makes of an
// invoice; [payments.Service] is one.
type InvoicePayments interface {
	// CreateX402Payment records the payment of invoice id by the settled
	// settlement, or returns the payment it already made.
	CreateX402Payment(ctx context.Context, org core.OrganizationID, settlement core.X402SettlementID, id core.InvoiceID) (*payment.Payment, error)
}

// WithPayments sets the service that records invoice payments and
// returns s.
func (s *Service) WithPayments(p InvoicePayments) *Service {
	s.payments = p
	return s
}

// FinishedPayment is the end of [Service.FinishPayment].
type FinishedPayment struct {
	// Settlement is the settlement as stored.
	Settlement *x402.Settlement
	// Payment is the payment it made; nil while pending, failed, or when
	// the payment could not be recorded.
	Payment *payment.Payment
}

// FinishPayment records the landed invoice payment st: a pending
// settlement becomes settled with hash, then a settled one without a
// payment records the payment of its invoice. A payment the payments
// service refuses marks the settlement with the error reason
// payment_not_recorded, which ends its retries, and is logged; a store
// failure is returned and leaves the payment to the reconciliation's
// retry ([x402.PaymentRetryDelay]).
//
// Lago moves the settlement and records the payment in one transaction;
// Tanvo's payments service commits its own, so a settlement can be left
// settled without its payment, which the retry then records.
//
// source: app/services/x402/invoices/finish_payment_service.rb
func (s *Service) FinishPayment(ctx context.Context, st *x402.Settlement, hash string) (*FinishedPayment, error) {
	if s.payments == nil {
		return nil, errors.New("x402pay: no invoice payments configured")
	}
	cur, err := s.transition(ctx, st, func(x *x402.Settlement) {
		x.Status, x.TransactionHash = x402.SettlementStatusSettled, &hash
	})
	if err != nil {
		return nil, err
	}
	out := &FinishedPayment{Settlement: cur}
	if cur.Status != x402.SettlementStatusSettled || !cur.PaymentID.IsZero() {
		return out, nil
	}
	p, err := s.payments.CreateX402Payment(ctx, cur.OrganizationID, cur.ID, cur.InvoiceID)
	switch {
	case err == nil:
		out.Payment = p
		out.Settlement, err = s.settlement(ctx, cur.OrganizationID, cur.ID)
		return out, err
	case !refused(err):
		return nil, fmt.Errorf("record the payment of x402 settlement %s: %w", cur.ID, err)
	}
	s.log.WarnContext(ctx, "x402 invoice payment not recorded", "organization_id", cur.OrganizationID.String(),
		"settlement", cur.ID.String(), "reason", "payment_failed", "error", err.Error(), "network", cur.Network.String())
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		x, err := r.X402Settlements.Lock(ctx, cur.OrganizationID, cur.ID)
		if err != nil {
			return fmt.Errorf("lock x402 settlement %s: %w", cur.ID, err)
		}
		out.Settlement = x
		if !x.PaymentID.IsZero() {
			return nil
		}
		x.ErrorReason, x.UpdatedAt = new(x402.ReasonPaymentNotRecorded), s.d.Now()
		return r.X402Settlements.Update(ctx, x)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// refused reports whether err is a refusal of the payments service rather
// than a failure of the store.
func refused(err error) bool {
	for _, target := range []error{core.ErrInvalidValue, core.ErrNotAllowed, core.ErrNotFound, core.ErrInvalidTransition} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
