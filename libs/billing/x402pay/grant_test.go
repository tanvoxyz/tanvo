package x402pay_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/customers"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/billing/lifecycle"
	"github.com/tanvoxyz/tanvo/libs/billing/plans"
	"github.com/tanvoxyz/tanvo/libs/billing/subscriptions"
	"github.com/tanvoxyz/tanvo/libs/billing/usage"
	"github.com/tanvoxyz/tanvo/libs/billing/wallets"
	"github.com/tanvoxyz/tanvo/libs/billing/x402pay"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/money"
	"github.com/tanvoxyz/tanvo/libs/period"
)

// solanaAgent is the payer of the Solana settlement factory.
const solanaAgent = "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA"

// grantEnv is an x402 environment with the grant services and the
// agent_api plan.
type grantEnv struct {
	*env
	conn *x402.Connection
	plan *catalog.Plan
}

func newGrantEnv(t *testing.T) *grantEnv {
	t.Helper()
	e := newEnv(t, now)
	h := e.h
	life := lifecycle.New(h.Deps)
	cs, err := customers.New(h.Deps, customers.Relations{})
	if err != nil {
		t.Fatal(err)
	}
	e.svc.WithGrants(x402pay.Grants{
		Customers:     cs,
		Wallets:       wallets.New(h.Deps),
		Subscriptions: subscriptions.New(h.Deps, life, usage.New(h.Deps), plans.New(h.Deps, life, nil)),
	})
	plan := h.Plan(period.Monthly, 0, func(p *catalog.Plan) { p.Code = "agent_api" })
	return &grantEnv{env: e, conn: e.sharedConnection(), plan: plan}
}

// settings are the stored purchase settings at rate.
func settings(rate string) x402.Object {
	return x402.Object{
		"plan_code": "agent_api", "wallet_code": "agent_credits",
		"wallet": map[string]any{"name": "Agent credits", "rate_amount": rate, "currency": "USD"},
	}
}

// settled stores a settled credit purchase of cents by the EVM payer.
func (g *grantEnv) settled(t *testing.T, cents int64, opts ...func(*x402.Settlement)) *x402.Settlement {
	t.Helper()
	hash := settledHash
	return pendingPurchase(t, g.env, g.conn, evmPayer, x402.SettlementKindCreditPurchase, append([]func(*x402.Settlement){
		func(s *x402.Settlement) {
			s.Status, s.TransactionHash, s.ReconcileAfter = x402.SettlementStatusSettled, &hash, nil
			s.SettledAmountCents = cents
			s.SettledAmountAtomic.SetInt64(cents * 10_000)
			s.PurchaseSettings = settings("0.001")
		},
	}, opts...)...)
}

func (g *grantEnv) grant(t *testing.T, s *x402.Settlement) *x402.Settlement {
	t.Helper()
	out, err := g.svc.GrantCreditPurchase(g.h.Ctx, g.h.OrgID(), s.ID)
	if err != nil {
		t.Fatalf("GrantCreditPurchase: %v", err)
	}
	return out
}

func (g *grantEnv) settlement(t *testing.T, id core.X402SettlementID) *x402.Settlement {
	t.Helper()
	var s *x402.Settlement
	g.h.Do(func(ctx context.Context, r port.Repos) (err error) {
		s, err = r.X402Settlements.Get(ctx, g.h.OrgID(), id)
		return err
	})
	return s
}

func (g *grantEnv) subscription(t *testing.T, id core.SubscriptionID) *subscription.Subscription {
	t.Helper()
	var s *subscription.Subscription
	g.h.Do(func(ctx context.Context, r port.Repos) (err error) {
		s, err = r.Subscriptions.Get(ctx, g.h.OrgID(), id)
		return err
	})
	return s
}

func (g *grantEnv) transactions(t *testing.T, w core.WalletID) []*wallet.Transaction {
	t.Helper()
	var ts []*wallet.Transaction
	g.h.Do(func(ctx context.Context, r port.Repos) error {
		p, err := r.WalletTransactions.List(ctx, g.h.OrgID(), wallet.TransactionFilter{WalletID: w}, core.PageRequest{Size: 100})
		ts = p.Items
		return err
	})
	return ts
}

