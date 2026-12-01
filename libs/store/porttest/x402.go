package porttest

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/payment"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// x402Payout is the EVM payout address of the fixtures.
const x402Payout = "0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed"

// solanaPayout is a Solana address of the fixtures.
const solanaPayout = "2wKupLR9q6wXYppw8Gr2NvWxKBUqm4PPJKkQfoxHDBg4"

// x402FixtureConnection returns a Base Sepolia connection of org.
//
// source: spec/factories/x402/connections.rb
func x402FixtureConnection(e *env, org core.OrganizationID, code string) *x402.Connection {
	return &x402.Connection{
		ID: core.NewID[core.X402ConnectionID](e.ids), OrganizationID: org, Code: code, Name: "Coinbase CDP",
		Facilitator: x402.FacilitatorCoinbaseCDP, Asset: x402.AssetUSDC,
		Networks:            []x402.Network{x402.NetworkBaseSepolia, x402.NetworkSolanaDevnet},
		PayoutAddresses:     map[x402.Family]string{x402.FamilyEVM: x402Payout, x402.FamilySVM: "2wKupLR9q6wXYppw8Gr2NvWxKBUqm4PPJKkQfoxHDBg4"},
		AllowedOrigins:      []string{"https://api.example.com"},
		AutoCreateCustomers: true, Secrets: []byte("sealed"), CreatedAt: now, UpdatedAt: now,
	}
}

// x402FixtureSettlement returns a settled credit purchase through c; n
// makes its payer, hash and digest unique.
//
// source: spec/factories/x402/settlements.rb
func x402FixtureSettlement(e *env, c *x402.Connection, n int) *x402.Settlement {
	return &x402.Settlement{
		ID: core.NewID[core.X402SettlementID](e.ids), OrganizationID: c.OrganizationID, ConnectionID: c.ID,
		Kind: x402.SettlementKindCreditPurchase, Status: x402.SettlementStatusSettled, SettledBy: x402.SettledByTanvo,
		Network: x402.NetworkBaseSepolia, Asset: "0x036CbD53842c5426634e7929541eC2318f3dCF7e",
		PayerAddress: fmt.Sprintf("0x%040x", n), PayeeAddress: x402Payout,
		SettledAmountAtomic: big.NewInt(1_000_000), SettledAmountCents: 100,
		TransactionHash: ptr(fmt.Sprintf("0x%064x", n)), PaymentDigest: fmt.Sprintf("%064x", n),
		PurchaseSettings: x402.Object{"plan_code": "agent_api", "wallet_code": "agent_credits"},
		Payload:          x402.Object{"x402Version": "2", "payload": x402.Object{"amounts": []any{"1", "2"}}},
		CreatedAt:        now, UpdatedAt: now,
	}
}

// x402Cmp compares the atomic amounts by value.
var x402Cmp = cmp.Comparer(func(a, b *big.Int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Cmp(b) == 0
})

// x402Pending makes s a pending attempt.
func x402Pending(s *x402.Settlement, reconcile time.Time) *x402.Settlement {
	s.Status, s.TransactionHash, s.ReconcileAfter = x402.SettlementStatusPending, nil, &reconcile
	return s
}

// x402Failed makes s a failed attempt.
func x402Failed(s *x402.Settlement) *x402.Settlement {
	s.Status, s.TransactionHash, s.ErrorReason = x402.SettlementStatusFailed, nil, ptr("invalid_exact_evm_payload_signature")
	return s
}

// x402InvoicePayment makes s the payment of inv.
func x402InvoicePayment(s *x402.Settlement, inv core.InvoiceID) *x402.Settlement {
	s.Kind, s.InvoiceID, s.PurchaseSettings = x402.SettlementKindInvoicePayment, inv, nil
	return s
}

// wantX402Conflict fails the test unless err breaks rule.
func wantX402Conflict(t *testing.T, what string, err error, rule string) {
	t.Helper()
	wantErr(t, what, err, core.ErrConflict)
	var c *x402.ConflictError
	if !errors.As(err, &c) || c.Rule != rule {
		t.Errorf("%s rule got = %v, want = %s", what, err, rule)
	}
}

