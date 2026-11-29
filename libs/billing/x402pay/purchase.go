package x402pay

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// The refusals of a credit purchase, besides those of a gate check.
const (
	// CodePaymentAlreadySettled refuses a payment another request, or an
	// invoice payment, already settled (base).
	CodePaymentAlreadySettled = "payment_already_settled"
	// CodeBuyerExternalIDTaken refuses an unknown payer whose customer
	// external ID another customer holds (base).
	CodeBuyerExternalIDTaken = "buyer_external_id_taken"
	// CodeSubscriptionExternalIDTaken refuses a payer whose subscription
	// external ID another customer's active subscription holds (base).
	CodeSubscriptionExternalIDTaken = "subscription_external_id_taken"
	// CodeWalletLimitReached refuses a wallet to create for a customer
	// holding the most active wallets it may (base).
	CodeWalletLimitReached = "wallet_limit_reached"
	// CodeCurrencyNotSupported refuses a wallet shape outside USD
	// (wallet).
	CodeCurrencyNotSupported = "currency_not_supported"
	// CodeInvalidRateAmount refuses a wallet shape without a positive
	// decimal rate (wallet).
	CodeInvalidRateAmount = "invalid_rate_amount"
	// CodeInvalidPaidTopUpLimits refuses a wallet shape whose top-up
	// limits are not positive, or whose maximum is below its minimum
	// (wallet).
	CodeInvalidPaidTopUpLimits = "invalid_paid_top_up_limits"
)

// walletCurrency is the only currency of an x402 wallet.
const walletCurrency = "USD"

// idempotencyKey is 16 to 128 printable ASCII characters.
//
// source: app/services/x402/credit_purchases/purchase_service.rb:9
var idempotencyKey = regexp.MustCompile(`^[\x20-\x7E]{16,128}$`)

// WalletShape is the wallet a credit purchase creates when the payer has
// none with the code.
type WalletShape struct {
	// Name is the wallet's name.
	Name *string
	// Currency must be "USD".
	Currency string
	// RateAmount is the value of one credit, a positive decimal.
	RateAmount string
	// PaidTopUpMinAmountCents and PaidTopUpMaxAmountCents bound the
	// paid top-ups, in cents; positive, the maximum at least the
	// minimum.
	PaidTopUpMinAmountCents, PaidTopUpMaxAmountCents *int64
}

// CreditPurchaseInput is an agent's x402 payment for wallet credits.
type CreditPurchaseInput struct {
	// ConnectionCode is the connection paid through.
	ConnectionCode string
	// PlanCode is the usage-only USD plan of the agent's subscription.
	PlanCode string
	// WalletCode is the wallet credited.
	WalletCode string
	// Wallet is the shape of the wallet to create; nil when absent.
	Wallet *WalletShape
	// Payment and PaymentRequirements are the x402 payment and the
	// requirements it signed, as sent.
	Payment, PaymentRequirements x402.Object
	// IdempotencyKey identifies the request across retries: a replay
	// answers the settlement only to the request that recorded it.
	IdempotencyKey *string
}

// CreditPurchase is the answer of a credit purchase.
type CreditPurchase struct {
	// Settlement is the settlement of the payment.
	Settlement *x402.Settlement
	// Replayed reports a payment an earlier call of the request recorded.
	Replayed bool
	// Subscription is the subscription the grant opened or found; nil
	// before the grant.
	Subscription *subscription.Subscription
	// CreditsGranted is the credit amount of the granted wallet
	// transaction; nil before the grant.
	CreditsGranted *money.Decimal
}