// agent returns the customer of the agent address, nil when there is
// none.
func (g *grantEnv) agent(t *testing.T, address string) *customer.Customer {
	t.Helper()
	var c *customer.Customer
	g.h.Do(func(ctx context.Context, r port.Repos) error {
		var err error
		c, err = r.Customers.GetByX402AgentAddress(ctx, g.h.OrgID(), x402.NormalizeAgentAddress(address))
		if errors.Is(err, core.ErrNotFound) {
			return nil
		}
		return err
	})
	return c
}

// existingAgent stores the agent's customer as a previous purchase left
// it.
func (g *grantEnv) existingAgent() *customer.Customer {
	agent := evmPayer
	return g.h.Customer(func(c *customer.Customer) {
		c.ExternalID, c.X402AgentAddress = "x402_"+evmPayer, &agent
	})
}

func agentWallet(rate string) func(*wallet.Wallet) {
	return func(w *wallet.Wallet) {
		code := "agent_credits"
		w.Code, w.RateAmount, w.X402Enabled = &code, money.MustParse(rate), true
	}
}

// source: spec/services/x402/credit_purchases/grant_service_spec.rb:45
func TestGrantFirstPurchase(t *testing.T) {
	g := newGrantEnv(t)
	st := g.settled(t, 1000)

	out := g.grant(t, st)

	c := g.h.ReloadCustomer(out.CustomerID)
	if c.X402AgentAddress == nil || *c.X402AgentAddress != evmPayer || c.ExternalID != "x402_"+evmPayer {
		t.Errorf("customer: got = %v %q, want = %q %q", c.X402AgentAddress, c.ExternalID, evmPayer, "x402_"+evmPayer)
	}
	if c.FinalizeZeroAmountInvoice != customer.ZeroAmountFinalizationSkip || !c.ExcludeFromDunningCampaign {
		t.Errorf("customer finalize, dunning: got = %v %v, want = skip true", c.FinalizeZeroAmountInvoice, c.ExcludeFromDunningCampaign)
	}
	sub := g.subscription(t, out.SubscriptionID)
	if sub.PlanID != g.plan.ID || sub.ExternalID != "x402_"+evmPayer+"_agent_api" || sub.Status != subscription.StatusActive {
		t.Errorf("subscription: got = %s %q %s, want = %s %q active", sub.PlanID, sub.ExternalID, sub.Status, g.plan.ID, "x402_"+evmPayer+"_agent_api")
	}
	tx := g.h.ReloadWalletTransaction(out.WalletTransactionID)
	w := g.h.ReloadWallet(tx.WalletID)
	if w.Code == nil || *w.Code != "agent_credits" || w.RateAmount.Cmp(money.MustParse("0.001")) != 0 || !w.X402Enabled {
		t.Errorf("wallet: got = %v %s %v, want = agent_credits 0.001 true", w.Code, w.RateAmount, w.X402Enabled)
	}
	if tx.Source != wallet.TransactionSourceX402 || tx.TransactionType != wallet.TransactionTypeInbound ||
		tx.TransactionStatus != wallet.TransactionStatusPurchased || tx.Status != wallet.SettlementStatusSettled ||
		tx.CreditAmount.Cmp(money.MustParse("10000")) != 0 || tx.Amount != 1000 || tx.InvoiceRequiresSuccessfulPayment {
		t.Errorf("transaction: got = %s %s %s %s %s %d %v, want = x402 inbound purchased settled 10000 1000 false",
			tx.Source, tx.TransactionType, tx.TransactionStatus, tx.Status, tx.CreditAmount, tx.Amount, tx.InvoiceRequiresSuccessfulPayment)
	}
	if w.BalanceAmount != 1000 || w.CreditsBalance.Cmp(money.MustParse("10000")) != 0 {
		t.Errorf("wallet balance: got = %d %s, want = 1000 10000", w.BalanceAmount, w.CreditsBalance)
	}
	stored := g.settlement(t, st.ID)
	if stored.CustomerID != c.ID || stored.SubscriptionID != sub.ID || stored.WalletTransactionID != tx.ID {
		t.Errorf("settlement links: got = %s %s %s, want = %s %s %s",
			stored.CustomerID, stored.SubscriptionID, stored.WalletTransactionID, c.ID, sub.ID, tx.ID)
	}
	if tx.InvoiceID.IsZero() {
		t.Fatal("transaction invoice: got = none, want = the credit invoice")
	}
	if inv := g.h.Invoice(tx.InvoiceID); inv.Type != invoice.TypeCredit || inv.TotalAmount != 1000 || inv.Currency.Code() != "USD" {
		t.Errorf("credit invoice: got = %s %d %s, want = credit 1000 USD", inv.Type, inv.TotalAmount, inv.Currency.Code())
	}
	if !slices.Contains(g.h.Webhooks(), "wallet_transaction.created") {
		t.Errorf("webhooks: got = %v, want = wallet_transaction.created", g.h.Webhooks())
	}
	if jobs := g.h.JobKinds(); !slices.Contains(jobs, kernel.JobCreateX402Payment) || slices.Contains(jobs, kernel.JobCreateInvoicePayment) {
		t.Errorf("jobs: got = %v, want = the x402 payment of the credit invoice, no provider payment", jobs)
	}
}

