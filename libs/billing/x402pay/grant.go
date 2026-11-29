package x402pay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/customers"
	"github.com/tanvoxyz/tanvo/libs/billing/refs"
	"github.com/tanvoxyz/tanvo/libs/billing/subscriptions"
	"github.com/tanvoxyz/tanvo/libs/billing/wallets"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/money"
	"github.com/tanvoxyz/tanvo/libs/period"
)

const (
	// CodeSettlementNotGrantable refuses to grant a settlement that is
	// not a settled credit purchase.
	CodeSettlementNotGrantable = "settlement_not_grantable"
	// CodeCreditGrantFailed is the code of a [GrantFailedError].
	CodeCreditGrantFailed = "credit_grant_failed"
)

// GrantFailedError reports a grant the database gave up on (a deadlock,
// a lock or statement timeout, a unique conflict): it was rolled back
// and may be run again (lago service_failure credit_grant_failed).
type GrantFailedError struct {
	// Err is the database failure.
	Err error
}

func (e *GrantFailedError) Error() string { return CodeCreditGrantFailed + ": " + e.Err.Error() }

func (e *GrantFailedError) Unwrap() error { return e.Err }

// Grants are the services a credit grant creates the agent's customer,
// wallet and subscription with.
type Grants struct {
	// Customers creates the agent's customer.
	Customers *customers.Service
	// Wallets creates the wallet and records the purchase.
	Wallets *wallets.Service
	// Subscriptions opens the agent's subscription.
	Subscriptions *subscriptions.Service
}

// WithGrants sets the services of [Service.GrantCreditPurchase] and
// returns s.
func (s *Service) WithGrants(g Grants) *Service {
	s.grants = g
	return s
}

// GrantCreditPurchase credits the settled credit purchase id: under the
// settlement's lock it resolves the payer's customer, then the
// subscription, then the wallet (creating each that is missing), records a
// settled x402 purchase of exactly the settled cents into the wallet,
// bills it, and links all of them onto the settlement. A settlement
// already granted is returned as it is; one that is not a settled credit
// purchase is refused with base settlement_not_grantable. A failure the
// database may not repeat is a *[GrantFailedError]; nothing is kept.
//
// Lago resolves the customer and the wallet in savepoints and re-reads
// them after a unique conflict; Tanvo's transactions have no savepoints,
// so a racing creation rolls the grant back as credit_grant_failed and
// the retry finds the row. Lago resolves the wallet before the
// subscription and bounds the subscription's customer lock with a 500 ms
// lock_timeout; Tanvo takes the customer's locks in its one lock order
// (the billing schedule before the prepaid credits, as an invoice
// drawing on the wallet does), so the subscription comes first and no
// timeout is needed.
//
// source: app/services/x402/credit_purchases/grant_service.rb
func (s *Service) GrantCreditPurchase(ctx context.Context, org core.OrganizationID, id core.X402SettlementID) (*x402.Settlement, error) {
	if s.grants.Customers == nil || s.grants.Wallets == nil || s.grants.Subscriptions == nil {
		return nil, fmt.Errorf("%w: grants", ErrNoFacilitator)
	}
	var out *x402.Settlement
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		st, err := r.X402Settlements.Lock(ctx, org, id)
		if errors.Is(err, core.ErrNotFound) {
			return core.NotFound("x402_settlement")
		}
		if err != nil {
			return fmt.Errorf("lock x402 settlement %s: %w", id, err)
		}
		out = st
		switch {
		case st.Kind != x402.SettlementKindCreditPurchase || st.Status != x402.SettlementStatusSettled:
			return refusal(CodeSettlementNotGrantable)
		case !st.WalletTransactionID.IsZero():
			return nil
		}
		return s.grant(ctx, r, st)
	})
	switch {
	case err == nil:
		return out, nil
	case errors.Is(err, core.ErrRetryable), errors.Is(err, core.ErrConflict):
		return nil, &GrantFailedError{Err: err}
	default:
		return nil, err
	}
}

