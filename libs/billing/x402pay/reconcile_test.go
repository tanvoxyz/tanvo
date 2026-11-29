package x402pay_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/billing/x402pay"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// chainHash is the transaction the chain shows for a landed payment.
var chainHash = "0x" + strings.Repeat("ef", 32)

// chainReader answers one stored payment's chain reads.
type chainReader struct {
	settled, final       bool
	settledErr, finalErr error
	// before runs before the first read.
	before func()
}

func (c *chainReader) Settled(context.Context) (bool, error) {
	if c.before != nil {
		c.before()
		c.before = nil
	}
	return c.settled, c.settledErr
}

func (c *chainReader) Identifier(context.Context) (string, error) { return chainHash, nil }

func (c *chainReader) Final(context.Context) (bool, error) { return c.final, c.finalErr }

// chainCall is one opening of a reader.
type chainCall struct {
	network      x402.Network
	payment      x402.Object
	requirements x402.Object
	since        time.Time
}

// chainReaders opens the reader named by the stored payment's "id", or
// the landed reader.
type chainReaders struct {
	readers map[string]*chainReader
	calls   []chainCall
}

func (c *chainReaders) For(network x402.Network, payment, requirements x402.Object, since time.Time) (x402.ChainReader, error) {
	c.calls = append(c.calls, chainCall{network, payment, requirements, since})
	id, _ := payment["id"].(string)
	if r, ok := c.readers[id]; ok {
		return r, nil
	}
	return &chainReader{settled: true, final: true}, nil
}

// reconcileEnv is a grant environment whose chain readers are fakes.
type reconcileEnv struct {
	*grantEnv
	chains *chainReaders
}

// source: spec/services/x402/settlements/reconcile_service_spec.rb:8-33
func newReconcile(t *testing.T) *reconcileEnv {
	t.Helper()
	g := newGrantEnv(t)
	chains := &chainReaders{readers: map[string]*chainReader{}}
	g.svc.WithChainReaders(chains)
	return &reconcileEnv{grantEnv: g, chains: chains}
}

// pending stores a pending credit purchase whose stored payment is named
// id, left by a settle with no answer.
func (e *reconcileEnv) pending(t *testing.T, id string, opts ...func(*x402.Settlement)) *x402.Settlement {
	t.Helper()
	return pendingPurchase(t, e.env, e.conn, evmPayer, x402.SettlementKindCreditPurchase, append([]func(*x402.Settlement){
		func(s *x402.Settlement) {
			s.PurchaseSettings = settings("0.001")
			s.ErrorReason = new("no_response")
			s.Payload = x402.Object{"payment": x402.Object{"id": id}, "payment_requirements": x402.Object{"amount": "1000000"}}
		},
	}, opts...)...)
}

func (e *reconcileEnv) reconcile(t *testing.T, s *x402.Settlement) *x402.Settlement {
	t.Helper()
	if err := e.svc.ReconcileSettlement(e.h.Ctx, e.h.OrgID(), kernel.X402SettlementArgs{SettlementID: s.ID}); err != nil {
		t.Fatalf("ReconcileSettlement: %v", err)
	}
	return e.settlement(t, s.ID)
}

func wantState(t *testing.T, s *x402.Settlement, status x402.SettlementStatus, hash *string, reason *string) {
	t.Helper()
	if s.Status != status || !samePtr(s.TransactionHash, hash) || !samePtr(s.ErrorReason, reason) {
		t.Errorf("settlement got = %s %v %v, want = %s %v %v", s.Status, deref(s.TransactionHash), deref(s.ErrorReason), status, deref(hash), deref(reason))
	}
}

