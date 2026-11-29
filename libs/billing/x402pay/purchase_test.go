package x402pay_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/x402pay"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// requestKey is the idempotency key of the purchase spec.
const requestKey = "agent-request-0001"

// purchaseEnv is a grant environment with a credit purchase of ten
// dollars by the EVM payer.
type purchaseEnv struct {
	*grantEnv
	in x402pay.CreditPurchaseInput
}

// source: spec/services/x402/credit_purchases/purchase_service_spec.rb:11-33
func newPurchase(t *testing.T) *purchaseEnv {
	t.Helper()
	g := newGrantEnv(t)
	reqs := evmRequirements(t)
	reqs["amount"] = "10000000"
	pay := evmPayment(t, reqs)
	authorization(pay)["value"] = "10000000"
	return &purchaseEnv{grantEnv: g, in: x402pay.CreditPurchaseInput{
		ConnectionCode: g.conn.Code, PlanCode: "agent_api", WalletCode: "agent_credits",
		Wallet:  &x402pay.WalletShape{Name: new("Agent credits"), RateAmount: "0.001", Currency: "USD"},
		Payment: pay, PaymentRequirements: reqs, IdempotencyKey: new(requestKey),
	}}
}

func (p *purchaseEnv) purchase() (*x402pay.CreditPurchase, error) {
	return p.svc.PurchaseCredits(p.h.Ctx, p.h.OrgID(), p.in)
}

func (p *purchaseEnv) mustPurchase(t *testing.T) *x402pay.CreditPurchase {
	t.Helper()
	out, err := p.purchase()
	if err != nil {
		t.Fatalf("PurchaseCredits: %v", err)
	}
	return out
}