// source: spec/services/x402/credit_purchases/grant_service_spec.rb:133
func TestGrantCredits(t *testing.T) {
	for _, tc := range []struct {
		name, rate     string
		cents          int64
		credits        string
		balanceCredits string
	}{
		{"rate 0.0007 floors the credits", "0.0007", 1000, "14285.71428", "14285.71428"},
		{"rate 3000 floors the credits", "3000", 1000, "0.00333", "0.00333"},
		{"every cent of $10.50", "0.001", 1050, "10500", "10500"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newGrantEnv(t)
			st := g.settled(t, tc.cents, func(s *x402.Settlement) { s.PurchaseSettings = settings(tc.rate) })

			tx := g.h.ReloadWalletTransaction(g.grant(t, st).WalletTransactionID)

			if tx.CreditAmount.Cmp(money.MustParse(tc.credits)) != 0 || tx.Amount != tc.cents {
				t.Errorf("transaction: got = %s %d, want = %s %d", tx.CreditAmount, tx.Amount, tc.credits, tc.cents)
			}
			if w := g.h.ReloadWallet(tx.WalletID); w.BalanceAmount != tc.cents {
				t.Errorf("wallet balance: got = %d, want = %d", w.BalanceAmount, tc.cents)
			}
		})
	}
}

// source: spec/services/x402/credit_purchases/grant_service_spec.rb:168
func TestGrantSubCentDust(t *testing.T) {
	g := newGrantEnv(t)
	st := g.settled(t, 1000, func(s *x402.Settlement) { s.SettledAmountAtomic.SetInt64(10_000_001) })

	tx := g.h.ReloadWalletTransaction(g.grant(t, st).WalletTransactionID)

	if tx.CreditAmount.Cmp(money.MustParse("10000")) != 0 {
		t.Errorf("credits: got = %s, want = 10000", tx.CreditAmount)
	}
}

// source: spec/services/x402/credit_purchases/grant_service_spec.rb:176
func TestGrantSolana(t *testing.T) {
	g := newGrantEnv(t)
	st := g.settled(t, 1000, func(s *x402.Settlement) {
		s.Network, s.Asset, s.PayerAddress, s.PayeeAddress = devnet, devnetUSDC, solanaAgent, svmPayout
	})

	c := g.h.ReloadCustomer(g.grant(t, st).CustomerID)

	if c.ExternalID != "x402_"+solanaAgent {
		t.Errorf("external ID: got = %q, want = %q", c.ExternalID, "x402_"+solanaAgent)
	}
}

// source: spec/services/x402/credit_purchases/grant_service_spec.rb:187
func TestGrantReturningAgent(t *testing.T) {
	g := newGrantEnv(t)
	c := g.existingAgent()
	sub := g.h.Subscription(c, g.plan, func(s *subscription.Subscription) { s.ExternalID = "x402_" + evmPayer + "_agent_api" })
	w := g.h.Wallet(c, "2500", agentWallet("0.002"))
	st := g.settled(t, 1000)

	out := g.grant(t, st)

	if got := g.h.ReloadWallet(w.ID).CreditsBalance; got.Cmp(money.MustParse("7500")) != 0 {
		t.Errorf("credits balance: got = %s, want = 7500", got)
	}
	if out.CustomerID != c.ID || out.SubscriptionID != sub.ID {
		t.Errorf("customer, subscription: got = %s %s, want = %s %s", out.CustomerID, out.SubscriptionID, c.ID, sub.ID)
	}
	if tx := g.h.ReloadWalletTransaction(out.WalletTransactionID); tx.WalletID != w.ID {
		t.Errorf("wallet: got = %s, want = %s", tx.WalletID, w.ID)
	}
}