func (s *Service) grant(ctx context.Context, r port.Repos, st *x402.Settlement) error {
	family, ok := st.Network.Family()
	if !ok {
		return fmt.Errorf("x402 settlement %s: unknown network %q", st.ID, st.Network)
	}
	settings, err := purchaseSettingsOf(st.PurchaseSettings)
	if err != nil {
		return fmt.Errorf("x402 settlement %s: %w", st.ID, err)
	}
	cust, err := s.resolveCustomer(ctx, r, st.OrganizationID, st.PayerAddress, family)
	if err != nil {
		return err
	}
	sub, err := s.resolveSubscription(ctx, r, cust, settings.PlanCode, family)
	if err != nil {
		return err
	}
	w, err := s.resolveWallet(ctx, r, cust, settings)
	if err != nil {
		return err
	}
	t, err := s.grants.Wallets.PurchaseX402(ctx, st.OrganizationID, w.ID, st.SettledAmountCents)
	if err != nil {
		return err
	}
	st.CustomerID, st.SubscriptionID, st.WalletTransactionID = cust.ID, sub.ID, t.ID
	st.UpdatedAt = s.d.Clock.Now().UTC()
	if err := r.X402Settlements.Update(ctx, st); err != nil {
		return fmt.Errorf("link x402 settlement %s: %w", st.ID, err)
	}
	return nil
}

// resolveCustomer returns the live customer of the agent address,
// created when missing with its x402 external ID, skipping zero invoices
// and excluded from dunning.
//
// source: app/services/x402/customers/resolve_service.rb
func (s *Service) resolveCustomer(ctx context.Context, r port.Repos, org core.OrganizationID, address string, family x402.Family) (*customer.Customer, error) {
	c, err := r.Customers.GetByX402AgentAddress(ctx, org, x402.NormalizeAgentAddress(address))
	if err == nil {
		return c, nil
	}
	if !errors.Is(err, core.ErrNotFound) {
		return nil, fmt.Errorf("get customer by x402 agent address: %w", err)
	}
	externalID, ok := x402.CustomerExternalID(address, family)
	if !ok {
		return nil, fmt.Errorf("x402 customer: invalid %s address %q", family, address)
	}
	agent := address
	return s.grants.Customers.Create(ctx, org, externalID, customers.Input{
		X402AgentAddress:           core.Some(&agent),
		FinalizeZeroAmountInvoice:  core.Some(customer.ZeroAmountFinalizationSkip),
		ExcludeFromDunningCampaign: core.Some(true),
	})
}

// resolveWallet returns the customer's active wallet with the purchase's
// code, created from the stored shape when missing (a terminated wallet
// is replaced, never credited), x402-enabled.
//
// source: app/services/x402/wallets/resolve_service.rb
func (s *Service) resolveWallet(ctx context.Context, r port.Repos, c *customer.Customer, p purchaseSettings) (*wallet.Wallet, error) {
	w, err := r.Wallets.GetByCode(ctx, c.OrganizationID, c.ID, p.WalletCode)
	if err == nil {
		return w, nil
	}
	if !errors.Is(err, core.ErrNotFound) {
		return nil, fmt.Errorf("get wallet %q: %w", p.WalletCode, err)
	}
	code := p.WalletCode
	return s.grants.Wallets.Create(ctx, c.OrganizationID, wallets.CreateInput{
		CustomerID: c.ID, Code: &code, Name: p.Wallet.Name, Currency: p.Wallet.Currency, RateAmount: p.Wallet.RateAmount,
		PaidTopUpMinAmount: p.Wallet.PaidTopUpMin, PaidTopUpMaxAmount: p.Wallet.PaidTopUpMax, X402Enabled: true,
	})
}