func samePtr(a, b *string) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func deref(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

// source: spec/services/x402/settlements/reconcile_service_spec.rb:35-81
func TestReconcileLanded(t *testing.T) {
	e := newReconcile(t)
	s := e.pending(t, "landed")
	got := e.reconcile(t, s)
	wantState(t, got, x402.SettlementStatusSettled, &chainHash, new("no_response"))
	if got.WalletTransactionID.IsZero() || got.CustomerID.IsZero() || got.SubscriptionID.IsZero() {
		t.Errorf("grant got = %v %v %v, want = the agent linked", got.CustomerID, got.SubscriptionID, got.WalletTransactionID)
	}
	if len(e.chains.calls) != 1 {
		t.Fatalf("chain reads got = %d, want = 1", len(e.chains.calls))
	}
	c := e.chains.calls[0]
	if c.network != baseSepolia || c.payment["id"] != "landed" || c.requirements["amount"] != "1000000" || !c.since.Equal(s.CreatedAt) {
		t.Errorf("chain read got = %+v, want = the stored payment since its creation", c)
	}
}

// source: spec/services/x402/settlements/reconcile_service_spec.rb:187-199
func TestReconcileReplacesUnconfirmedHash(t *testing.T) {
	e := newReconcile(t)
	unconfirmed := "0x" + strings.Repeat("cd", 32)
	s := e.pending(t, "landed", func(s *x402.Settlement) { s.ErrorReason, s.TransactionHash = new("settlement_pending"), &unconfirmed })
	wantState(t, e.reconcile(t, s), x402.SettlementStatusSettled, &chainHash, new("settlement_pending"))
}

// source: spec/services/x402/settlements/reconcile_service_spec.rb:201-307
func TestReconcileHeldTransaction(t *testing.T) {
	const otherPayer = "0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed"
	holder := func(e *reconcileEnv, status x402.SettlementStatus) *x402.Settlement {
		return e.pending(t, "holder", func(s *x402.Settlement) {
			s.PayerAddress, s.Status, s.ErrorReason = otherPayer, status, nil
			if status != x402.SettlementStatusFailed {
				s.TransactionHash = &chainHash
			}
			if status == x402.SettlementStatusFailed {
				s.ReconcileAfter = nil
			}
		})
	}

	t.Run("by a settled settlement", func(t *testing.T) {
		e := newReconcile(t)
		h := holder(e, x402.SettlementStatusSettled)
		got := e.reconcile(t, e.pending(t, "landed"))
		wantState(t, got, x402.SettlementStatusFailed, nil, new(x402pay.CodeTransactionAlreadyRecorded))
		if !got.WalletTransactionID.IsZero() {
			t.Error("got a grant, want = none")
		}
		wantState(t, e.settlement(t, h.ID), x402.SettlementStatusSettled, &chainHash, nil)
		if !strings.Contains(e.log.String(), "x402 transaction already recorded") || !strings.Contains(e.log.String(), "holder="+h.ID.String()) {
			t.Errorf("log got = %s, want = the shared transaction", e.log)
		}
	})

	t.Run("by a settled settlement, over an unconfirmed hash", func(t *testing.T) {
		e := newReconcile(t)
		holder(e, x402.SettlementStatusSettled)
		unconfirmed := "0x" + strings.Repeat("cd", 32)
		s := e.pending(t, "landed", func(s *x402.Settlement) { s.ErrorReason, s.TransactionHash = new("settlement_pending"), &unconfirmed })
		wantState(t, e.reconcile(t, s), x402.SettlementStatusFailed, nil, new(x402pay.CodeTransactionAlreadyRecorded))
	})

	t.Run("by a pending settlement, then refuted", func(t *testing.T) {
		e := newReconcile(t)
		h := e.pending(t, "holder", func(s *x402.Settlement) {
			s.PayerAddress, s.TransactionHash, s.ErrorReason = otherPayer, &chainHash, new("settlement_pending")
		})
		s := e.pending(t, "landed")
		wantState(t, e.reconcile(t, s), x402.SettlementStatusPending, nil, new("no_response"))
		if strings.Contains(e.log.String(), "level=WARN") {
			t.Errorf("log got = %s, want = no report", e.log)
		}

		e.chains.readers["holder"] = &chainReader{final: true}
		wantState(t, e.reconcile(t, h), x402.SettlementStatusFailed, nil, new("settlement_pending"))
		got := e.reconcile(t, s)
		wantState(t, got, x402.SettlementStatusSettled, &chainHash, new("no_response"))
		if got.WalletTransactionID.IsZero() {
			t.Error("got no grant, want = one")
		}
	})

	t.Run("by a failed settlement", func(t *testing.T) {
		e := newReconcile(t)
		h := e.pending(t, "holder", func(s *x402.Settlement) { s.PayerAddress, s.TransactionHash = otherPayer, &chainHash })
		e.h.Do(func(ctx context.Context, r port.Repos) error {
			h.Status = x402.SettlementStatusFailed
			return r.X402Settlements.Update(ctx, h)
		})
		s := e.pending(t, "landed")
		wantState(t, e.reconcile(t, s), x402.SettlementStatusPending, nil, new("no_response"))
		if !strings.Contains(e.log.String(), "x402 transaction held by a failed settlement") {
			t.Errorf("log got = %s, want = the held transaction", e.log)
		}
	})
}

// source: spec/services/x402/settlements/reconcile_service_spec.rb:354-456
func TestReconcileUnlanded(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reader *chainReader
		status x402.SettlementStatus
		report bool
	}{
		{"nothing landed", &chainReader{final: true}, x402.SettlementStatusFailed, false},
		{"the chain can still change its answer", &chainReader{}, x402.SettlementStatusPending, false},
		{"the finality read fails", &chainReader{finalErr: x402.ErrChainInconclusive}, x402.SettlementStatusPending, true},
		{"the chain is unreachable", &chainReader{settledErr: x402.ErrChainUnreachable}, x402.SettlementStatusPending, true},
		{"the chain is inconclusive", &chainReader{settledErr: x402.ErrChainInconclusive}, x402.SettlementStatusPending, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newReconcile(t)
			e.chains.readers["unlanded"] = tc.reader
			unconfirmed := "0x" + strings.Repeat("cd", 32)
			s := e.pending(t, "unlanded", func(s *x402.Settlement) { s.TransactionHash = &unconfirmed })
			got := e.reconcile(t, s)
			hash := &unconfirmed
			if tc.status == x402.SettlementStatusFailed {
				hash = nil
			}
			wantState(t, got, tc.status, hash, new("no_response"))
			reported := strings.Contains(e.log.String(), "reason=chain_read_failed")
			if reported != tc.report {
				t.Errorf("reported got = %v, want = %v (log %s)", reported, tc.report, e.log)
			}
		})
	}
}