// source: spec/services/x402/credit_purchases/grant_service_spec.rb:213
func TestGrantWalletOutlivingSubscription(t *testing.T) {
	g := newGrantEnv(t)
	c := g.existingAgent()
	ended := g.h.Subscription(c, g.plan, func(s *subscription.Subscription) {
		s.ExternalID, s.Status = "x402_"+evmPayer+"_agent_api", subscription.StatusTerminated
		at := g.h.Now()
		s.TerminatedAt = &at
	})
	w := g.h.Wallet(c, "0", agentWallet("0.001"))
	st := g.settled(t, 1000)

	out := g.grant(t, st)

	sub := g.subscription(t, out.SubscriptionID)
	if sub.ID == ended.ID || sub.ExternalID != "x402_"+evmPayer+"_agent_api" || sub.Status != subscription.StatusActive {
		t.Errorf("subscription: got = %s %q %s, want = a new active one", sub.ID, sub.ExternalID, sub.Status)
	}
	if tx := g.h.ReloadWalletTransaction(out.WalletTransactionID); tx.WalletID != w.ID {
		t.Errorf("wallet: got = %s, want = %s", tx.WalletID, w.ID)
	}
}

// source: spec/services/x402/credit_purchases/grant_service_spec.rb:276
func TestGrantGrantedSettlement(t *testing.T) {
	g := newGrantEnv(t)
	first := g.grant(t, g.settled(t, 1000))
	w := g.h.ReloadWalletTransaction(first.WalletTransactionID).WalletID

	again := g.grant(t, first)

	if again.WalletTransactionID != first.WalletTransactionID {
		t.Errorf("transaction: got = %s, want = %s", again.WalletTransactionID, first.WalletTransactionID)
	}
	if n := len(g.transactions(t, w)); n != 1 {
		t.Errorf("transactions: got = %d, want = 1", n)
	}
}

// source: spec/services/x402/credit_purchases/grant_service_spec.rb:295
func TestGrantRefusals(t *testing.T) {
	for _, tc := range []struct {
		name string
		make func(*testing.T, *grantEnv) *x402.Settlement
		want string
	}{
		{"pending settlement", func(t *testing.T, g *grantEnv) *x402.Settlement {
			return pendingPurchase(t, g.env, g.conn, evmPayer, x402.SettlementKindCreditPurchase)
		}, "base: settlement_not_grantable"},
		{"invoice payment", func(t *testing.T, g *grantEnv) *x402.Settlement {
			hash := settledHash
			return pendingPurchase(t, g.env, g.conn, evmPayer, x402.SettlementKindInvoicePayment, func(s *x402.Settlement) {
				s.Status, s.TransactionHash, s.ReconcileAfter = x402.SettlementStatusSettled, &hash, nil
			})
		}, "base: settlement_not_grantable"},
		{"deleted plan", func(t *testing.T, g *grantEnv) *x402.Settlement {
			g.h.Do(func(ctx context.Context, r port.Repos) error {
				if err := g.plan.MarkDeleted(g.h.Now()); err != nil {
					return err
				}
				return r.Plans.Update(ctx, g.plan)
			})
			return g.settled(t, 1000)
		}, "plan_not_found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newGrantEnv(t)
			st := tc.make(t, g)

			_, err := g.svc.GrantCreditPurchase(g.h.Ctx, g.h.OrgID(), st.ID)

			wantError(t, err, tc.want)
			if c := g.agent(t, evmPayer); c != nil {
				t.Errorf("customer: got = %s, want = none", c.ID)
			}
			if s := g.settlement(t, st.ID); !s.WalletTransactionID.IsZero() {
				t.Errorf("settlement transaction: got = %s, want = none", s.WalletTransactionID)
			}
		})
	}
}

func TestGrantMissingSettlement(t *testing.T) {
	g := newGrantEnv(t)

	_, err := g.svc.GrantCreditPurchase(g.h.Ctx, g.h.OrgID(), core.NewID[core.X402SettlementID](g.h.IDs))

	wantError(t, err, "x402_settlement_not_found")
}

func TestGrantFailedError(t *testing.T) {
	err := error(&x402pay.GrantFailedError{Err: core.ErrRetryable})
	if !errors.Is(err, core.ErrRetryable) || err.Error() != "credit_grant_failed: "+core.ErrRetryable.Error() {
		t.Errorf("GrantFailedError: got = %v, want = credit_grant_failed wrapping ErrRetryable", err)
	}
}
