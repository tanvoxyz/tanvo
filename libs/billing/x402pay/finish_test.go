package x402pay_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/payment"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// payable is a finalized USD invoice of total cents.
func payable(e *env, total int64) *invoice.Invoice {
	return e.h.StoredInvoice(e.h.Customer(), func(inv *invoice.Invoice) {
		inv.Status, inv.TotalAmount = invoice.StatusFinalized, total
	})
}

// invoicePayment stores a pending x402 payment of 100 cents of inv.
func invoicePayment(t *testing.T, e *env, c *x402.Connection, inv *invoice.Invoice, opts ...func(*x402.Settlement)) *x402.Settlement {
	t.Helper()
	return pendingPurchase(t, e, c, evmPayer, x402.SettlementKindInvoicePayment, append([]func(*x402.Settlement){
		func(s *x402.Settlement) { s.InvoiceID = inv.ID },
	}, opts...)...)
}

// settledAttempt makes s settled with a transaction of its own.
func settledAttempt(s *x402.Settlement) {
	hash := "0x" + strings.Repeat("0", 32) + strings.ReplaceAll(s.ID.String(), "-", "")
	s.Status, s.TransactionHash, s.ReconcileAfter = x402.SettlementStatusSettled, &hash, nil
}

func (e *env) stored(t *testing.T, s *x402.Settlement) (*x402.Settlement, *invoice.Invoice, []*payment.Payment) {
	t.Helper()
	var st *x402.Settlement
	var inv *invoice.Invoice
	var ps []*payment.Payment
	e.h.Do(func(ctx context.Context, r port.Repos) error {
		var err error
		if st, err = r.X402Settlements.Get(ctx, s.OrganizationID, s.ID); err != nil {
			return err
		}
		if inv, err = r.Invoices.Get(ctx, s.OrganizationID, s.InvoiceID); err != nil {
			return err
		}
		ps, err = r.Payments.ListByPayable(ctx, s.OrganizationID, payment.InvoicePayable(s.InvoiceID))
		return err
	})
	return st, inv, ps
}

// source: spec/services/x402/invoices/finish_payment_service_spec.rb
func TestFinishPayment(t *testing.T) {
	setup := func(t *testing.T, total int64, opts ...func(*x402.Settlement)) (*env, *x402.Settlement) {
		t.Helper()
		r := newReconcile(t)
		return r.env, invoicePayment(t, r.env, r.conn, payable(r.env, total), opts...)
	}
	// source: spec/services/x402/invoices/finish_payment_service_spec.rb:19-43
	t.Run("records the payment of a landed attempt", func(t *testing.T) {
		e, s := setup(t, 100)
		res, err := e.svc.FinishPayment(e.h.Ctx, s, chainHash)
		if err != nil {
			t.Fatalf("FinishPayment: %v", err)
		}
		st, inv, ps := e.stored(t, s)
		if st.Status != x402.SettlementStatusSettled || st.TransactionHash == nil || *st.TransactionHash != chainHash || st.ErrorReason != nil {
			t.Errorf("settlement: got = %s %v %v, want = settled %s without a reason", st.Status, st.TransactionHash, st.ErrorReason, chainHash)
		}
		if len(ps) != 1 || ps[0].Kind != payment.KindX402 || ps[0].Amount != 100 || ps[0].Status != payment.StateSucceeded {
			t.Fatalf("payments: got = %+v, want = one succeeded x402 payment of 100", ps)
		}
		if res.Payment == nil || res.Payment.ID != ps[0].ID || st.PaymentID != ps[0].ID {
			t.Errorf("payment: got = %v linked %v, want = %v", res.Payment, st.PaymentID, ps[0].ID)
		}
		if inv.PaymentStatus != core.PaymentStatusSucceeded || inv.TotalPaidAmount != 100 {
			t.Errorf("invoice: got = %s paid %d, want = succeeded paid 100", inv.PaymentStatus, inv.TotalPaidAmount)
		}
	})
	// source: spec/services/x402/invoices/finish_payment_service_spec.rb:54-89
	for name, reason := range map[string]*string{"": nil, " with the reason of an unconfirmed settle": new("settlement_pending")} {
		t.Run("when the payment cannot be recorded"+name, func(t *testing.T) {
			e, s := setup(t, 50, func(s *x402.Settlement) { s.ErrorReason = reason })
			res, err := e.svc.FinishPayment(e.h.Ctx, s, chainHash)
			if err != nil {
				t.Fatalf("FinishPayment: %v", err)
			}
			st, inv, ps := e.stored(t, s)
			if st.Status != x402.SettlementStatusSettled || !st.PaymentID.IsZero() || st.ErrorReason == nil || *st.ErrorReason != x402.ReasonPaymentNotRecorded {
				t.Errorf("settlement: got = %s %v %v, want = settled, no payment, payment_not_recorded", st.Status, st.PaymentID, st.ErrorReason)
			}
			if res.Payment != nil || len(ps) != 0 || inv.PaymentStatus != core.PaymentStatusPending {
				t.Errorf("got = %v, %d payments, invoice %s, want = no payment, invoice pending", res.Payment, len(ps), inv.PaymentStatus)
			}
			if !strings.Contains(e.log.String(), "x402 invoice payment not recorded") {
				t.Errorf("log: got = %q, want = the failure reported", e.log.String())
			}
		})
	}
	// source: spec/services/x402/invoices/finish_payment_service_spec.rb:91-101
	t.Run("with a settled attempt", func(t *testing.T) {
		e, s := setup(t, 100, settledAttempt)
		if _, err := e.svc.FinishPayment(e.h.Ctx, s, chainHash); err != nil {
			t.Fatalf("FinishPayment: %v", err)
		}
		st, _, ps := e.stored(t, s)
		if *st.TransactionHash != *s.TransactionHash || len(ps) != 1 {
			t.Errorf("got = %s and %d payments, want = %s kept and one payment", *st.TransactionHash, len(ps), *s.TransactionHash)
		}
	})
	// source: spec/services/x402/invoices/finish_payment_service_spec.rb:103-109
	t.Run("with a failed attempt", func(t *testing.T) {
		e, s := setup(t, 100, func(s *x402.Settlement) { s.Status, s.ReconcileAfter = x402.SettlementStatusFailed, nil })
		if _, err := e.svc.FinishPayment(e.h.Ctx, s, chainHash); err != nil {
			t.Fatalf("FinishPayment: %v", err)
		}
		if _, _, ps := e.stored(t, s); len(ps) != 0 {
			t.Errorf("payments: got = %d, want = 0", len(ps))
		}
	})
	// source: spec/services/x402/invoices/finish_payment_service_spec.rb:111-122
	t.Run("with the transaction held by another attempt", func(t *testing.T) {
		e, s := setup(t, 100)
		c := e.connection([]x402.Network{baseSepolia}, map[x402.Family]string{x402.FamilyEVM: otherPayTo})
		pendingPurchase(t, e, c, "0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed", x402.SettlementKindCreditPurchase, func(o *x402.Settlement) {
			o.Status, o.TransactionHash, o.ReconcileAfter = x402.SettlementStatusSettled, &chainHash, nil
		})
		_, err := e.svc.FinishPayment(e.h.Ctx, s, chainHash)
		if ce, ok := errors.AsType[*x402.ConflictError](err); !ok || ce.Rule != x402.RuleTransactionHash {
			t.Errorf("FinishPayment: got = %v, want = a %s conflict", err, x402.RuleTransactionHash)
		}
		if st, _, _ := e.stored(t, s); st.Status != x402.SettlementStatusPending {
			t.Errorf("status: got = %s, want = pending", st.Status)
		}
	})
}