// PurchaseCredits settles an agent's x402 payment for wallet credits of
// org and grants them: the agent's customer, its subscription to the plan
// and its wallet are created when missing, and the settled cents are
// credited. A payment already pending or settled for the same request (by
// idempotency key) is answered again as a replay, granted first when a
// grant failed; presented by another request, or recorded as an invoice
// payment, it is refused with base payment_already_settled. A settlement
// left pending is answered pending, to be reconciled; a grant that fails
// after the settle is refused with base credit_grant_failed and the
// settlement stays for a replay. A missing connection or plan is not
// found; a facilitator failure is a *ThirdPartyError; the other refusals
// are validation failures.
//
// Lago bounds a rate amount to its column (five decimals, below
// 10^25); Tanvo keeps a wallet's rate exactly, so a shape's rate need
// only be a positive decimal.
//
// source: app/services/x402/credit_purchases/purchase_service.rb
func (s *Service) PurchaseCredits(ctx context.Context, org core.OrganizationID, in CreditPurchaseInput) (*CreditPurchase, error) {
	if k := in.IdempotencyKey; k != nil && !idempotencyKey.MatchString(*k) {
		return nil, fieldError("idempotency_key", core.CodeInvalid)
	}
	if in.Payment == nil {
		return nil, fieldError("payment", x402.CodeInvalidPayment)
	}
	if in.PaymentRequirements == nil {
		return nil, fieldError("payment_requirements", "invalid_payment_requirements")
	}
	p := x402.PaymentPayload{Payment: in.Payment, Requirements: in.PaymentRequirements}
	digest, err := x402.ComputeDigest(in.Payment, p.Network(), p.Asset())
	if de, ok := errors.AsType[*x402.DigestError](err); ok {
		return nil, fieldError("payment", de.Code)
	}
	if err != nil {
		return nil, fmt.Errorf("x402 payment digest: %w", err)
	}
	pc := &purchase{s: s, org: org, in: in, keyDigest: x402.RequestKeyDigestOf(in.IdempotencyKey), settings: purchaseSettingsFor(in)}
	replay, err := pc.findReplay(ctx, digest)
	if err != nil {
		return nil, err
	}
	if replay != nil {
		return pc.answerReplay(ctx, replay)
	}
	var conn *x402.Connection
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		c, err := r.X402Connections.GetByCode(ctx, org, in.ConnectionCode)
		if errors.Is(err, core.ErrNotFound) {
			return core.NotFound("connection")
		}
		if err != nil {
			return fmt.Errorf("get x402 connection: %w", err)
		}
		o, err := r.Organizations.Get(ctx, org)
		if err != nil {
			return fmt.Errorf("get organization: %w", err)
		}
		if !c.EnvironmentEnabled(x402.EnvironmentOf(o.X402Mainnet)) {
			return fieldError("connection_code", x402.CodeEnvironmentNotEnabled)
		}
		conn = c
		return pc.validate(ctx, r, conn, nil)
	})
	if err != nil {
		return nil, err
	}
	vp, err := s.Verify(ctx, conn, in.Payment, in.PaymentRequirements)
	if err != nil {
		return nil, thirdParty(conn, err)
	}
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		return pc.validate(ctx, r, conn, vp)
	})
	if err != nil {
		return nil, err
	}
	return pc.settle(ctx, vp)
}

// purchase is one credit purchase call.
type purchase struct {
	s         *Service
	org       core.OrganizationID
	in        CreditPurchaseInput
	keyDigest *string
	settings  x402.Object
}

// purchaseSettingsFor are the settings a credit purchase stores: the
// codes and the wallet shape (lago SHAPE_KEYS).
func purchaseSettingsFor(in CreditPurchaseInput) x402.Object {
	o := x402.Object{"plan_code": in.PlanCode, "wallet_code": in.WalletCode}
	if w := in.Wallet; w != nil {
		shape := map[string]any{}
		if w.Name != nil {
			shape["name"] = *w.Name
		}
		if w.Currency != "" {
			shape["currency"] = w.Currency
		}
		if w.RateAmount != "" {
			shape["rate_amount"] = w.RateAmount
		}
		if w.PaidTopUpMinAmountCents != nil {
			shape["paid_top_up_min_amount_cents"] = *w.PaidTopUpMinAmountCents
		}
		if w.PaidTopUpMaxAmountCents != nil {
			shape["paid_top_up_max_amount_cents"] = *w.PaidTopUpMaxAmountCents
		}
		o["wallet"] = shape
	}
	return o
}

// findReplay returns the pending or settled settlement of the payment
// digest in the organization; nil when there is none.
func (pc *purchase) findReplay(ctx context.Context, digest string) (*x402.Settlement, error) {
	var st *x402.Settlement
	err := pc.s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		got, err := r.X402Settlements.GetLiveByDigest(ctx, pc.org, digest)
		switch {
		case err == nil:
			st = got
		case !errors.Is(err, core.ErrNotFound):
			return fmt.Errorf("get x402 settlement by digest: %w", err)
		}
		return nil
	})
	return st, err
}