// digest is the digest of the purchase's payment.
func (p *purchaseEnv) digest(t *testing.T) string {
	t.Helper()
	d, err := x402.ComputeDigest(p.in.Payment, baseSepolia, sepoliaUSDC)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// holding stores a settlement of the purchase's payment.
func (p *purchaseEnv) holding(t *testing.T, kind x402.SettlementKind, key *string, opts ...func(*x402.Settlement)) *x402.Settlement {
	t.Helper()
	digest := p.digest(t)
	return pendingPurchase(t, p.env, p.conn, evmPayer, kind, append([]func(*x402.Settlement){func(s *x402.Settlement) {
		s.PaymentDigest = digest
		s.SettledAmountCents, s.SettledAmountAtomic = 1000, s.SettledAmountAtomic.SetInt64(10_000_000)
		if kind == x402.SettlementKindCreditPurchase {
			s.RequestKeyDigest = x402.RequestKeyDigestOf(key)
			s.PurchaseSettings = settings("0.001")
		}
	}}, opts...)...)
}

func (p *purchaseEnv) count() (settlements, customers, transactions int) {
	p.h.Do(func(ctx context.Context, r port.Repos) error {
		settlements = len(p.allSettlements(ctx, r))
		cs, err := r.Customers.List(ctx, p.h.OrgID(), customer.Filter{}, core.PageRequest{Size: 100})
		if err != nil {
			return err
		}
		customers = len(cs.Items)
		ws, err := r.WalletTransactions.List(ctx, p.h.OrgID(), wallet.TransactionFilter{}, core.PageRequest{Size: 100})
		transactions = len(ws.Items)
		return err
	})
	return
}

// allSettlements lists the organization's settlements, due or not.
func (p *purchaseEnv) allSettlements(ctx context.Context, r port.Repos) []*x402.Settlement {
	p.t.Helper()
	pending, err := r.X402Settlements.ListPendingReconciliation(ctx, p.h.OrgID(), p.h.Now().AddDate(10, 0, 0))
	if err != nil {
		p.t.Fatal(err)
	}
	out := pending
	if p.in.Payment == nil {
		return out
	}
	if st, err := r.X402Settlements.GetLiveByDigest(ctx, p.h.OrgID(), p.digest(p.t)); err == nil && st.Status == x402.SettlementStatusSettled {
		out = append(out, st)
	}
	return out
}

// source: spec/services/x402/credit_purchases/purchase_service_spec.rb:92-126
func TestPurchaseCreditsFirstPurchase(t *testing.T) {
	p := newPurchase(t)
	out := p.mustPurchase(t)

	st := out.Settlement
	if st.Status != x402.SettlementStatusSettled || st.TransactionHash == nil || *st.TransactionHash != settledHash || out.Replayed {
		t.Errorf("settlement: got = %s %v replayed=%v, want = settled %s replayed=false", st.Status, st.TransactionHash, out.Replayed, settledHash)
	}
	if out.CreditsGranted == nil || out.CreditsGranted.Cmp(money.MustParse("10000")) != 0 {
		t.Errorf("credits granted: got = %v, want = 10000", out.CreditsGranted)
	}
	if out.Subscription == nil || out.Subscription.ExternalID != "x402_"+evmPayer+"_agent_api" || out.Subscription.StartedAt == nil {
		t.Errorf("subscription: got = %+v, want = x402_%s_agent_api, started", out.Subscription, evmPayer)
	}
	stored := p.settlement(t, st.ID)
	if want := x402.RequestKeyDigestOf(new(requestKey)); stored.RequestKeyDigest == nil || *stored.RequestKeyDigest != *want {
		t.Errorf("request key digest: got = %v, want = %s", stored.RequestKeyDigest, *want)
	}
	wantSettings := x402.Object{
		"plan_code": "agent_api", "wallet_code": "agent_credits",
		"wallet": map[string]any{"name": "Agent credits", "rate_amount": "0.001", "currency": "USD"},
	}
	if !x402.SameObject(stored.PurchaseSettings, wantSettings) {
		t.Errorf("purchase settings: got = %v, want = %v", stored.PurchaseSettings, wantSettings)
	}
	if stored.WalletTransactionID.IsZero() || stored.SettledAmountCents != 1000 {
		t.Errorf("grant: got = %s %d, want = a wallet transaction of 1000", stored.WalletTransactionID, stored.SettledAmountCents)
	}
	if v, s := p.fac.count("verify"), p.fac.count("settle"); v != 1 || s != 1 {
		t.Errorf("facilitator calls: got = verify %d settle %d, want = 1 1", v, s)
	}
}

// source: spec/services/x402/credit_purchases/purchase_service_spec.rb:128-192
func TestPurchaseCreditsKeys(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  *string
		ok   bool
	}{
		{"without an idempotency key", nil, true},
		{"with a key of 16 characters", new(strings.Repeat("k", 16)), true},
		{"with a key of 128 characters", new(strings.Repeat("k", 128)), true},
		{"with a key shorter than 16 characters", new("short-key"), false},
		{"with a key longer than 128 characters", new(strings.Repeat("k", 129)), false},
		{"with a key outside printable ASCII", new("agent-request-é0001"), false},
		{"with a key holding a control character", new("agent-request\x01-0001"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPurchase(t)
			p.in.IdempotencyKey = tc.key
			out, err := p.purchase()
			if !tc.ok {
				wantError(t, err, "idempotency_key: invalid_value")
				if n := p.fac.count("verify"); n != 0 {
					t.Errorf("verify calls: got = %d, want = 0", n)
				}
				return
			}
			if err != nil {
				t.Fatalf("PurchaseCredits: %v", err)
			}
			stored := p.settlement(t, out.Settlement.ID)
			if (stored.RequestKeyDigest == nil) != (tc.key == nil) {
				t.Errorf("request key digest: got = %v, want = one when keyed", stored.RequestKeyDigest)
			}
		})
	}
}

// source: spec/services/x402/credit_purchases/purchase_service_spec.rb:186-192
func TestPurchaseCreditsShapeKeys(t *testing.T) {
	p := newPurchase(t)
	p.in.Wallet.PaidTopUpMaxAmountCents = new(int64(5000))
	out := p.mustPurchase(t)
	shape, _ := p.settlement(t, out.Settlement.ID).PurchaseSettings["wallet"].(map[string]any)
	want := map[string]any{"name": "Agent credits", "rate_amount": "0.001", "currency": "USD", "paid_top_up_max_amount_cents": int64(5000)}
	if !x402.SameObject(shape, want) {
		t.Errorf("wallet shape: got = %v, want = %v", shape, want)
	}
	w := p.h.ReloadWallet(p.h.ReloadWalletTransaction(out.Settlement.WalletTransactionID).WalletID)
	if w.PaidTopUpMaxAmount == nil || *w.PaidTopUpMaxAmount != 5000 {
		t.Errorf("wallet maximum: got = %v, want = 5000", w.PaidTopUpMaxAmount)
	}
}

