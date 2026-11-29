package x402pay

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// ErrNoChainReaders is a reconciliation without chain readers configured.
var ErrNoChainReaders = errors.New("x402pay: no chain readers configured")

// CodeTransactionAlreadyRecorded is the error reason of a pending
// settlement failed because its transaction is another settlement's.
const CodeTransactionAlreadyRecorded = "transaction_already_recorded"

// WithChainReaders sets the chain readers the reconciliation reads
// pending settlements with and returns s.
func (s *Service) WithChainReaders(c x402.ChainReaders) *Service {
	s.chains = c
	return s
}

// ReconcileSettlements enqueues a [kernel.JobReconcileX402Settlement] for
// each settlement of org due for reconciliation at args.At: the pending
// settlements whose reconciliation time has come, then the settled credit
// purchases left without a grant for [x402.GrantRetryDelay], then the
// settled invoice payments left without their payment for
// [x402.PaymentRetryDelay]. Each settlement has one reconciliation queued
// at a time.
//
// source: app/jobs/clock/reconcile_x402_settlements_job.rb
func (s *Service) ReconcileSettlements(ctx context.Context, org core.OrganizationID, args kernel.InstantArgs) error {
	return s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		pending, err := r.X402Settlements.ListPendingReconciliation(ctx, org, args.At)
		if err != nil {
			return fmt.Errorf("list x402 pending reconciliation: %w", err)
		}
		ungranted, err := r.X402Settlements.ListGrantRetryDue(ctx, org, args.At.Add(-x402.GrantRetryDelay))
		if err != nil {
			return fmt.Errorf("list x402 grant retries: %w", err)
		}
		unpaid, err := r.X402Settlements.ListPaymentRetryDue(ctx, org, args.At.Add(-x402.PaymentRetryDelay))
		if err != nil {
			return fmt.Errorf("list x402 payment retries: %w", err)
		}
		for _, st := range slices.Concat(pending, ungranted, unpaid) {
			if err := kernel.Enqueue(ctx, r, org, kernel.JobReconcileX402Settlement, kernel.X402SettlementArgs{SettlementID: st.ID},
				"x402_settlement:"+st.ID.String()+":reconcile", s.d.Now()); err != nil {
				return err
			}
		}
		return nil
	})
}

// ReconcileSettlement resolves a settlement the purchase or payment
// request left unfinished, outside any transaction of the caller:
//
//   - a pending settlement is read on chain from its stored payment: one
//     that landed becomes settled with the chain's transaction, one that
//     can no longer land becomes failed without a transaction (keeping its
//     error reason), and one the chain cannot answer yet stays pending;
//   - a transaction another settlement of the organization recorded
//     fails the settlement with transaction_already_recorded when that one
//     is settled, and leaves it pending (logged) when that one failed;
//   - a landed invoice payment, and a settled one without its payment
//     that was not given up (payment_not_recorded), records the payment
//     of its invoice ([Service.FinishPayment]);
//   - a settled credit purchase without a wallet transaction is granted.
//
// Chain and grant failures are logged and leave the settlement for the
// next run; only store failures are returned. A settlement resolved
// meanwhile is left as it was written.
//
// Lago looks for the transaction's holder in every organization; Tanvo's
// reads are scoped to the organization, so a holder elsewhere leaves the
// settlement pending, as a failed holder does.
//
// source: app/services/x402/settlements/reconcile_service.rb
func (s *Service) ReconcileSettlement(ctx context.Context, org core.OrganizationID, args kernel.X402SettlementArgs) error {
	st, err := s.settlement(ctx, org, args.SettlementID)
	if errors.Is(err, core.ErrNotFound) {
		s.log.InfoContext(ctx, "x402 settlement to reconcile not found", "organization_id", org.String(), "settlement", args.SettlementID.String())
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case st.Status == x402.SettlementStatusPending:
		if st, err = s.reconcilePending(ctx, st); err != nil {
			return err
		}
	case unpaid(st):
		if _, err := s.FinishPayment(ctx, st, deref(st.TransactionHash)); err != nil {
			return err
		}
	}
	if st.Kind == x402.SettlementKindCreditPurchase && st.Status == x402.SettlementStatusSettled && st.WalletTransactionID.IsZero() {
		if _, err := s.GrantCreditPurchase(ctx, org, st.ID); err != nil {
			s.report(ctx, st, "credit_grant_failed", err)
		}
	}
	return nil
}

// unpaid reports whether st is a settled invoice payment without its
// payment that was not given up.
func unpaid(st *x402.Settlement) bool {
	return st.Kind == x402.SettlementKindInvoicePayment && st.Status == x402.SettlementStatusSettled && st.PaymentID.IsZero() &&
		(st.ErrorReason == nil || *st.ErrorReason != x402.ReasonPaymentNotRecorded)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// settlement reads the settlement id of org.
func (s *Service) settlement(ctx context.Context, org core.OrganizationID, id core.X402SettlementID) (*x402.Settlement, error) {
	var st *x402.Settlement
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		var err error
		st, err = r.X402Settlements.Get(ctx, org, id)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("get x402 settlement %s: %w", id, err)
	}
	return st, nil
}