func testX402(t *testing.T, h Harness) {
	t.Run("connections", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, h)
		a, b := e.twoOrgs()
		org := a.OrganizationID
		conn := x402FixtureConnection(e, org, "cdp")
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Create()", r.X402Connections.Create(ctx, conn))
			got, err := r.X402Connections.Get(ctx, org, conn.ID)
			noErr(t, "Get()", err)
			equal(t, "Get()", got, conn, x402Cmp)
			got, err = r.X402Connections.GetByCode(ctx, org, "cdp")
			noErr(t, "GetByCode()", err)
			equal(t, "GetByCode()", got, conn, x402Cmp)
			_, err = r.X402Connections.Get(ctx, b.OrganizationID, conn.ID)
			wantErr(t, "Get() from another organization", err, core.ErrNotFound)
			_, err = r.X402Connections.GetByCode(ctx, org, "other")
			wantErr(t, "GetByCode() unknown", err, core.ErrNotFound)

			// source: spec/models/x402/connection_spec.rb:206-210
			dup := x402FixtureConnection(e, org, "cdp")
			wantErr(t, "Create() with a taken code", r.X402Connections.Create(ctx, dup), core.ErrConflict)
			// source: spec/models/x402/connection_spec.rb:63-67
			noErr(t, "Create() in another organization", r.X402Connections.Create(ctx, x402FixtureConnection(e, b.OrganizationID, "cdp")))

			conn.Name, conn.Networks = "Renamed", []x402.Network{x402.NetworkBaseSepolia}
			conn.UpdatedAt = at(time.Hour)
			noErr(t, "Update()", r.X402Connections.Update(ctx, conn))
			got, err = r.X402Connections.Get(ctx, org, conn.ID)
			noErr(t, "Get() updated", err)
			equal(t, "Get() updated", got, conn, x402Cmp)

			// source: spec/models/x402/connection_spec.rb:212-216
			conn.DeletedAt = ptr(at(2 * time.Hour))
			noErr(t, "Update() discarded", r.X402Connections.Update(ctx, conn))
			_, err = r.X402Connections.GetByCode(ctx, org, "cdp")
			wantErr(t, "GetByCode() discarded", err, core.ErrNotFound)
			got, err = r.X402Connections.Get(ctx, org, conn.ID)
			noErr(t, "Get() discarded", err)
			equal(t, "Get() discarded", got, conn, x402Cmp)
			noErr(t, "Create() with a freed code", r.X402Connections.Create(ctx, dup))

			locked, err := r.X402Connections.Lock(ctx, org, dup.ID)
			noErr(t, "Lock()", err)
			equal(t, "Lock()", locked, dup, x402Cmp)
			_, err = r.X402Connections.Lock(ctx, b.OrganizationID, dup.ID)
			wantErr(t, "Lock() from another organization", err, core.ErrNotFound)
			return nil
		})
	})

	t.Run("connection listing", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:262-282")
		e := newEnv(t, h)
		a, b := e.twoOrgs()
		org := a.OrganizationID
		older, newer, gone := x402FixtureConnection(e, org, "older"), x402FixtureConnection(e, org, "newer"), x402FixtureConnection(e, org, "gone")
		newer.CreatedAt, newer.AllowedOrigins = at(time.Hour), []string{}
		gone.CreatedAt, gone.DeletedAt = at(2*time.Hour), ptr(at(3*time.Hour))
		e.tx(func(ctx context.Context, r port.Repos) error {
			for _, c := range []*x402.Connection{older, newer, gone, x402FixtureConnection(e, b.OrganizationID, "theirs")} {
				noErr(t, "Create()", r.X402Connections.Create(ctx, c))
			}
			first, err := r.X402Connections.List(ctx, org, core.PageRequest{Size: 1})
			noErr(t, "List()", err)
			equal(t, "List() first page", first.Items, []*x402.Connection{newer}, x402Cmp)
			if first.NextToken == "" {
				t.Fatalf("List() first page: got no next token, want one")
			}
			second, err := r.X402Connections.List(ctx, org, core.PageRequest{Size: 1, Token: first.NextToken})
			noErr(t, "List() second page", err)
			equal(t, "List() second page", second.Items, []*x402.Connection{older}, x402Cmp)
			if second.NextToken != "" {
				t.Errorf("List() second page: got next token = %q, want none", second.NextToken)
			}
			return nil
		})
	})

	t.Run("settlements", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, h)
		a, b := e.twoOrgs()
		org := a.OrganizationID
		conn := x402FixtureConnection(e, org, "cdp")
		s := x402FixtureSettlement(e, conn, 1)
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Create() connection", r.X402Connections.Create(ctx, conn))
			noErr(t, "Create()", r.X402Settlements.Create(ctx, s))
			got, err := r.X402Settlements.Get(ctx, org, s.ID)
			noErr(t, "Get()", err)
			equal(t, "Get()", got, s, x402Cmp)
			_, err = r.X402Settlements.Get(ctx, b.OrganizationID, s.ID)
			wantErr(t, "Get() from another organization", err, core.ErrNotFound)

			// source: spec/models/x402/settlement_spec.rb:240-250
			changed := *s
			changed.Status, changed.ErrorReason = x402.SettlementStatusFailed, ptr("reverted")
			changed.Payload = x402.Object{"reverted": true}
			changed.PayerAddress, changed.PaymentDigest = "0xother", "other"
			changed.UpdatedAt = at(time.Hour)
			noErr(t, "Update()", r.X402Settlements.Update(ctx, &changed))
			got, err = r.X402Settlements.Get(ctx, org, s.ID)
			noErr(t, "Get() updated", err)
			want := *s
			want.Status, want.ErrorReason, want.Payload, want.UpdatedAt = changed.Status, changed.ErrorReason, changed.Payload, changed.UpdatedAt
			equal(t, "Get() updated keeps the verified facts", got, &want, x402Cmp)
			return nil
		})
	})

	t.Run("lookups", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, h)
		p, other := subscriptionFixtures(e)
		org := p.org
		conn := x402FixtureConnection(e, org, "cdp")
		sub := p.newSub(e, "x402_sub")
		w := wallet.New(org, core.NewID[core.WalletID](e.ids), p.customer.ID, p.customer.Currency, money.MustParse("1"), now)
		if w.Currency.Code() == "" {
			w.Currency = walletEUR
		}
		wt := &wallet.Transaction{
			ID: core.NewID[core.WalletTransactionID](e.ids), OrganizationID: org, WalletID: w.ID,
			TransactionType: wallet.TransactionTypeInbound, TransactionStatus: wallet.TransactionStatusPurchased,
			Status: wallet.SettlementStatusSettled, Source: wallet.TransactionSourceX402, Currency: w.Currency,
			Amount: 1000, CreditAmount: money.MustParse("1000"), Priority: 50, SettledAt: ptr(now), CreatedAt: now, UpdatedAt: now,
		}
		pay := &payment.Payment{
			ID: core.NewID[core.PaymentID](e.ids), OrganizationID: org, Payable: payment.InvoicePayable(walletFixtureInvoice(e, p.entity, p.customer.ID, "X402-1")),
			CustomerID: p.customer.ID, Kind: payment.KindX402, Status: payment.StateSucceeded, Amount: 1000,
			Currency: w.Currency, PaidAt: ptr(now), CreatedAt: now, UpdatedAt: now,
		}
		granted := x402FixtureSettlement(e, conn, 1)
		granted.CustomerID, granted.SubscriptionID, granted.WalletTransactionID, granted.PaymentID = p.customer.ID, sub.ID, wt.ID, pay.ID
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Create() connection", r.X402Connections.Create(ctx, conn))
			noErr(t, "Create() subscription", r.Subscriptions.Create(ctx, sub))
			noErr(t, "Create() wallet", r.Wallets.Create(ctx, w))
			noErr(t, "Create() wallet transaction", r.WalletTransactions.Create(ctx, wt))
			noErr(t, "Create() payment", r.Payments.Create(ctx, pay))
			noErr(t, "Create() settlement", r.X402Settlements.Create(ctx, granted))
			noErr(t, "Create() ungranted settlement", r.X402Settlements.Create(ctx, x402FixtureSettlement(e, conn, 2)))

			got, err := r.X402Settlements.GetByWalletTransaction(ctx, org, p.customer.ID, wt.ID)
			noErr(t, "GetByWalletTransaction()", err)
			equal(t, "GetByWalletTransaction()", got, granted, x402Cmp)
			_, err = r.X402Settlements.GetByWalletTransaction(ctx, org, p.other.ID, wt.ID)
			wantErr(t, "GetByWalletTransaction() of another customer", err, core.ErrNotFound)
			_, err = r.X402Settlements.GetByWalletTransaction(ctx, other.org, p.customer.ID, wt.ID)
			wantErr(t, "GetByWalletTransaction() from another organization", err, core.ErrNotFound)

			got, err = r.X402Settlements.GetByPayment(ctx, org, pay.ID)
			noErr(t, "GetByPayment()", err)
			equal(t, "GetByPayment()", got, granted, x402Cmp)
			_, err = r.X402Settlements.GetByPayment(ctx, other.org, pay.ID)
			wantErr(t, "GetByPayment() from another organization", err, core.ErrNotFound)
			_, err = r.X402Settlements.GetByPayment(ctx, org, core.NewID[core.PaymentID](e.ids))
			wantErr(t, "GetByPayment() unknown", err, core.ErrNotFound)
			return nil
		})
		dup := x402FixtureSettlement(e, conn, 3)
		dup.CustomerID, dup.SubscriptionID, dup.WalletTransactionID = p.customer.ID, sub.ID, wt.ID
		wantX402Conflict(t, "Create() with a granted wallet transaction", e.txErr(func(ctx context.Context, r port.Repos) error {
			return r.X402Settlements.Create(ctx, dup)
		}), x402.RuleWalletTransaction)
	})

	// source: spec/services/x402/credit_purchases/purchase_service_spec.rb:653-733
	t.Run("live digest lookup", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, h)
		a, b := e.twoOrgs()
		org := a.OrganizationID
		conn := x402FixtureConnection(e, org, "cdp")
		other := x402FixtureConnection(e, b.OrganizationID, "cdp")
		keyed := x402FixtureSettlement(e, conn, 1)
		keyed.RequestKeyDigest = x402.RequestKeyDigestOf(ptr("agent-request-0001"))
		pending := x402Pending(x402FixtureSettlement(e, conn, 2), at(time.Minute))
		failed := x402Failed(x402FixtureSettlement(e, conn, 3))
		foreign := x402FixtureSettlement(e, other, 4)
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Create() connection", r.X402Connections.Create(ctx, conn))
			noErr(t, "Create() other connection", r.X402Connections.Create(ctx, other))
			for _, s := range []*x402.Settlement{keyed, pending, failed, foreign} {
				noErr(t, "Create()", r.X402Settlements.Create(ctx, s))
			}
			got, err := r.X402Settlements.GetLiveByDigest(ctx, org, keyed.PaymentDigest)
			noErr(t, "GetLiveByDigest() settled", err)
			equal(t, "GetLiveByDigest() settled", got, keyed, x402Cmp)
			got, err = r.X402Settlements.GetLiveByDigest(ctx, org, pending.PaymentDigest)
			noErr(t, "GetLiveByDigest() pending", err)
			equal(t, "GetLiveByDigest() pending", got, pending, x402Cmp)
			_, err = r.X402Settlements.GetLiveByDigest(ctx, org, failed.PaymentDigest)
			wantErr(t, "GetLiveByDigest() failed", err, core.ErrNotFound)
			_, err = r.X402Settlements.GetLiveByDigest(ctx, org, foreign.PaymentDigest)
			wantErr(t, "GetLiveByDigest() of another organization", err, core.ErrNotFound)
			got, err = r.X402Settlements.GetByTransactionHash(ctx, org, keyed.Network, *keyed.TransactionHash)
			noErr(t, "GetByTransactionHash()", err)
			equal(t, "GetByTransactionHash()", got, keyed, x402Cmp)
			_, err = r.X402Settlements.GetByTransactionHash(ctx, org, x402.NetworkBase, *keyed.TransactionHash)
			wantErr(t, "GetByTransactionHash() on another network", err, core.ErrNotFound)
			_, err = r.X402Settlements.GetByTransactionHash(ctx, org, foreign.Network, *foreign.TransactionHash)
			wantErr(t, "GetByTransactionHash() of another organization", err, core.ErrNotFound)
			return nil
		})
	})

	// source: spec/models/x402/settlement_spec.rb:67-89
	t.Run("grant retries and reconciliation work", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, h)
		a, b := e.twoOrgs()
		org := a.OrganizationID
		conn := x402FixtureConnection(e, org, "cdp")
		other := x402FixtureConnection(e, b.OrganizationID, "cdp")
		aged := func(s *x402.Settlement, ago time.Duration) *x402.Settlement {
			s.CreatedAt, s.UpdatedAt = at(-ago), at(-ago)
			return s
		}
		due := aged(x402FixtureSettlement(e, conn, 11), 4*time.Minute)
		recorded := aged(x402FixtureSettlement(e, conn, 12), 3*time.Minute)
		recorded.SettledBy = x402.SettledByMerchant
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Create() connection", r.X402Connections.Create(ctx, conn))
			noErr(t, "Create() other connection", r.X402Connections.Create(ctx, other))
			for _, s := range []*x402.Settlement{
				due, recorded,
				aged(x402FixtureSettlement(e, conn, 13), time.Minute),
				aged(x402Pending(x402FixtureSettlement(e, conn, 14), at(time.Hour)), 3*time.Minute),
				aged(x402Failed(x402FixtureSettlement(e, conn, 15)), 3*time.Minute),
				aged(x402Pending(x402FixtureSettlement(e, other, 16), at(5*time.Minute)), 3*time.Minute),
			} {
				noErr(t, "Create()", r.X402Settlements.Create(ctx, s))
			}
			got, err := r.X402Settlements.ListGrantRetryDue(ctx, org, now.Add(-x402.GrantRetryDelay))
			noErr(t, "ListGrantRetryDue()", err)
			equal(t, "ListGrantRetryDue()", got, []*x402.Settlement{due, recorded}, x402Cmp)
			got, err = r.X402Settlements.ListGrantRetryDue(ctx, b.OrganizationID, now)
			noErr(t, "ListGrantRetryDue() other organization", err)
			equal(t, "ListGrantRetryDue() other organization", len(got), 0)

			for _, tc := range []struct {
				at   time.Time
				want []core.OrganizationID
			}{
				{at(-3 * time.Minute), nil},
				{now, []core.OrganizationID{org}},
				{at(10 * time.Minute), sortedOrgs(org, b.OrganizationID)},
			} {
				orgs, err := r.Organizations.WithWork(ctx, organization.WorkX402Reconciliation, tc.at)
				noErr(t, "WithWork()", err)
				orgs = slices.DeleteFunc(orgs, func(o core.OrganizationID) bool { return o != org && o != b.OrganizationID })
				if !slices.Equal(orgs, tc.want) {
					t.Errorf("WithWork(x402_reconciliation, %v) got = %v, want = %v", tc.at, orgs, tc.want)
				}
			}
			return nil
		})
	})

	// source: app/models/x402/settlement.rb:41-45 (payment_retry_due)
	t.Run("payment retries", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, h)
		a, b := e.twoOrgs()
		org := a.OrganizationID
		p := invoiceFixtureParents(e, a)
		conn := x402FixtureConnection(e, org, "cdp")
		n := 200
		var inv core.InvoiceID
		unpaid := func(ago time.Duration, opts ...func(*x402.Settlement)) *x402.Settlement {
			n++
			s := x402InvoicePayment(x402FixtureSettlement(e, conn, n), inv)
			s.CreatedAt, s.UpdatedAt = at(-ago), at(-ago)
			for _, o := range opts {
				o(s)
			}
			return s
		}
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Create() connection", r.X402Connections.Create(ctx, conn))
			i := invoiceFixtureMinimal(e, p, now)
			noErr(t, "Create() invoice", r.Invoices.Create(ctx, i))
			inv = i.ID
			due := unpaid(4 * time.Minute)
			retried := unpaid(3*time.Minute, func(s *x402.Settlement) { s.ErrorReason = ptr("rate_limited") })
			for _, s := range []*x402.Settlement{
				due, retried,
				unpaid(time.Minute),
				unpaid(3*time.Minute, func(s *x402.Settlement) { s.ErrorReason = ptr(x402.ReasonPaymentNotRecorded) }),
				unpaid(3*time.Minute, func(s *x402.Settlement) { x402Failed(s) }),
				x402FixtureSettlement(e, conn, 299), // a credit purchase
			} {
				noErr(t, "Create()", r.X402Settlements.Create(ctx, s))
			}
			got, err := r.X402Settlements.ListPaymentRetryDue(ctx, org, now.Add(-x402.PaymentRetryDelay))
			noErr(t, "ListPaymentRetryDue()", err)
			equal(t, "ListPaymentRetryDue()", got, []*x402.Settlement{due, retried}, x402Cmp)
			got, err = r.X402Settlements.ListPaymentRetryDue(ctx, b.OrganizationID, now)
			noErr(t, "ListPaymentRetryDue() other organization", err)
			equal(t, "ListPaymentRetryDue() other organization", len(got), 0)
			for _, tc := range []struct {
				at   time.Time
				want bool
			}{{at(-3 * time.Minute), false}, {now, true}} {
				orgs, err := r.Organizations.WithWork(ctx, organization.WorkX402Reconciliation, tc.at)
				noErr(t, "WithWork()", err)
				if got := slices.Contains(orgs, org); got != tc.want {
					t.Errorf("WithWork(x402_reconciliation, %v) has the organization: got = %v, want = %v", tc.at, got, tc.want)
				}
			}
			return nil
		})
	})

	// source: spec/models/invoice_spec.rb x402_payment_refusal
	t.Run("unpaid invoice payments", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, h)
		a, b := e.twoOrgs()
		org := a.OrganizationID
		p := invoiceFixtureParents(e, a)
		conn := x402FixtureConnection(e, org, "cdp")
		var invs [5]core.InvoiceID
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Create() connection", r.X402Connections.Create(ctx, conn))
			for i := range invs {
				inv := invoiceFixtureMinimal(e, p, now)
				noErr(t, "Create() invoice", r.Invoices.Create(ctx, inv))
				invs[i] = inv.ID
			}
			return nil
		})
		pay := &payment.Payment{
			ID: core.NewID[core.PaymentID](e.ids), OrganizationID: org, Payable: payment.InvoicePayable(invs[3]),
			CustomerID: p.customers[0], Kind: payment.KindX402, Status: payment.StateSucceeded, Amount: 100,
			Currency: invoiceEUR, PaidAt: ptr(now), CreatedAt: now, UpdatedAt: now,
		}
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Create() payment", r.Payments.Create(ctx, pay))
			paid := x402InvoicePayment(x402FixtureSettlement(e, conn, 401), invs[3])
			paid.PaymentID = pay.ID
			for _, s := range []*x402.Settlement{
				x402InvoicePayment(x402Failed(x402FixtureSettlement(e, conn, 400)), invs[0]),
				x402InvoicePayment(x402Pending(x402FixtureSettlement(e, conn, 402), now), invs[1]),
				x402InvoicePayment(x402FixtureSettlement(e, conn, 403), invs[2]),
				paid,
			} {
				noErr(t, "Create()", r.X402Settlements.Create(ctx, s))
			}
			for _, tc := range []struct {
				name string
				org  core.OrganizationID
				inv  core.InvoiceID
				want bool
			}{
				{"failed", org, invs[0], false},
				{"pending", org, invs[1], true},
				{"settled without payment", org, invs[2], true},
				{"paid", org, invs[3], false},
				{"no attempt", org, invs[4], false},
				{"other organization", b.OrganizationID, invs[1], false},
			} {
				got, err := r.X402Settlements.UnpaidInvoicePaymentExists(ctx, tc.org, tc.inv)
				noErr(t, "UnpaidInvoicePaymentExists() "+tc.name, err)
				equal(t, "UnpaidInvoicePaymentExists() "+tc.name, got, tc.want)
			}
			second := x402InvoicePayment(x402Failed(x402FixtureSettlement(e, conn, 404)), invs[0])
			second.CreatedAt, second.UpdatedAt = at(time.Minute), at(time.Minute)
			noErr(t, "Create() a second attempt", r.X402Settlements.Create(ctx, second))
			got, err := r.X402Settlements.ListByInvoice(ctx, org, invs[0])
			noErr(t, "ListByInvoice()", err)
			if len(got) != 2 || got[0].PayerAddress != fmt.Sprintf("0x%040x", 400) || got[1].ID != second.ID {
				t.Errorf("ListByInvoice() got = %d settlements, want = the two attempts, oldest first", len(got))
			}
			got, err = r.X402Settlements.ListByInvoice(ctx, b.OrganizationID, invs[0])
			noErr(t, "ListByInvoice() other organization", err)
			equal(t, "ListByInvoice() other organization", len(got), 0)
			return nil
		})
	})

	// source: db/structure.sql:10561 (index_invoices_on_x402_payment_token)
	t.Run("invoice x402 payment tokens", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, h)
		a, _ := e.twoOrgs()
		p := invoiceFixtureParents(e, a)
		conn := x402FixtureConnection(e, a.OrganizationID, "cdp")
		token := strings.Repeat("ab", 16) + strings.ReplaceAll(core.NewID[core.InvoiceID](e.ids).String(), "-", "")
		var inv *invoice.Invoice
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Create() connection", r.X402Connections.Create(ctx, conn))
			inv = invoiceFixtureMinimal(e, p, now)
			inv.X402ConnectionID, inv.X402PaymentToken = conn.ID, &token
			noErr(t, "Create() invoice", r.Invoices.Create(ctx, inv))
			return nil
		})
		e.tx(func(ctx context.Context, r port.Repos) error {
			id, err := r.Invoices.FindByX402PaymentToken(ctx, inv.OrganizationID, token)
			noErr(t, "FindByX402PaymentToken()", err)
			if id != inv.ID {
				t.Errorf("FindByX402PaymentToken() got = %v, want = %v", id, inv.ID)
			}
			return nil
		})
		e.tx(func(ctx context.Context, r port.Repos) error {
			_, err := r.Invoices.FindByX402PaymentToken(ctx, inv.OrganizationID, strings.Repeat("0", 64))
			wantErr(t, "FindByX402PaymentToken() unknown", err, core.ErrNotFound)
			_, err = r.Invoices.FindByX402PaymentToken(ctx, core.NewID[core.OrganizationID](core.UUIDv7Generator{}), token)
			wantErr(t, "FindByX402PaymentToken() other organization", err, core.ErrNotFound)
			return nil
		})
	})

	// source: db/migrate/20261016163945_create_x402_sign_in_nonces.rb, app/jobs/clock/x402_sign_in_nonces_cleanup_job.rb
	t.Run("sign-in nonces", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, h)
		a, b := e.twoOrgs()
		org := a.OrganizationID
		nonce := func(o core.OrganizationID, address, n string, ago time.Duration) *x402.SignInNonce {
			return &x402.SignInNonce{OrganizationID: o, AgentAddress: address, Nonce: n, CreatedAt: at(-ago)}
		}
		e.tx(func(ctx context.Context, r port.Repos) error {
			for _, tc := range []struct {
				name string
				n    *x402.SignInNonce
				want bool
			}{
				{"a new nonce", nonce(org, x402Payout, "abcdefgh1", 2*x402.SignInNonceRetention), true},
				{"the nonce again", nonce(org, x402Payout, "abcdefgh1", 0), false},
				{"the nonce of another agent", nonce(org, solanaPayout, "abcdefgh1", 2*x402.SignInNonceRetention), true},
				{"the nonce in another organization", nonce(b.OrganizationID, x402Payout, "abcdefgh1", 0), true},
				{"another old nonce", nonce(org, x402Payout, "abcdefgh2", 2*x402.SignInNonceRetention), true},
				{"a recent nonce", nonce(org, x402Payout, "abcdefgh3", time.Hour), true},
			} {
				got, err := r.X402SignInNonces.Record(ctx, tc.n)
				noErr(t, "Record() "+tc.name, err)
				if got != tc.want {
					t.Errorf("Record() %s got = %v, want = %v", tc.name, got, tc.want)
				}
			}

			orgs, err := r.Organizations.WithWork(ctx, organization.WorkExpiredX402SignInNonces, now)
			noErr(t, "WithWork()", err)
			orgs = slices.DeleteFunc(orgs, func(o core.OrganizationID) bool { return o != org && o != b.OrganizationID })
			if !slices.Equal(orgs, []core.OrganizationID{org}) {
				t.Errorf("WithWork(expired_x402_sign_in_nonces) got = %v, want = %v", orgs, []core.OrganizationID{org})
			}

			before := now.Add(-x402.SignInNonceRetention)
			for _, tc := range []struct {
				limit, want int
			}{{2, 2}, {2, 1}, {2, 0}} {
				got, err := r.X402SignInNonces.DeleteCreatedBefore(ctx, org, before, tc.limit)
				noErr(t, "DeleteCreatedBefore()", err)
				if got != tc.want {
					t.Errorf("DeleteCreatedBefore(%d) got = %d, want = %d", tc.limit, got, tc.want)
				}
			}
			for _, tc := range []struct {
				name string
				n    *x402.SignInNonce
				want bool
			}{
				{"a deleted nonce", nonce(org, x402Payout, "abcdefgh1", 0), true},
				{"a kept nonce", nonce(org, x402Payout, "abcdefgh3", 0), false},
				{"the other organization's nonce", nonce(b.OrganizationID, x402Payout, "abcdefgh1", 0), false},
			} {
				got, err := r.X402SignInNonces.Record(ctx, tc.n)
				noErr(t, "Record() "+tc.name, err)
				if got != tc.want {
					t.Errorf("Record() %s got = %v, want = %v", tc.name, got, tc.want)
				}
			}
			return nil
		})
	})

	// source: spec/models/x402/settlement_spec.rb:53-65
	t.Run("pending reconciliation", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, h)
		a, b := e.twoOrgs()
		org := a.OrganizationID
		conn := x402FixtureConnection(e, org, "cdp")
		other := x402FixtureConnection(e, b.OrganizationID, "cdp")
		later := x402Pending(x402FixtureSettlement(e, conn, 1), at(-time.Minute))
		due := x402Pending(x402FixtureSettlement(e, conn, 2), at(-2*time.Minute))
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Create() connection", r.X402Connections.Create(ctx, conn))
			noErr(t, "Create() other connection", r.X402Connections.Create(ctx, other))
			for _, s := range []*x402.Settlement{
				later, due,
				x402Pending(x402FixtureSettlement(e, conn, 3), at(5*time.Minute)),
				x402FixtureSettlement(e, conn, 4),
				x402Pending(x402FixtureSettlement(e, other, 5), at(-time.Minute)),
			} {
				if s.Status == x402.SettlementStatusSettled {
					s.ReconcileAfter = ptr(at(-time.Minute))
				}
				noErr(t, "Create()", r.X402Settlements.Create(ctx, s))
			}
			got, err := r.X402Settlements.ListPendingReconciliation(ctx, org, now)
			noErr(t, "ListPendingReconciliation()", err)
			equal(t, "ListPendingReconciliation()", got, []*x402.Settlement{due, later}, x402Cmp)

			ok, err := r.X402Settlements.PendingCreditPurchaseExists(ctx, org, due.PayerAddress)
			noErr(t, "PendingCreditPurchaseExists()", err)
			equal(t, "PendingCreditPurchaseExists() pending", ok, true)
			ok, err = r.X402Settlements.PendingCreditPurchaseExists(ctx, org, fmt.Sprintf("0x%040x", 4))
			noErr(t, "PendingCreditPurchaseExists() settled", err)
			equal(t, "PendingCreditPurchaseExists() settled", ok, false)
			ok, err = r.X402Settlements.PendingCreditPurchaseExists(ctx, b.OrganizationID, due.PayerAddress)
			noErr(t, "PendingCreditPurchaseExists() other organization", err)
			equal(t, "PendingCreditPurchaseExists() other organization", ok, false)
			return nil
		})
	})

	// source: spec/models/x402/settlement_spec.rb:312-410
	t.Run("unique rules", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, h)
		a, b := e.twoOrgs()
		org := a.OrganizationID
		p := invoiceFixtureParents(e, a)
		conn := x402FixtureConnection(e, org, "cdp")
		other := x402FixtureConnection(e, b.OrganizationID, "cdp")
		invs := [2]core.InvoiceID{}
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Create() connection", r.X402Connections.Create(ctx, conn))
			noErr(t, "Create() other connection", r.X402Connections.Create(ctx, other))
			for i := range invs {
				inv := invoiceFixtureMinimal(e, p, now)
				noErr(t, "Create() invoice", r.Invoices.Create(ctx, inv))
				invs[i] = inv.ID
			}
			return nil
		})
		create := func(s *x402.Settlement) error {
			return e.txErr(func(ctx context.Context, r port.Repos) error { return r.X402Settlements.Create(ctx, s) })
		}
		n := 100
		next := func(c *x402.Connection) *x402.Settlement { n++; return x402FixtureSettlement(e, c, n) }
		soon := at(5 * time.Minute)

		// payment digest
		held := next(conn)
		noErr(t, "Create() settled", create(held))
		dup := x402Pending(next(conn), soon)
		dup.PaymentDigest = held.PaymentDigest
		wantX402Conflict(t, "Create() with a settled digest", create(dup), x402.RulePaymentDigest)
		failed := x402Failed(next(conn))
		noErr(t, "Create() failed", create(failed))
		dup = x402Pending(next(conn), soon)
		dup.PaymentDigest = failed.PaymentDigest
		noErr(t, "Create() with a failed digest", create(dup))
		dup = x402Pending(next(other), soon)
		dup.PaymentDigest = held.PaymentDigest
		wantX402Conflict(t, "Create() with a digest of another organization", create(dup), x402.RulePaymentDigest)

		// pending credit purchase per payer
		const payer = "0xfB6916095ca1df60bB79Ce92cE3Ea74c37c5d359"
		first := x402Pending(next(conn), soon)
		first.PayerAddress = payer
		noErr(t, "Create() pending purchase", create(first))
		dup = x402Pending(next(conn), soon)
		dup.PayerAddress = payer
		wantX402Conflict(t, "Create() a second pending purchase", create(dup), x402.RulePendingCreditPurchasePayer)
		dup = x402InvoicePayment(x402Pending(next(conn), soon), invs[0])
		dup.PayerAddress = payer
		noErr(t, "Create() a pending invoice payment of the payer", create(dup))
		dup = next(conn)
		dup.PayerAddress = payer
		noErr(t, "Create() a settled purchase of the payer", create(dup))

		// pending attempt per invoice
		dup = x402InvoicePayment(x402Pending(next(conn), soon), invs[0])
		wantX402Conflict(t, "Create() a second pending attempt", create(dup), x402.RulePendingInvoice)
		noErr(t, "Create() a failed attempt", create(x402InvoicePayment(x402Failed(next(conn)), invs[0])))

		// payment
		pay := &payment.Payment{
			ID: core.NewID[core.PaymentID](e.ids), OrganizationID: org, Payable: payment.InvoicePayable(invs[1]),
			CustomerID: p.customers[0], Kind: payment.KindX402, Status: payment.StateSucceeded, Amount: 100,
			Currency: invoiceEUR, PaidAt: ptr(now), CreatedAt: now, UpdatedAt: now,
		}
		e.tx(func(ctx context.Context, r port.Repos) error { return r.Payments.Create(ctx, pay) })
		paid := x402InvoicePayment(next(conn), invs[1])
		paid.PaymentID = pay.ID
		noErr(t, "Create() paid", create(paid))
		dup = x402InvoicePayment(next(conn), invs[1])
		dup.PaymentID = pay.ID
		wantX402Conflict(t, "Create() with a taken payment", create(dup), x402.RulePayment)

		// transaction hash
		dup = next(conn)
		dup.TransactionHash = held.TransactionHash
		wantX402Conflict(t, "Create() with a taken hash", create(dup), x402.RuleTransactionHash)
		dup.Network = x402.NetworkBase
		noErr(t, "Create() with the hash on another network", create(dup))
		dup = next(other)
		dup.TransactionHash = held.TransactionHash
		wantX402Conflict(t, "Create() with a hash of another organization", create(dup), x402.RuleTransactionHash)

		// An update is held to the same rules.
		moved := x402Pending(next(conn), soon)
		noErr(t, "Create() to update", create(moved))
		moved.Status, moved.TransactionHash, moved.ReconcileAfter = x402.SettlementStatusSettled, held.TransactionHash, nil
		wantX402Conflict(t, "Update() to a taken hash", e.txErr(func(ctx context.Context, r port.Repos) error {
			return r.X402Settlements.Update(ctx, moved)
		}), x402.RuleTransactionHash)
	})

	// source: spec/models/x402/settlement_spec.rb:252-310
	if h.Name != "memstore" { // memstore has no check constraints
		t.Run("check constraints", func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, h)
			_, a := e.org("Acme")
			p := invoiceFixtureParents(e, a)
			conn := x402FixtureConnection(e, a.OrganizationID, "cdp")
			inv := invoiceFixtureMinimal(e, p, now)
			e.tx(func(ctx context.Context, r port.Repos) error {
				if err := r.X402Connections.Create(ctx, conn); err != nil {
					return err
				}
				return r.Invoices.Create(ctx, inv)
			})
			n := 0
			for _, c := range []struct {
				name   string
				change func(*x402.Settlement)
				ok     bool
			}{
				{"zero amount", func(s *x402.Settlement) { s.SettledAmountAtomic = big.NewInt(0) }, false},
				{"settled without a hash", func(s *x402.Settlement) { s.TransactionHash = nil }, false},
				{"pending without reconcile_after", func(s *x402.Settlement) { x402Pending(s, now).ReconcileAfter = nil }, false},
				{"invoice payment without an invoice", func(s *x402.Settlement) { x402InvoicePayment(s, core.InvoiceID{}) }, false},
				{"credit purchase without purchase settings", func(s *x402.Settlement) { s.PurchaseSettings = nil }, false},
				{"merchant row still pending", func(s *x402.Settlement) {
					x402Pending(s, now).SettledBy = x402.SettledByMerchant
				}, false},
				{"merchant row on an invoice payment", func(s *x402.Settlement) {
					x402InvoicePayment(s, inv.ID).SettledBy = x402.SettledByMerchant
				}, false},
				{"merchant row that settled a credit purchase", func(s *x402.Settlement) { s.SettledBy = x402.SettledByMerchant }, true},
				{"granted row without a subscription", func(s *x402.Settlement) { s.WalletTransactionID = p.walletTx }, false},
			} {
				n++
				s := x402FixtureSettlement(e, conn, n)
				c.change(s)
				err := e.txErr(func(ctx context.Context, r port.Repos) error { return r.X402Settlements.Create(ctx, s) })
				if c.ok {
					noErr(t, c.name, err)
					continue
				}
				wantErr(t, c.name, err, core.ErrInvalidValue)
			}
		})
	}
}

// sortedOrgs returns orgs in ascending order, as the clock scans list them.
func sortedOrgs(orgs ...core.OrganizationID) []core.OrganizationID {
	slices.SortFunc(orgs, func(a, b core.OrganizationID) int { return a.Compare(b) })
	return orgs
}