// source: spec/services/x402/credit_purchases/purchase_service_spec.rb:194-212
func TestPurchaseCreditsSolana(t *testing.T) {
	p := newPurchase(t)
	reqs := svmRequirements(t)
	reqs["amount"] = "10000"
	p.in.Payment, p.in.PaymentRequirements = svmPayment(t, reqs), reqs
	p.fac.verify = func() (x402.VerifyResult, error) {
		return x402.VerifyResult{Valid: true, Payer: svmPayer, Response: x402.Object{"isValid": true, "payer": svmPayer}}, nil
	}
	signature := x402.Base58Encode([]byte(strings.Repeat("\xab", 64)))
	p.fac.settle = func() (x402.SettleResult, error) { return settled(signature, string(devnet)), nil }
	out := p.mustPurchase(t)
	if out.Settlement.Status != x402.SettlementStatusSettled || out.Settlement.PayerAddress != svmPayer {
		t.Errorf("settlement: got = %s %s, want = settled %s", out.Settlement.Status, out.Settlement.PayerAddress, svmPayer)
	}
	if c := p.agent(t, svmPayer); c == nil || c.ID != out.Settlement.CustomerID {
		t.Errorf("customer: got = %v, want = the Solana payer's", c)
	}
}

// refusalCase is a purchase refused before the settle.
type refusalCase struct {
	name   string
	source string
	setup  func(t *testing.T, p *purchaseEnv)
	want   string
	verify int
}

func runRefusals(t *testing.T, cases []refusalCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newPurchase(t)
			if tc.setup != nil {
				tc.setup(t, p)
			}
			s0, c0, w0 := p.count()
			out, err := p.purchase()
			wantError(t, err, tc.want)
			if out != nil {
				t.Errorf("answer: got = %+v, want = none", out)
			}
			if s, c, w := p.count(); s != s0 || c != c0 || w != w0 {
				t.Errorf("rows: got = %d %d %d, want = %d %d %d", s, c, w, s0, c0, w0)
			}
			if v, s := p.fac.count("verify"), p.fac.count("settle"); v != tc.verify || s != 0 {
				t.Errorf("facilitator calls: got = verify %d settle %d, want = verify %d settle 0", v, s, tc.verify)
			}
		})
	}
}

func TestPurchaseCreditsInputRefusals(t *testing.T) {
	runRefusals(t, []refusalCase{
		{
			name: "without a payment", source: "238-242", setup: func(_ *testing.T, p *purchaseEnv) { p.in.Payment = nil },
			want: "payment: invalid_payment",
		},
		{
			name: "without payment requirements", source: "244-248", setup: func(_ *testing.T, p *purchaseEnv) { p.in.PaymentRequirements = nil },
			want: "payment_requirements: invalid_payment_requirements",
		},
		{name: "with a network outside CAIP-2", source: "250-254", setup: func(_ *testing.T, p *purchaseEnv) {
			p.in.PaymentRequirements["network"] = "base-sepolia"
		}, want: "payment: unsupported_network"},
		{
			name: "with an unknown connection", source: "256-262", setup: func(_ *testing.T, p *purchaseEnv) { p.in.ConnectionCode = "unknown" },
			want: "connection_not_found",
		},
		{name: "with a discarded connection", source: "264-270", setup: func(_ *testing.T, p *purchaseEnv) {
			p.h.Do(func(ctx context.Context, r port.Repos) error {
				p.conn.DeletedAt = new(p.h.Now())
				return r.X402Connections.Update(ctx, p.conn)
			})
		}, want: "connection_not_found"},
		{
			name: "with a testnet connection on an organization running on mainnet", source: "272-291",
			setup: func(_ *testing.T, p *purchaseEnv) { p.mainnet() }, want: "connection_code: environment_not_enabled",
		},
		{
			name: "with an unknown plan", source: "311-322", setup: func(_ *testing.T, p *purchaseEnv) { p.in.PlanCode = "unknown" },
			want: "plan_not_found",
		},
		{
			name: "without a plan code", source: "validate_service_spec.rb:20-26", setup: func(_ *testing.T, p *purchaseEnv) { p.in.PlanCode = "" },
			want: "plan_code: value_is_mandatory",
		},
		{
			name: "with a blank wallet code", source: "validate_service_spec.rb:28-34", setup: func(_ *testing.T, p *purchaseEnv) { p.in.WalletCode = " " },
			want: "wallet_code: value_is_mandatory",
		},
		{name: "with a EUR plan", source: "validate_service_spec.rb:60-66", setup: func(_ *testing.T, p *purchaseEnv) {
			p.updatePlan(func(pl *catalog.Plan) { pl.Currency = money.MustCurrency("EUR") })
		}, want: "base: plan_currency_not_supported"},
		{name: "with a base fee", source: "validate_service_spec.rb:68-74", setup: func(_ *testing.T, p *purchaseEnv) {
			p.updatePlan(func(pl *catalog.Plan) { pl.Amount = 100 })
		}, want: "base: plan_not_usage_only"},
		{name: "with a /verify reject", source: "324-328", setup: func(_ *testing.T, p *purchaseEnv) {
			p.fac.verify = func() (x402.VerifyResult, error) {
				return x402.VerifyResult{InvalidReason: "invalid_exact_evm_payload_signature", Response: x402.Object{"isValid": false}}, nil
			}
		}, want: "payment: invalid_exact_evm_payload_signature", verify: 1},
	})
}