// answerReplay answers a payment already recorded: refused when it is an
// invoice payment or another request's; granted first when settled
// without a grant.
func (pc *purchase) answerReplay(ctx context.Context, st *x402.Settlement) (*CreditPurchase, error) {
	switch {
	case st.Kind == x402.SettlementKindInvoicePayment:
		return nil, pc.refuseReplay(ctx, st, "recorded_as_invoice_payment")
	case !st.SameRequest(pc.keyDigest):
		return nil, pc.refuseReplay(ctx, st, "other_request")
	}
	pc.s.log.InfoContext(ctx, "x402 credit purchase replay", "organization_id", pc.org.String(),
		"status", st.Status.String(), "settings_changed", !x402.SameObject(st.PurchaseSettings, pc.settings))
	if st.Status == x402.SettlementStatusSettled && st.WalletTransactionID.IsZero() {
		return pc.grant(ctx, st, true)
	}
	return pc.answer(ctx, st, true)
}

func (pc *purchase) refuseReplay(ctx context.Context, st *x402.Settlement, reason string) error {
	pc.s.log.WarnContext(ctx, "x402 credit purchase failed", "organization_id", pc.org.String(),
		"reason", reason, "network", st.Network.String())
	return refusal(CodePaymentAlreadySettled)
}

// settle settles the verified payment, then flips a settled one and
// grants it; a payment a concurrent call recorded is answered as a
// replay.
func (pc *purchase) settle(ctx context.Context, vp *VerifiedPayment) (*CreditPurchase, error) {
	res, err := pc.s.Settle(ctx, SettleInput{
		Payment: vp, Kind: x402.SettlementKindCreditPurchase,
		PurchaseSettings: pc.settings, RequestKeyDigest: pc.keyDigest,
	})
	if err != nil {
		if lostRace(err) {
			replay, ferr := pc.findReplay(ctx, vp.PaymentDigest)
			if ferr != nil {
				return nil, ferr
			}
			if replay != nil {
				return pc.answerReplay(ctx, replay)
			}
		}
		return nil, thirdParty(vp.Connection, err)
	}
	st := res.Settlement
	if res.Outcome == OutcomeSettled && pc.flip(ctx, vp, st, res.TransactionHash) {
		return pc.grant(ctx, st, false)
	}
	return pc.answer(ctx, st, false)
}

// lostRace reports a settle refused because a concurrent call holds the
// payment or the payer's pending purchase.
func lostRace(err error) bool {
	for _, fe := range core.FieldErrors(err) {
		if fe.Field == "base" && (fe.Code == raceCodes[x402.RulePaymentDigest] || fe.Code == CodeCreditPurchasePending) {
			return true
		}
	}
	return false
}

// flip records the settlement settled with its hash; a failed write
// (a hash another settlement holds) leaves it pending and is logged.
func (pc *purchase) flip(ctx context.Context, vp *VerifiedPayment, st *x402.Settlement, hash string) bool {
	before := *st
	st.Status, st.TransactionHash, st.UpdatedAt = x402.SettlementStatusSettled, &hash, pc.s.d.Clock.Now().UTC()
	err := pc.s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		return r.X402Settlements.Update(ctx, st)
	})
	if err != nil {
		*st = before
		pc.s.log.WarnContext(ctx, "x402 credit purchase failed", "organization_id", pc.org.String(),
			"reason", "flip_failed", "error", err.Error(), "network", vp.Network().String())
		return false
	}
	return true
}

// grant grants the settled settlement; any failure is refused with base
// credit_grant_failed, the settlement kept for a replay.
func (pc *purchase) grant(ctx context.Context, st *x402.Settlement, replayed bool) (*CreditPurchase, error) {
	granted, err := pc.s.GrantCreditPurchase(ctx, pc.org, st.ID)
	if err != nil {
		pc.s.log.WarnContext(ctx, "x402 credit purchase failed", "organization_id", pc.org.String(), "settlement", st.ID.String(),
			"reason", "grant_failed", "error", err.Error(), "network", st.Network.String())
		return nil, refusal(CodeCreditGrantFailed)
	}
	return pc.answer(ctx, granted, replayed)
}