// source: spec/services/x402/settlements/reconcile_service_spec.rb:83-101
func TestReconcileInvoicePayment(t *testing.T) {
	e := newReconcile(t)
	s := invoicePayment(t, e.env, e.conn, payable(e.env, 100), func(s *x402.Settlement) {
		s.Payload = x402.Object{"payment": x402.Object{"id": "landed"}}
	})
	got := e.reconcile(t, s)
	wantState(t, got, x402.SettlementStatusSettled, &chainHash, nil)
	if !got.WalletTransactionID.IsZero() {
		t.Error("got a grant, want = none")
	}
	_, inv, ps := e.stored(t, s)
	if len(ps) != 1 || got.PaymentID != ps[0].ID || ps[0].Amount != 100 || inv.PaymentStatus != core.PaymentStatusSucceeded {
		t.Errorf("got = %d payments, linked %v, invoice %s, want = the payment of 100 linked and the invoice paid", len(ps), got.PaymentID, inv.PaymentStatus)
	}
}

// source: spec/services/x402/settlements/reconcile_service_spec.rb:492-631,683-718
func TestReconcileResolved(t *testing.T) {
	t.Run("a granted purchase is not read again", func(t *testing.T) {
		e := newReconcile(t)
		s := e.grant(t, e.settled(t, 1000))
		got := e.reconcile(t, s)
		if len(e.chains.calls) != 0 || got.WalletTransactionID != s.WalletTransactionID {
			t.Errorf("got %d chain reads and %v, want = none and %v", len(e.chains.calls), got.WalletTransactionID, s.WalletTransactionID)
		}
	})

	for _, merchant := range []bool{false, true} {
		t.Run("a settled purchase awaiting its grant", func(t *testing.T) {
			e := newReconcile(t)
			s := e.settled(t, 1000, func(s *x402.Settlement) {
				if merchant {
					s.SettledBy = x402.SettledByMerchant
				}
			})
			got := e.reconcile(t, s)
			if len(e.chains.calls) != 0 || got.WalletTransactionID.IsZero() {
				t.Errorf("got %d chain reads and %v, want = none and a grant", len(e.chains.calls), got.WalletTransactionID)
			}
		})
	}

	t.Run("a failing grant leaves the purchase due", func(t *testing.T) {
		e := newReconcile(t)
		s := e.settled(t, 1000)
		e.h.Do(func(ctx context.Context, r port.Repos) error {
			e.plan.Status = catalog.PlanStatusDeleted
			return r.Plans.Update(ctx, e.plan)
		})
		got := e.reconcile(t, s)
		if !got.WalletTransactionID.IsZero() || got.Status != x402.SettlementStatusSettled {
			t.Errorf("got %s %v, want = settled without a grant", got.Status, got.WalletTransactionID)
		}
		if !strings.Contains(e.log.String(), "reason=credit_grant_failed") {
			t.Errorf("log got = %s, want = the grant failure", e.log)
		}
	})

	t.Run("a failed purchase grants nothing", func(t *testing.T) {
		e := newReconcile(t)
		s := e.pending(t, "landed", func(s *x402.Settlement) { s.Status, s.ReconcileAfter = x402.SettlementStatusFailed, nil })
		got := e.reconcile(t, s)
		if len(e.chains.calls) != 0 || !got.WalletTransactionID.IsZero() {
			t.Errorf("got %d chain reads and %v, want = none", len(e.chains.calls), got.WalletTransactionID)
		}
	})

	t.Run("a row resolved after it was loaded", func(t *testing.T) {
		e := newReconcile(t)
		var s *x402.Settlement
		e.chains.readers["raced"] = &chainReader{settled: true, final: true, before: func() {
			e.h.Do(func(ctx context.Context, r port.Repos) error {
				cur, err := r.X402Settlements.Get(ctx, s.OrganizationID, s.ID)
				if err != nil {
					return err
				}
				cur.Status, cur.TransactionHash, cur.ErrorReason = x402.SettlementStatusFailed, nil, new("invalid_payload")
				return r.X402Settlements.Update(ctx, cur)
			})
		}}
		s = e.pending(t, "raced")
		got := e.reconcile(t, s)
		wantState(t, got, x402.SettlementStatusFailed, nil, new("invalid_payload"))
		if !got.WalletTransactionID.IsZero() {
			t.Error("got a grant, want = none")
		}
	})

	t.Run("a missing settlement", func(t *testing.T) {
		e := newReconcile(t)
		err := e.svc.ReconcileSettlement(e.h.Ctx, e.h.OrgID(), kernel.X402SettlementArgs{SettlementID: core.NewID[core.X402SettlementID](e.h.IDs)})
		if err != nil {
			t.Errorf("got = %v, want = nil", err)
		}
	})

	t.Run("no chain readers", func(t *testing.T) {
		e := newReconcile(t)
		e.svc.WithChainReaders(nil)
		err := e.svc.ReconcileSettlement(e.h.Ctx, e.h.OrgID(), kernel.X402SettlementArgs{SettlementID: e.pending(t, "landed").ID})
		if !errors.Is(err, x402pay.ErrNoChainReaders) {
			t.Errorf("got = %v, want = %v", err, x402pay.ErrNoChainReaders)
		}
	})
}