func TestPurchaseCreditsPayerRefusals(t *testing.T) {
	refuse := func(in *x402pay.ConnectionInput) { in.AutoCreateCustomers = new(false) }
	runRefusals(t, []refusalCase{
		{name: "with an unknown payer the connection refuses", source: "validate_service_spec.rb:122-128", setup: func(_ *testing.T, p *purchaseEnv) {
			p.conn = p.connection([]x402.Network{baseSepolia}, map[x402.Family]string{x402.FamilyEVM: evmPayout}, refuse)
			p.in.ConnectionCode = p.conn.Code
		}, want: "base: buyer_not_recognized", verify: 1},
		{name: "with an unknown payer whose external id another customer holds", source: "350-354", setup: func(_ *testing.T, p *purchaseEnv) {
			p.h.Customer(func(c *customer.Customer) { c.ExternalID = "x402_" + evmPayer })
		}, want: "base: buyer_external_id_taken", verify: 1},
		{name: "with the payer's subscription id held by another customer", source: "356-360", setup: func(_ *testing.T, p *purchaseEnv) {
			p.h.Subscription(p.h.Customer(), p.plan, func(s *subscription.Subscription) { s.ExternalID = "x402_" + evmPayer + "_agent_api" })
		}, want: "base: subscription_external_id_taken", verify: 1},
		{name: "with the payer's wallet not x402-enabled", source: "validate_service_spec.rb:473-479", setup: func(_ *testing.T, p *purchaseEnv) {
			p.h.Wallet(p.existingAgent(), "0", agentWallet("0.001"), func(w *wallet.Wallet) { w.X402Enabled = false })
		}, want: "base: wallet_not_x402_enabled", verify: 1},
		{name: "with a pending subscription for the plan", source: "validate_service_spec.rb:539-545", setup: func(_ *testing.T, p *purchaseEnv) {
			p.h.Subscription(p.existingAgent(), p.plan, func(s *subscription.Subscription) {
				s.ExternalID, s.Status, s.StartedAt = "x402_"+evmPayer+"_agent_api", subscription.StatusPending, nil
				s.SubscriptionAt = p.h.Now().AddDate(0, 0, 7)
			})
		}, want: "base: subscription_not_active", verify: 1},
		{name: "with the payer at the wallet cap", source: "362-369", setup: func(_ *testing.T, p *purchaseEnv) {
			p.capWallets(1)
			p.h.Wallet(p.existingAgent(), "0")
		}, want: "base: wallet_limit_reached", verify: 1},
		{
			name: "with a wallet shape outside USD", source: "371-375", setup: func(_ *testing.T, p *purchaseEnv) { p.in.Wallet.Currency = "EUR" },
			want: "wallet: currency_not_supported", verify: 1,
		},
		{
			name: "with a lowercase currency", source: "validate_service_spec.rb:216-222", setup: func(_ *testing.T, p *purchaseEnv) { p.in.Wallet.Currency = "usd" },
			want: "wallet: currency_not_supported", verify: 1,
		},
		{
			name: "without a wallet shape", source: "validate_service_spec.rb:192-198", setup: func(_ *testing.T, p *purchaseEnv) { p.in.Wallet = nil },
			want: "wallet: value_is_mandatory", verify: 1,
		},
		{
			name: "with a rate amount of zero", source: "validate_service_spec.rb:232-238", setup: func(_ *testing.T, p *purchaseEnv) { p.in.Wallet.RateAmount = "0" },
			want: "wallet: invalid_rate_amount", verify: 1,
		},
		{
			name: "with a rate amount that is not a number", source: "validate_service_spec.rb:272-286", setup: func(_ *testing.T, p *purchaseEnv) { p.in.Wallet.RateAmount = "1,5" },
			want: "wallet: invalid_rate_amount", verify: 1,
		},
		{
			name: "without a rate amount", source: "validate_service_spec.rb:296-302", setup: func(_ *testing.T, p *purchaseEnv) { p.in.Wallet.RateAmount = "" },
			want: "wallet: invalid_rate_amount", verify: 1,
		},
		{name: "with a shape maximum below the payment", source: "validate_service_spec.rb:311-317", setup: func(_ *testing.T, p *purchaseEnv) {
			p.in.Wallet.PaidTopUpMinAmountCents, p.in.Wallet.PaidTopUpMaxAmountCents = new(int64(500)), new(int64(999))
		}, want: "payment_requirements: amount_above_maximum", verify: 1},
		{name: "with the maximum below the minimum", source: "validate_service_spec.rb:327-333", setup: func(_ *testing.T, p *purchaseEnv) {
			p.in.Wallet.PaidTopUpMinAmountCents, p.in.Wallet.PaidTopUpMaxAmountCents = new(int64(500)), new(int64(400))
		}, want: "wallet: invalid_paid_top_up_limits", verify: 1},
		{name: "with a minimum of zero", source: "validate_service_spec.rb:335-341", setup: func(_ *testing.T, p *purchaseEnv) {
			p.in.Wallet.PaidTopUpMinAmountCents = new(int64(0))
		}, want: "wallet: invalid_paid_top_up_limits", verify: 1},
		{name: "with every shape rule broken", source: "validate_service_spec.rb:368-375", setup: func(_ *testing.T, p *purchaseEnv) {
			p.in.Wallet = &x402pay.WalletShape{Currency: "EUR", RateAmount: "-1", PaidTopUpMaxAmountCents: new(int64(0))}
		}, want: "wallet: currency_not_supported, wallet: invalid_rate_amount, wallet: invalid_paid_top_up_limits", verify: 1},
		{name: "with an x402 wallet whose maximum is below the payment", source: "validate_service_spec.rb:481-487", setup: func(_ *testing.T, p *purchaseEnv) {
			p.h.Wallet(p.existingAgent(), "0", agentWallet("0.001"), func(w *wallet.Wallet) { w.PaidTopUpMaxAmount = new(int64(999)) })
		}, want: "payment_requirements: amount_above_maximum", verify: 1},
	})
}

