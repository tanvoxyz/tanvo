package payments

import (
	"context"
	"errors"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/payment"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// Codes of the refusals of x402 payments, on base.
const (
	// CodeSettlementNotSettled refuses a settlement whose transfer has
	// not landed.
	CodeSettlementNotSettled = "settlement_not_settled"
	// CodeSettlementInvoiceMismatch refuses an invoice the settlement does
	// not pay.
	CodeSettlementInvoiceMismatch = "settlement_invoice_mismatch"
)

// CreateX402Payment records the payment of invoice id by the x402
// settlement: under the settlement's lock, a succeeded x402 payment of the
// settled cents in the invoice's currency, linked onto the settlement; the
// invoice's paid amount becomes the sum of its succeeded payments, and the
// invoice is marked paid when that and its credit note offsets make its
// total. The payment is announced by payment.succeeded, gets its receipt
// and is synced to the accounting providers. A settlement already paid
// returns its payment. The payment is held to the rules of manual
// payments (a credit invoice is paid in full, no more than is due); a
// voided invoice and the payment status of a draft are refused as by
// invoice updates. A settlement that has not settled is refused with
// base settlement_not_settled, an invoice it does not pay (the paid
// invoice of its payment, else its invoice, else its wallet
// transaction's) with base settlement_invoice_mismatch. A paid credit
// invoice then settles its wallet purchase, which an x402 grant already
// settled.
//
// source: app/services/x402/payments/create_service.rb
func (s *Service) CreateX402Payment(ctx context.Context, org core.OrganizationID, settlement core.X402SettlementID, id core.InvoiceID) (*payment.Payment, error) {
	var paidCredit *invoice.Invoice
	p, err := inTx(ctx, s.d.Tx, func(ctx context.Context, r port.Repos) (*payment.Payment, error) {
		p, inv, paid, err := s.RecordX402Payment(ctx, r, org, settlement, id)
		if paid && inv.Type == invoice.TypeCredit {
			paidCredit = inv
		}
		return p, err
	})
	if err != nil {
		return nil, err
	}
	if paidCredit != nil && s.credits != nil {
		// lago Invoices::UpdateService runs Invoices::PrepaidCreditJob
		// after the commit; a failure leaves the payment recorded.
		if err := s.credits.HandleCreditInvoicePayment(ctx, org, paidCredit.ID, true); err != nil {
			s.d.Logger.ErrorContext(ctx, "payments: settle x402 credit invoice purchase",
				"organization_id", org.String(), "invoice", paidCredit.ID.String(), "error", err)
		}
	}
	return p, nil
}

// RecordX402Payment is [Service.CreateX402Payment] in the transaction of
// r, without settling a paid credit invoice's purchase: it returns the
// payment, the invoice (nil when the settlement was already paid) and
// whether the payment marked it paid.
func (s *Service) RecordX402Payment(ctx context.Context, r port.Repos, org core.OrganizationID, settlement core.X402SettlementID, id core.InvoiceID) (*payment.Payment, *invoice.Invoice, bool, error) {
	st, err := r.X402Settlements.Lock(ctx, org, settlement)
	if errors.Is(err, core.ErrNotFound) {
		return nil, nil, false, notFound("x402_settlement")
	}
	if err != nil {
		return nil, nil, false, wrap(err, "lock x402 settlement %s", settlement)
	}
	if st.Status != x402.SettlementStatusSettled {
		return nil, nil, false, fieldError("base", CodeSettlementNotSettled)
	}
	var existing *payment.Payment
	var paidID core.InvoiceID
	switch {
	case !st.PaymentID.IsZero():
		if existing, err = r.Payments.Get(ctx, org, st.PaymentID); err != nil {
			return nil, nil, false, wrap(err, "load payment %s", st.PaymentID)
		}
		paidID = existing.Payable.InvoiceID
	case st.Kind == x402.SettlementKindInvoicePayment:
		paidID = st.InvoiceID
	case !st.WalletTransactionID.IsZero():
		t, err := r.WalletTransactions.Get(ctx, org, st.WalletTransactionID)
		if err != nil {
			return nil, nil, false, wrap(err, "load wallet transaction %s", st.WalletTransactionID)
		}
		paidID = t.InvoiceID
	}
	if paidID.IsZero() || paidID != id {
		return nil, nil, false, fieldError("base", CodeSettlementInvoiceMismatch)
	}
	if existing != nil {
		return existing, nil, false, nil
	}
	if err := kernel.LockInvoice(ctx, r, org, id); err != nil {
		return nil, nil, false, err
	}
	inv, err := r.Invoices.Get(ctx, org, id)
	if errors.Is(err, core.ErrNotFound) {
		return nil, nil, false, notFound("invoice")
	}
	if err != nil {
		return nil, nil, false, wrap(err, "load invoice %s", id)
	}
	now := s.d.Now()
	p := &payment.Payment{
		ID:             core.NewID[core.PaymentID](s.d.IDs),
		OrganizationID: org,
		Payable:        payment.InvoicePayable(inv.ID),
		CustomerID:     inv.CustomerID,
		Kind:           payment.KindX402,
		Status:         payment.StateSucceeded,
		Amount:         st.SettledAmountCents,
		Currency:       inv.Currency,
		PaidAt:         &now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := p.Validate(); err != nil {
		return nil, nil, false, err
	}
	// Payment#manual_payment_credit_invoice_amount_cents,
	// #max_invoice_paid_amount_cents and #payment_request_succeeded hold
	// for every payment that is not a provider's.
	reqs, err := r.PaymentRequests.ListByInvoice(ctx, org, inv.ID)
	if err != nil {
		return nil, nil, false, wrap(err, "list payment requests of invoice %s", inv.ID)
	}
	facts := payment.InvoiceFacts{
		Credit: inv.Type == invoice.TypeCredit, TotalAmount: inv.TotalAmount,
		TotalPaidAmount: inv.TotalPaidAmount, FinalizedOffsetAmount: inv.OffsettedAmount,
	}
	for _, q := range reqs {
		facts.SucceededPaymentRequest = facts.SucceededPaymentRequest || q.PaymentStatus == core.PaymentStatusSucceeded
	}
	if err := p.ValidateManual(facts); err != nil {
		return nil, nil, false, err
	}
	// Invoices::UpdateService refuses to change a voided invoice.
	if inv.Status == invoice.StatusVoided {
		return nil, nil, false, core.NewRuleError(CodeUpdateOnVoidedInvoice, "a voided invoice cannot be updated")
	}
	if err := r.Payments.Create(ctx, p); err != nil {
		return nil, nil, false, wrap(err, "create payment")
	}
	st.PaymentID, st.UpdatedAt = p.ID, now
	if err := r.X402Settlements.Update(ctx, st); err != nil {
		return nil, nil, false, wrap(err, "link x402 settlement %s", st.ID)
	}
	paid, err := s.recordPaid(ctx, r, inv, now)
	if err != nil {
		return nil, nil, false, err
	}
	if paid && inv.Status == invoice.StatusDraft {
		// Invoices::UpdateService refuses the payment status of a draft;
		// the transaction rolls the payment back.
		return nil, nil, false, core.NewRuleError(CodePaymentStatusUpdateOnDraftInvoice, "the payment status of a draft invoice cannot change")
	}
	if err := s.emitPayment(ctx, r, webhook.EventTypePaymentSucceeded, p); err != nil {
		return nil, nil, false, err
	}
	if _, err := s.createReceipt(ctx, r, p); err != nil {
		return nil, nil, false, err
	}
	if err := s.syncPayment(ctx, r, p, inv); err != nil {
		return nil, nil, false, err
	}
	return p, inv, paid, nil
}

// PayX402CreditInvoice pays the credit invoice of an x402 credit purchase
// with the settlement that granted the wallet transaction to the
// invoice's customer ([kernel.JobCreateX402Payment]).
//
// source: app/jobs/x402/credit_purchases/create_payment_job.rb
func (s *Service) PayX402CreditInvoice(ctx context.Context, org core.OrganizationID, a kernel.X402PaymentArgs) error {
	var settlement core.X402SettlementID
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		inv, err := r.Invoices.Get(ctx, org, a.InvoiceID)
		if err != nil {
			return wrap(err, "load invoice %s", a.InvoiceID)
		}
		st, err := r.X402Settlements.GetByWalletTransaction(ctx, org, inv.CustomerID, a.WalletTransactionID)
		if err != nil {
			return wrap(err, "load x402 settlement of wallet transaction %s", a.WalletTransactionID)
		}
		settlement = st.ID
		return nil
	})
	if err != nil {
		return err
	}
	_, err = s.CreateX402Payment(ctx, org, settlement, a.InvoiceID)
	return err
}