// answer reads what the settlement granted.
func (pc *purchase) answer(ctx context.Context, st *x402.Settlement, replayed bool) (*CreditPurchase, error) {
	out := &CreditPurchase{Settlement: st, Replayed: replayed}
	err := pc.s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		if !st.SubscriptionID.IsZero() {
			sub, err := r.Subscriptions.Get(ctx, pc.org, st.SubscriptionID)
			if err != nil {
				return fmt.Errorf("get subscription %s: %w", st.SubscriptionID, err)
			}
			out.Subscription = sub
		}
		if !st.WalletTransactionID.IsZero() {
			t, err := r.WalletTransactions.Get(ctx, pc.org, st.WalletTransactionID)
			if err != nil {
				return fmt.Errorf("get wallet transaction %s: %w", st.WalletTransactionID, err)
			}
			out.CreditsGranted = &t.CreditAmount
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// validate checks the purchase: the codes and the plan's eligibility,
// then, once the payment is verified, what the grant will find or
// create for its payer.
//
// source: app/services/x402/credit_purchases/validate_service.rb
func (pc *purchase) validate(ctx context.Context, r port.Repos, conn *x402.Connection, vp *VerifiedPayment) error {
	var v core.Validator
	v.Required("plan_code", pc.in.PlanCode)
	v.Required("wallet_code", pc.in.WalletCode)
	if err := v.Err(); err != nil {
		return err
	}
	p, err := r.Plans.GetByCode(ctx, pc.org, pc.in.PlanCode)
	if errors.Is(err, core.ErrNotFound) {
		return core.NotFound("plan")
	}
	if err != nil {
		return fmt.Errorf("get plan %q: %w", pc.in.PlanCode, err)
	}
	charges, err := r.Charges.ListByPlan(ctx, pc.org, p.ID)
	if err != nil {
		return fmt.Errorf("list charges: %w", err)
	}
	if code, err := planRefusal(ctx, r, p, charges); err != nil || code != "" {
		if err != nil {
			return err
		}
		return refusal(code)
	}
	if vp == nil {
		return nil
	}
	return pc.validatePayer(ctx, r, conn, vp)
}

// validatePayer checks what the grant will find or create for the
// verified payer.
func (pc *purchase) validatePayer(ctx context.Context, r port.Repos, conn *x402.Connection, vp *VerifiedPayment) error {
	payer, family := vp.PayerAddress, vp.Family()
	cust, err := r.Customers.GetByX402AgentAddress(ctx, pc.org, x402.NormalizeAgentAddress(payer))
	switch {
	case errors.Is(err, core.ErrNotFound):
		cust = nil
	case err != nil:
		return fmt.Errorf("get customer by x402 agent address: %w", err)
	}
	if cust == nil {
		if !conn.AutoCreateCustomers {
			return refusal(CodeBuyerNotRecognized)
		}
		if taken, err := customerExternalIDTaken(ctx, r, pc.org, payer, family); err != nil || taken {
			if err != nil {
				return err
			}
			return refusal(CodeBuyerExternalIDTaken)
		}
	}
	var w *wallet.Wallet
	var subs []*subscription.Subscription
	var active *subscription.Subscription
	subscriptionID, _ := x402.SubscriptionExternalID(payer, pc.in.PlanCode, family)
	if cust != nil {
		switch got, err := r.Wallets.GetByCode(ctx, pc.org, cust.ID, pc.in.WalletCode); {
		case err == nil:
			w = got
		case !errors.Is(err, core.ErrNotFound):
			return fmt.Errorf("get wallet %q: %w", pc.in.WalletCode, err)
		}
		all, err := r.Subscriptions.ListByCustomer(ctx, pc.org, cust.ID,
			subscription.StatusActive, subscription.StatusPending, subscription.StatusIncomplete)
		if err != nil {
			return fmt.Errorf("list subscriptions: %w", err)
		}
		for _, sub := range all {
			if sub.ExternalID != subscriptionID {
				continue
			}
			subs = append(subs, sub)
			if active == nil && sub.Status == subscription.StatusActive {
				active = sub
			}
		}
	}
	if w != nil && !w.X402Enabled {
		return refusal(CodeWalletNotX402Enabled)
	}
	if active == nil && len(subs) > 0 {
		return refusal(CodeSubscriptionNotActive)
	}
	if active == nil {
		taken, err := subscriptionExternalIDTaken(ctx, r, pc.org, subscriptionID, cust)
		if err != nil {
			return err
		}
		if taken {
			return refusal(CodeSubscriptionExternalIDTaken)
		}
	}
	if cust != nil && w == nil {
		reached, err := walletLimitReached(ctx, r, cust)
		if err != nil {
			return err
		}
		if reached {
			return refusal(CodeWalletLimitReached)
		}
	}
	var maximum *int64
	if w != nil {
		maximum = w.PaidTopUpMaxAmount
	} else {
		if err := shapeErrors(pc.in.Wallet); err != nil {
			return err
		}
		maximum = pc.in.Wallet.PaidTopUpMaxAmountCents
	}
	if cents := vp.SettledAmountCents(); maximum != nil && cents != nil && (!cents.IsInt64() || cents.Int64() > *maximum) {
		return fieldError("payment_requirements", wallet.CodeAboveMaximum)
	}
	return nil
}

// customerExternalIDTaken reports whether a live customer holds the
// payer's derived external ID.
func customerExternalIDTaken(ctx context.Context, r port.Repos, org core.OrganizationID, payer string, family x402.Family) (bool, error) {
	id, ok := x402.CustomerExternalID(payer, family)
	if !ok {
		return false, nil
	}
	_, err := r.Customers.GetByExternalID(ctx, org, id)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, core.ErrNotFound):
		return false, nil
	}
	return false, fmt.Errorf("get customer by external id: %w", err)
}