// source: spec/services/x402/credit_purchases/validate_service_spec.rb
func TestPurchaseCreditsPayerPasses(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, p *purchaseEnv)
	}{
		{"with the maximum equal to the payment (319-325)", func(_ *testing.T, p *purchaseEnv) {
			p.in.Wallet.PaidTopUpMaxAmountCents = new(int64(1000))
		}},
		{"with a numeric-looking rate (224-230)", func(_ *testing.T, p *purchaseEnv) { p.in.Wallet.RateAmount = "1e-3" }},
		{"with a known payer the connection would refuse (387-393)", func(_ *testing.T, p *purchaseEnv) {
			p.existingAgent()
			p.conn = p.connection([]x402.Network{baseSepolia}, map[x402.Family]string{x402.FamilyEVM: evmPayout},
				func(in *x402pay.ConnectionInput) { in.AutoCreateCustomers = new(false) })
			p.in.ConnectionCode = p.conn.Code
		}},
		{"with an x402 wallet, ignoring the shape (514-536)", func(_ *testing.T, p *purchaseEnv) {
			p.h.Wallet(p.existingAgent(), "0", agentWallet("0.001"))
			p.in.Wallet = nil
		}},
		{"with a minimum top-up above the payment (506-512)", func(_ *testing.T, p *purchaseEnv) {
			p.h.Wallet(p.existingAgent(), "0", agentWallet("0.001"), func(w *wallet.Wallet) { w.PaidTopUpMinAmount = new(int64(5000)) })
		}},
		{"with the requested wallet among the capped ones (435-444)", func(_ *testing.T, p *purchaseEnv) {
			p.capWallets(1)
			p.h.Wallet(p.existingAgent(), "0", agentWallet("0.001"))
		}},
		{"with a terminated subscription for the plan (566-572)", func(_ *testing.T, p *purchaseEnv) {
			p.h.Subscription(p.existingAgent(), p.plan, func(s *subscription.Subscription) {
				s.ExternalID, s.Status, s.TerminatedAt = "x402_"+evmPayer+"_agent_api", subscription.StatusTerminated, new(p.h.Now())
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPurchase(t)
			tc.setup(t, p)
			out := p.mustPurchase(t)
			if out.Settlement.WalletTransactionID.IsZero() {
				t.Errorf("grant: got = none, want = a wallet transaction")
			}
		})
	}
}

// source: spec/services/x402/credit_purchases/purchase_service_spec.rb:330-348
func TestPurchaseCreditsVerifyFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		verify func() (x402.VerifyResult, error)
	}{
		{"with a facilitator outage on /verify", func() (x402.VerifyResult, error) {
			return x402.VerifyResult{}, &x402.FacilitatorError{Kind: x402.ErrFacilitatorUnavailable, Message: "verify: HTTP 503"}
		}},
		{"with a /verify payer other than the payment's", func() (x402.VerifyResult, error) {
			return x402.VerifyResult{Valid: true, Payer: otherPayTo, Response: x402.Object{"isValid": true}}, nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPurchase(t)
			p.fac.verify = tc.verify
			_, err := p.purchase()
			var tp *x402pay.ThirdPartyError
			if !errors.As(err, &tp) || tp.Code != "unavailable_error" || tp.ThirdParty != x402.FacilitatorCoinbaseCDP {
				t.Errorf("error: got = %v, want = a coinbase_cdp unavailable_error", err)
			}
			if s, _, _ := p.count(); s != 0 {
				t.Errorf("settlements: got = %d, want = 0", s)
			}
		})
	}
}