// reconcilePending reads the pending settlement on chain and records what
// the chain concluded; it returns the settlement as stored.
func (s *Service) reconcilePending(ctx context.Context, st *x402.Settlement) (*x402.Settlement, error) {
	if s.chains == nil {
		return nil, ErrNoChainReaders
	}
	payment, _ := st.Payload["payment"].(x402.Object)
	requirements, _ := st.Payload["payment_requirements"].(x402.Object)
	reader, err := s.chains.For(st.Network, payment, requirements, st.CreatedAt)
	if err != nil {
		s.report(ctx, st, "chain_read_failed", err)
		return st, nil
	}
	settled, err := reader.Settled(ctx)
	if err != nil {
		s.report(ctx, st, "chain_read_failed", err)
		return st, nil
	}
	if settled {
		hash, err := reader.Identifier(ctx)
		if err != nil {
			s.report(ctx, st, "chain_read_failed", err)
			return st, nil
		}
		return s.markSettled(ctx, st, hash)
	}
	final, err := reader.Final(ctx)
	if err != nil {
		s.report(ctx, st, "chain_read_failed", err)
		return st, nil
	}
	if !final {
		return st, nil
	}
	return s.transition(ctx, st, func(x *x402.Settlement) {
		x.Status, x.TransactionHash = x402.SettlementStatusFailed, nil
	})
}

// markSettled records the pending settlement settled with the chain's
// transaction, resolving a transaction another settlement holds.
//
// An invoice payment records its payment too ([Service.FinishPayment]).
func (s *Service) markSettled(ctx context.Context, st *x402.Settlement, hash string) (*x402.Settlement, error) {
	var out *x402.Settlement
	var err error
	if st.Kind == x402.SettlementKindInvoicePayment {
		var f *FinishedPayment
		if f, err = s.FinishPayment(ctx, st, hash); err == nil {
			out = f.Settlement
		}
	} else {
		out, err = s.transition(ctx, st, func(x *x402.Settlement) {
			x.Status, x.TransactionHash = x402.SettlementStatusSettled, &hash
		})
	}
	if ce, ok := errors.AsType[*x402.ConflictError](err); ok && ce.Rule == x402.RuleTransactionHash {
		return s.resolveConflict(ctx, st, hash)
	}
	return out, err
}

// resolveConflict handles a transaction the chain concluded for st that
// another settlement recorded: a settled holder fails st, a failed holder
// (or one outside the organization) leaves st pending and is logged, and
// a pending holder leaves st pending until the holder is reconciled.
func (s *Service) resolveConflict(ctx context.Context, st *x402.Settlement, hash string) (*x402.Settlement, error) {
	var holder *x402.Settlement
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		var err error
		holder, err = r.X402Settlements.GetByTransactionHash(ctx, st.OrganizationID, st.Network, hash)
		return err
	})
	switch {
	case errors.Is(err, core.ErrNotFound):
		s.log.WarnContext(ctx, "x402 transaction held by a settlement of another organization", "organization_id", st.OrganizationID.String(),
			"settlement", st.ID.String(), "network", st.Network.String())
		return st, nil
	case err != nil:
		return nil, fmt.Errorf("get the x402 settlement of transaction %s: %w", hash, err)
	}
	switch holder.Status {
	case x402.SettlementStatusSettled:
		s.log.WarnContext(ctx, "x402 transaction already recorded", "organization_id", st.OrganizationID.String(),
			"settlement", st.ID.String(), "holder", holder.ID.String(), "network", st.Network.String())
		return s.transition(ctx, st, func(x *x402.Settlement) {
			x.Status, x.TransactionHash, x.ErrorReason = x402.SettlementStatusFailed, nil, new(CodeTransactionAlreadyRecorded)
		})
	case x402.SettlementStatusFailed:
		s.log.WarnContext(ctx, "x402 transaction held by a failed settlement", "organization_id", st.OrganizationID.String(),
			"settlement", st.ID.String(), "holder", holder.ID.String(), "network", st.Network.String())
	}
	return st, nil
}

// transition applies change to the settlement under its lock while it is
// still pending, and returns the settlement as stored.
func (s *Service) transition(ctx context.Context, st *x402.Settlement, change func(*x402.Settlement)) (*x402.Settlement, error) {
	var out *x402.Settlement
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		cur, err := r.X402Settlements.Lock(ctx, st.OrganizationID, st.ID)
		if err != nil {
			return fmt.Errorf("lock x402 settlement %s: %w", st.ID, err)
		}
		out = cur
		if cur.Status != x402.SettlementStatusPending {
			return nil
		}
		change(cur)
		cur.UpdatedAt = s.d.Now()
		return r.X402Settlements.Update(ctx, cur)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// report logs a reconciliation failure left for the next run.
func (s *Service) report(ctx context.Context, st *x402.Settlement, reason string, err error) {
	s.log.WarnContext(ctx, "x402 reconciliation failed", "organization_id", st.OrganizationID.String(),
		"settlement", st.ID.String(), "reason", reason, "error", err.Error(), "network", st.Network.String())
}