// source: spec/jobs/clock/reconcile_x402_settlements_job_spec.rb
func TestReconcileSettlementsEnqueuesDue(t *testing.T) {
	e := newReconcile(t)
	at := e.h.Now().Add(10 * time.Minute)
	due := e.pending(t, "due")
	open := e.pending(t, "open", func(s *x402.Settlement) {
		s.PayerAddress = "0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed"
		s.ReconcileAfter = new(at.Add(time.Minute))
	})
	ungranted := e.settled(t, 1000, func(s *x402.Settlement) { s.UpdatedAt = at.Add(-3 * time.Minute) })
	young := e.settled(t, 1000, func(s *x402.Settlement) {
		s.UpdatedAt, s.PaymentDigest, s.TransactionHash = at.Add(-time.Minute), "young", new("0x"+strings.Repeat("ab", 32))
	})
	if err := e.svc.ReconcileSettlements(e.h.Ctx, e.h.OrgID(), kernel.InstantArgs{At: at}); err != nil {
		t.Fatalf("ReconcileSettlements: %v", err)
	}
	var got []core.X402SettlementID
	for _, j := range e.h.Store.Jobs() {
		if j.Kind != kernel.JobReconcileX402Settlement {
			continue
		}
		var a kernel.X402SettlementArgs
		if err := json.Unmarshal(j.Args, &a); err != nil {
			t.Fatal(err)
		}
		if j.Queue != port.QueuePayments || j.UniqueKey != "x402_settlement:"+a.SettlementID.String()+":reconcile" {
			t.Errorf("job got = %s %s, want = the payments queue, unique per settlement", j.Queue, j.UniqueKey)
		}
		got = append(got, a.SettlementID)
	}
	if want := []core.X402SettlementID{due.ID, ungranted.ID}; !slices.Equal(got, want) {
		t.Errorf("enqueued got = %v, want = %v (not %v, %v)", got, want, open.ID, young.ID)
	}
}