// source: spec/services/x402/credit_purchases/purchase_service_spec.rb:377-381
func TestPurchaseCreditsPayerPending(t *testing.T) {
	p := newPurchase(t)
	pendingPurchase(t, p.env, p.conn, evmPayer, x402.SettlementKindCreditPurchase)
	_, err := p.purchase()
	wantError(t, err, "base: credit_purchase_pending")
	if n := p.fac.count("settle"); n != 0 {
		t.Errorf("settle calls: got = %d, want = 0", n)
	}
}

// source: spec/services/x402/credit_purchases/purchase_service_spec.rb:383-408
func TestPurchaseCreditsPending(t *testing.T) {
	for _, tc := range []struct {
		name   string
		setup  func(t *testing.T, p *purchaseEnv)
		logged string
	}{
		{"with settlement_pending", func(_ *testing.T, p *purchaseEnv) {
			p.fac.settle = func() (x402.SettleResult, error) {
				return x402.SettleResult{Outcome: x402.SettleOutcomeSettlementPending, Network: string(baseSepolia), Response: x402.Object{}}, nil
			}
		}, ""},
		{"with a settle timeout", func(_ *testing.T, p *purchaseEnv) {
			p.fac.settle = func() (x402.SettleResult, error) {
				return x402.SettleResult{Outcome: x402.SettleOutcomeNoResponse, ErrorReason: "no_response", Response: x402.Object{}}, nil
			}
		}, ""},
		{"with the settled hash held by another settlement", func(t *testing.T, p *purchaseEnv) {
			other := p.otherConnection()
			hash := settledHash
			pendingPurchase(t, p.env, other, otherPayTo, x402.SettlementKindCreditPurchase, func(s *x402.Settlement) {
				s.OrganizationID, s.PayeeAddress = other.OrganizationID, other.PayoutAddresses[x402.FamilyEVM]
				s.Status, s.TransactionHash, s.ReconcileAfter = x402.SettlementStatusSettled, &hash, nil
			})
		}, "reason=flip_failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPurchase(t)
			tc.setup(t, p)
			out := p.mustPurchase(t)
			st := out.Settlement
			if st.Status != x402.SettlementStatusPending || !st.CustomerID.IsZero() || !st.WalletTransactionID.IsZero() || out.Replayed {
				t.Errorf("answer: got = %s %s %s replayed=%v, want = pending, ungranted, not replayed", st.Status, st.CustomerID, st.WalletTransactionID, out.Replayed)
			}
			if st.ReconcileAfter == nil {
				t.Errorf("reconcile after: got = none, want = a time")
			}
			if out.CreditsGranted != nil || out.Subscription != nil {
				t.Errorf("grant: got = %v %v, want = none", out.CreditsGranted, out.Subscription)
			}
			if tc.logged != "" && !strings.Contains(p.log.String(), tc.logged) {
				t.Errorf("log: got = %q, want = %q", p.log.String(), tc.logged)
			}
		})
	}
}