// source: spec/services/x402/settlements/reconcile_service_spec.rb:620-680
func TestReconcileUnpaidInvoicePayment(t *testing.T) {
	t.Run("records the payment and keeps the transaction", func(t *testing.T) {
		e := newReconcile(t)
		s := invoicePayment(t, e.env, e.conn, payable(e.env, 100), settledAttempt)
		got := e.reconcile(t, s)
		if got.PaymentID.IsZero() || *got.TransactionHash != *s.TransactionHash || len(e.chains.calls) != 0 {
			t.Errorf("got = payment %v hash %s, %d chain reads, want = a payment, %s, none", got.PaymentID, *got.TransactionHash, len(e.chains.calls), *s.TransactionHash)
		}
	})
	t.Run("when its payment was not recorded", func(t *testing.T) {
		e := newReconcile(t)
		s := invoicePayment(t, e.env, e.conn, payable(e.env, 50), settledAttempt, func(s *x402.Settlement) {
			s.ErrorReason = new(x402.ReasonPaymentNotRecorded)
		})
		e.reconcile(t, s)
		if _, _, ps := e.stored(t, s); len(ps) != 0 || strings.Contains(e.log.String(), "not recorded") {
			t.Errorf("got = %d payments, log %q, want = none and nothing reported again", len(ps), e.log.String())
		}
	})
}

// source: spec/jobs/clock/reconcile_x402_settlements_job_spec.rb:78-103
func TestReconcileSettlementsEnqueuesPaymentRetries(t *testing.T) {
	e := newReconcile(t)
	inv := payable(e.env, 100)
	old := e.h.Now().Add(-3 * time.Minute)
	aged := func(s *x402.Settlement) { s.UpdatedAt = old }
	due := invoicePayment(t, e.env, e.conn, inv, settledAttempt, aged)
	invoicePayment(t, e.env, e.conn, inv, settledAttempt, aged, func(s *x402.Settlement) { s.ErrorReason = new(x402.ReasonPaymentNotRecorded) })
	invoicePayment(t, e.env, e.conn, inv, settledAttempt)
	if err := e.svc.ReconcileSettlements(e.h.Ctx, e.h.OrgID(), kernel.InstantArgs{At: e.h.Now()}); err != nil {
		t.Fatalf("ReconcileSettlements: %v", err)
	}
	var got []string
	for _, j := range e.h.Store.Jobs() {
		if j.Kind == kernel.JobReconcileX402Settlement {
			got = append(got, j.UniqueKey)
		}
	}
	if want := []string{"x402_settlement:" + due.ID.String() + ":reconcile"}; !slices.Equal(got, want) {
		t.Errorf("enqueued: got = %v, want = %v", got, want)
	}
}
