package wallets

import (
	"context"
	"fmt"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/auditlog"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
)

// PurchaseX402 records the credit purchase an x402 settlement of amount
// minor units paid into the active wallet id: an inbound purchase of
// source x402 worth exactly amount, buying amount ÷ rate credits floored
// to 5 places ([wallet.CreditForMinor]), that needs no successful
// payment. It emits wallet_transaction.created, settles at once (the
// money landed on chain) and issues its credit invoice, finalized.
//
// source: app/services/x402/credit_purchases/grant_service.rb:66-84,
// app/jobs/bill_paid_credit_job.rb
func (s *Service) PurchaseX402(ctx context.Context, org core.OrganizationID, id core.WalletID, amount int64) (*wallet.Transaction, error) {
	var out *wallet.Transaction
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		w, err := lockWallet(ctx, r, org, id)
		if err != nil {
			return err
		}
		if !w.Active() {
			return fieldError("wallet_id", CodeWalletIsTerminated)
		}
		requires := false
		p := s.transactionParams(w, &TransactionInput{Source: wallet.TransactionSourceX402, InvoiceRequiresSuccessfulPayment: &requires})
		if p.BillingEntityID, err = kernel.WalletBillingEntity(ctx, r, w); err != nil {
			return err
		}
		t := s.newTransaction(p, wallet.TransactionTypeInbound, wallet.TransactionStatusPurchased, wallet.CreditForMinor(amount, w.Currency, w.RateAmount))
		if err := s.createTransaction(ctx, r, t); err != nil {
			return err
		}
		if err := kernel.Emit(ctx, s.d, org, webhook.EventTypeWalletTransactionCreated, "wallet_transaction", kernel.ObjectID(t.ID), t); err != nil {
			return err
		}
		if err := s.d.LogWalletTransaction(ctx, r, auditlog.ActivityWalletTransactionCreated, nil, t, w); err != nil {
			return err
		}
		if err := s.applyPaidCredits(ctx, r, t); err != nil {
			return err
		}
		if w, err = r.Wallets.Get(ctx, org, id); err != nil {
			return fmt.Errorf("load wallet %s: %w", id, err)
		}
		if err := s.billPaidCredit(ctx, r, w, t); err != nil {
			return err
		}
		out = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