// source: spec/services/x402/credit_purchases/purchase_service_spec.rb:449-465
func TestPurchaseCreditsGrantFailure(t *testing.T) {
	p := newPurchase(t)
	p.fac.onSettle = func() { p.updatePlan(func(pl *catalog.Plan) { pl.Status = catalog.PlanStatusDeleted }) }
	_, err := p.purchase()
	wantError(t, err, "base: credit_grant_failed")
	if !strings.Contains(p.log.String(), "reason=grant_failed") || !strings.Contains(p.log.String(), "plan_not_found") {
		t.Errorf("log: got = %q, want = the grant's refusal", p.log.String())
	}
	st, err := p.liveByDigest(t)
	if err != nil || st.Status != x402.SettlementStatusSettled || !st.WalletTransactionID.IsZero() {
		t.Fatalf("settlement: got = %+v %v, want = settled, ungranted", st, err)
	}

	// source: purchase_service_spec.rb:605-628
	p.updatePlan(func(pl *catalog.Plan) { pl.Status = catalog.PlanStatusActive })
	out := p.mustPurchase(t)
	if !out.Replayed || out.Settlement.WalletTransactionID.IsZero() {
		t.Errorf("replay: got = replayed=%v %s, want = a replayed grant", out.Replayed, out.Settlement.WalletTransactionID)
	}
	if n := p.fac.count("settle"); n != 1 {
		t.Errorf("settle calls: got = %d, want = 1", n)
	}
}

// source: spec/services/x402/credit_purchases/purchase_service_spec.rb:467-733
func TestPurchaseCreditsReplays(t *testing.T) {
	t.Run("with a granted settlement holding the payment", func(t *testing.T) {
		p := newPurchase(t)
		first := p.mustPurchase(t)
		p.in.PlanCode = "other_plan"
		out := p.mustPurchase(t)
		if !out.Replayed || out.Settlement.ID != first.Settlement.ID || out.CreditsGranted == nil {
			t.Errorf("replay: got = replayed=%v %s %v, want = the first settlement, granted", out.Replayed, out.Settlement.ID, out.CreditsGranted)
		}
		if v, s := p.fac.count("verify"), p.fac.count("settle"); v != 1 || s != 1 {
			t.Errorf("facilitator calls: got = verify %d settle %d, want = 1 1", v, s)
		}
		if !strings.Contains(p.log.String(), "settings_changed=true") {
			t.Errorf("log: got = %q, want = the changed settings", p.log.String())
		}
		if _, _, n := p.count(); n != 1 {
			t.Errorf("wallet transactions: got = %d, want = 1", n)
		}
	})
	for _, tc := range []struct {
		name   string
		source string
		kind   x402.SettlementKind
		stored *string
		key    *string
		opts   []func(*x402.Settlement)
		want   string
		status x402.SettlementStatus
	}{
		{
			name: "with a pending settlement holding the payment", source: "653-672", kind: x402.SettlementKindCreditPurchase,
			stored: new(requestKey), key: new(requestKey), status: x402.SettlementStatusPending,
		},
		{
			name: "with a pending settlement presented by another request", source: "674-679", kind: x402.SettlementKindCreditPurchase,
			stored: new(requestKey), key: new("agent-request-0002"), want: "base: payment_already_settled",
		},
		{
			name: "with a keyed settlement presented without a key", source: "598-603", kind: x402.SettlementKindCreditPurchase,
			stored: new(requestKey), want: "base: payment_already_settled",
		},
		{
			name: "with a settlement made without a key presented without a key", source: "681-693", kind: x402.SettlementKindCreditPurchase,
			want: "base: payment_already_settled",
		},
		{
			name: "with an invoice payment holding the payment", source: "695-706", kind: x402.SettlementKindInvoicePayment,
			key: new(requestKey), want: "base: payment_already_settled",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPurchase(t)
			held := p.holding(t, tc.kind, tc.stored, tc.opts...)
			p.in.IdempotencyKey = tc.key
			out, err := p.purchase()
			if v := p.fac.count("verify"); v != 0 {
				t.Errorf("verify calls: got = %d, want = 0", v)
			}
			if tc.want != "" {
				wantError(t, err, tc.want)
				return
			}
			if err != nil {
				t.Fatalf("PurchaseCredits: %v", err)
			}
			if !out.Replayed || out.Settlement.ID != held.ID || out.Settlement.Status != tc.status {
				t.Errorf("replay: got = replayed=%v %s %s, want = %s %s", out.Replayed, out.Settlement.ID, out.Settlement.Status, held.ID, tc.status)
			}
		})
	}
	t.Run("with a failed settlement holding the payment", func(t *testing.T) {
		// source: purchase_service_spec.rb:714-726
		p := newPurchase(t)
		failed := p.holding(t, x402.SettlementKindCreditPurchase, new(requestKey), func(s *x402.Settlement) {
			s.Status, s.ReconcileAfter, s.ErrorReason = x402.SettlementStatusFailed, nil, new("invalid_exact_evm_payload_signature")
		})
		out := p.mustPurchase(t)
		if out.Replayed || out.Settlement.ID == failed.ID || out.Settlement.Status != x402.SettlementStatusSettled {
			t.Errorf("answer: got = replayed=%v %s %s, want = a new settled settlement", out.Replayed, out.Settlement.ID, out.Settlement.Status)
		}
		if st := p.settlement(t, failed.ID); st.Status != x402.SettlementStatusFailed {
			t.Errorf("failed row: got = %s, want = failed", st.Status)
		}
	})
	t.Run("with another organization's settlement holding the payment", func(t *testing.T) {
		// source: purchase_service_spec.rb:728-732
		p := newPurchase(t)
		other := p.otherConnection()
		digest := p.digest(t)
		pendingPurchase(t, p.env, other, evmPayer, x402.SettlementKindCreditPurchase, func(s *x402.Settlement) {
			s.OrganizationID, s.PayeeAddress, s.PaymentDigest = other.OrganizationID, other.PayoutAddresses[x402.FamilyEVM], digest
		})
		_, err := p.purchase()
		wantError(t, err, "base: payment_already_recorded")
	})
}