// resolveSubscription returns the customer's active subscription with the
// agent's external ID for planCode, opened on the parent plan when
// missing: calendar billing from now, to the millisecond. A missing plan
// is not found (plan); a subscription that does not start active is
// refused with base subscription_not_active.
//
// source: app/services/x402/subscriptions/resolve_service.rb
func (s *Service) resolveSubscription(ctx context.Context, r port.Repos, c *customer.Customer, planCode string, family x402.Family) (*subscription.Subscription, error) {
	externalID, ok := x402.SubscriptionExternalID(*c.X402AgentAddress, planCode, family)
	if !ok {
		return nil, fmt.Errorf("x402 subscription: invalid %s address %q", family, *c.X402AgentAddress)
	}
	subs, err := r.Subscriptions.ListByCustomer(ctx, c.OrganizationID, c.ID, subscription.StatusActive)
	if err != nil {
		return nil, fmt.Errorf("list subscriptions: %w", err)
	}
	for _, sub := range subs {
		if sub.ExternalID == externalID {
			return sub, nil
		}
	}
	if _, err := r.Plans.GetByCode(ctx, c.OrganizationID, planCode); errors.Is(err, core.ErrNotFound) {
		return nil, core.NotFound("plan")
	} else if err != nil {
		return nil, fmt.Errorf("get plan %q: %w", planCode, err)
	}
	at := s.d.Clock.Now().UTC().Truncate(time.Millisecond)
	v, err := s.grants.Subscriptions.Create(ctx, subscriptions.CreateInput{
		OrganizationID: c.OrganizationID, Customer: subscriptions.CustomerRef{ID: c.ID}, Plan: refs.ByCode(planCode),
		ExternalID: externalID, BillingTime: period.Calendar, SubscriptionAt: &at,
	})
	if err != nil {
		return nil, err
	}
	if v.Subscription.Status != subscription.StatusActive {
		return nil, refusal(CodeSubscriptionNotActive)
	}
	return v.Subscription, nil
}

// purchaseSettings are the settings a credit purchase stored: the plan
// and wallet codes and the shape of a wallet to create.
type purchaseSettings struct {
	PlanCode, WalletCode string
	Wallet               walletShape
}

// walletShape is the stored shape of the wallet to create.
type walletShape struct {
	Name                       *string
	Currency                   money.Currency
	RateAmount                 money.Decimal
	PaidTopUpMin, PaidTopUpMax *int64
}

// purchaseSettingsOf reads the stored settings o (lago SHAPE_KEYS).
func purchaseSettingsOf(o x402.Object) (purchaseSettings, error) {
	var p purchaseSettings
	p.PlanCode, _ = o["plan_code"].(string)
	p.WalletCode, _ = o["wallet_code"].(string)
	if p.PlanCode == "" || p.WalletCode == "" {
		return p, fmt.Errorf("purchase settings: %w: plan_code and wallet_code are required", core.ErrInvalidValue)
	}
	shape, _ := o["wallet"].(map[string]any)
	if name, ok := shape["name"].(string); ok {
		p.Wallet.Name = &name
	}
	if c, ok := shape["currency"].(string); ok && c != "" {
		cur, err := money.LookupCurrency(c)
		if err != nil {
			return p, fmt.Errorf("purchase settings currency: %w", err)
		}
		p.Wallet.Currency = cur
	}
	rate, err := decimalOf(shape["rate_amount"])
	if err != nil {
		return p, fmt.Errorf("purchase settings rate_amount: %w", err)
	}
	p.Wallet.RateAmount = rate
	for key, dst := range map[string]**int64{
		"paid_top_up_min_amount_cents": &p.Wallet.PaidTopUpMin, "paid_top_up_max_amount_cents": &p.Wallet.PaidTopUpMax,
	} {
		if v, ok := shape[key]; ok && v != nil {
			d, err := decimalOf(v)
			if err != nil {
				return p, fmt.Errorf("purchase settings %s: %w", key, err)
			}
			n, ok := d.Int64()
			if !ok {
				return p, fmt.Errorf("purchase settings %s: %w", key, core.ErrInvalidValue)
			}
			*dst = &n
		}
	}
	return p, nil
}

// decimalOf reads a stored number, a JSON number or a string; nil is
// zero.
func decimalOf(v any) (money.Decimal, error) {
	switch x := v.(type) {
	case nil:
		return money.Zero, nil
	case string:
		return money.Parse(x)
	case json.Number:
		return money.Parse(x.String())
	case float64:
		return money.Parse(strconv.FormatFloat(x, 'f', -1, 64))
	case int64:
		return money.Parse(strconv.FormatInt(x, 10))
	case int:
		return money.Parse(strconv.Itoa(x))
	default:
		return money.Zero, fmt.Errorf("%w: %v", core.ErrInvalidValue, v)
	}
}