// subscriptionExternalIDTaken reports whether an active subscription of
// another customer than cust holds the derived subscription ID.
func subscriptionExternalIDTaken(ctx context.Context, r port.Repos, org core.OrganizationID, id string, cust *customer.Customer) (bool, error) {
	sub, err := r.Subscriptions.GetByExternalID(ctx, org, id)
	switch {
	case errors.Is(err, core.ErrNotFound):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("get subscription by external id: %w", err)
	}
	return sub.Status == subscription.StatusActive && (cust == nil || sub.CustomerID != cust.ID), nil
}

// walletLimitReached reports whether the customer holds the most active
// wallets the organization allows.
func walletLimitReached(ctx context.Context, r port.Repos, c *customer.Customer) (bool, error) {
	o, err := r.Organizations.Get(ctx, c.OrganizationID)
	if err != nil {
		return false, fmt.Errorf("get organization: %w", err)
	}
	actives, err := kernel.All(func(p core.PageRequest) (core.Page[*wallet.Wallet], error) {
		return r.Wallets.List(ctx, c.OrganizationID, wallet.Filter{CustomerID: c.ID, Status: wallet.StatusActive}, p)
	})
	if err != nil {
		return false, fmt.Errorf("list wallets of customer %s: %w", c.ID, err)
	}
	return len(actives) >= o.MaxWalletsPerCustomer, nil
}

// shapeErrors checks the shape of the wallet to create: present, in USD,
// with a positive rate and positive, ordered top-up limits.
func shapeErrors(w *WalletShape) error {
	var v core.Validator
	if w == nil {
		v.Add("wallet", core.CodeRequired)
		return v.Err()
	}
	v.Check(w.Currency == walletCurrency, "wallet", CodeCurrencyNotSupported)
	rate, err := money.Parse(w.RateAmount)
	v.Check(w.RateAmount != "" && err == nil && rate.IsPositive(), "wallet", CodeInvalidRateAmount)
	limits := []*int64{w.PaidTopUpMinAmountCents, w.PaidTopUpMaxAmountCents}
	ok := !slices.ContainsFunc(limits, func(n *int64) bool { return n != nil && *n <= 0 })
	if lo, hi := w.PaidTopUpMinAmountCents, w.PaidTopUpMaxAmountCents; lo != nil && hi != nil && *hi < *lo {
		ok = false
	}
	v.Check(ok, "wallet", CodeInvalidPaidTopUpLimits)
	return v.Err()
}

// planRefusal is why p cannot be an x402 plan: plan_currency_not_supported
// outside USD, plan_not_usage_only with a fee, a commitment, a fixed
// charge or a charge minimum; "" when it can.
//
// source: app/services/x402/plan_eligibility.rb
func planRefusal(ctx context.Context, r port.Repos, p *catalog.Plan, charges []*catalog.Charge) (string, error) {
	if p.Currency.String() != routeCurrency {
		return CodePlanCurrencyNotSupported, nil
	}
	ok, err := usageOnly(ctx, r, p, charges)
	if err != nil {
		return "", err
	}
	if !ok {
		return CodePlanNotUsageOnly, nil
	}
	return "", nil
}