// source: spec/services/x402/credit_purchases/purchase_service_spec.rb:734-800
func TestPurchaseCreditsRace(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind x402.SettlementKind
		key  *string
		want string
	}{
		{"with the same payment inserted during /verify", x402.SettlementKindCreditPurchase, new(requestKey), ""},
		{"when another request inserted it", x402.SettlementKindCreditPurchase, new("agent-request-0002"), "base: payment_already_settled"},
		{"with an invoice payment inserted during /verify", x402.SettlementKindInvoicePayment, nil, "base: payment_already_settled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPurchase(t)
			var winner *x402.Settlement
			p.fac.verify = func() (x402.VerifyResult, error) {
				winner = p.holding(t, tc.kind, tc.key)
				return x402.VerifyResult{Valid: true, Payer: evmPayer, Response: x402.Object{"isValid": true, "payer": evmPayer}}, nil
			}
			out, err := p.purchase()
			if n := p.fac.count("settle"); n != 0 {
				t.Errorf("settle calls: got = %d, want = 0", n)
			}
			if tc.want != "" {
				wantError(t, err, tc.want)
				return
			}
			if err != nil {
				t.Fatalf("PurchaseCredits: %v", err)
			}
			if !out.Replayed || out.Settlement.ID != winner.ID {
				t.Errorf("answer: got = replayed=%v %s, want = the winner %s, replayed", out.Replayed, out.Settlement.ID, winner.ID)
			}
		})
	}
}

func (p *purchaseEnv) updatePlan(fn func(*catalog.Plan)) {
	p.h.Do(func(ctx context.Context, r port.Repos) error {
		pl, err := r.Plans.Get(ctx, p.h.OrgID(), p.plan.ID)
		if err != nil {
			return err
		}
		fn(pl)
		return r.Plans.Update(ctx, pl)
	})
}

func (p *purchaseEnv) capWallets(n int) {
	p.h.Do(func(ctx context.Context, r port.Repos) error {
		o, err := r.Organizations.Get(ctx, p.h.OrgID())
		if err != nil {
			return err
		}
		o.MaxWalletsPerCustomer = n
		return r.Organizations.Update(ctx, o)
	})
}

func (p *purchaseEnv) liveByDigest(t *testing.T) (*x402.Settlement, error) {
	t.Helper()
	var st *x402.Settlement
	var err error
	p.h.Do(func(ctx context.Context, r port.Repos) error {
		st, err = r.X402Settlements.GetLiveByDigest(ctx, p.h.OrgID(), p.digest(t))
		return nil
	})
	return st, err
}
