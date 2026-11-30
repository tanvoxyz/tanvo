package wallets_test

import (
	"cmp"
	"context"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/billing/wallets"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// splitPeriod is a charges period of the split tests.
type splitPeriod struct{ from, to time.Time }

func utc(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

var (
	// periodFactory is the charges period of lago's fee factories.
	periodFactory = splitPeriod{utc("2022-08-01T00:00:00Z"), utc("2022-08-31T23:59:59Z")}
	periodSep     = splitPeriod{utc("2026-09-01T00:00:00Z"), utc("2026-09-30T23:59:59Z")}
	periodOct     = splitPeriod{utc("2026-10-01T00:00:00Z"), utc("2026-10-31T23:59:59Z")}
	periodOct15   = splitPeriod{utc("2026-10-15T10:00:00Z"), utc("2026-10-31T23:59:59Z")}
	periodYear    = splitPeriod{utc("2026-01-01T00:00:00Z"), utc("2026-12-31T23:59:59Z")}
)

// splitFeeKind is where a fee of the split tests comes from.
type splitFeeKind int

const (
	usageFee splitFeeKind = iota
	draftFee
	progressiveFee
)

// splitFee is a fee of the split tests, turned into a [wallets.UsageFee]
// as the usage source does.
type splitFee struct {
	kind    splitFeeKind
	typ     core.FeeType // charge when unset
	metric  int          // index of the metric, -1 for none
	sub     int          // index of the subscription
	amount  int64
	taxes   int64
	coupons string // precise coupons
	cur     money.Currency
	period  splitPeriod
	target  string
}

func (f splitFee) usageFee(metrics []core.BillableMetricID, subs []core.SubscriptionID) wallets.UsageFee {
	typ := cmp.Or(f.typ, core.FeeTypeCharge)
	cur := f.cur
	if cur == (money.Currency{}) {
		cur = eur
	}
	period := f.period
	if period == (splitPeriod{}) {
		period = periodFactory
	}
	coupons := money.Zero
	if f.coupons != "" {
		coupons = *dec(f.coupons)
	}
	subTotal := money.NewFromInt(f.amount).Sub(coupons)
	uf := wallets.UsageFee{
		FeeType: typ, Currency: cur, TargetWalletCode: f.target, SubscriptionID: subs[f.sub],
		ChargesFrom: period.from, ChargesTo: period.to,
	}
	if f.metric >= 0 {
		uf.BillableMetricID = metrics[f.metric]
	}
	switch f.kind {
	case usageFee:
		uf.Exact = money.NewFromInt(f.amount + f.taxes)
		uf.Share, uf.SubTotal, uf.Taxes = true, subTotal, f.taxes
	case draftFee:
		uf.Exact = money.NewFromInt(f.amount + f.taxes).Sub(coupons)
		uf.Share, uf.SubTotal, uf.Taxes = true, subTotal, f.taxes
	case progressiveFee:
		uf.Exact = money.NewFromInt(-(kernel.RoundCents(subTotal) + f.taxes))
	}
	uf.Amount = kernel.RoundCents(uf.Exact)
	return uf
}

// wantSplit is a wallet's expected split: per subscription index, period
// start, then metric key written "m<index>" with an optional
// "/target_wallet_code".
type wantSplit map[int]map[time.Time]map[string]int64

func (w wantSplit) amounts(metrics []core.BillableMetricID, subs []core.SubscriptionID) wallet.OngoingBillableMetricAmounts {
	out := wallet.OngoingBillableMetricAmounts{}
	for sub, byPeriod := range w {
		periods := map[string]wallet.MetricAmounts{}
		for start, byKey := range byPeriod {
			amounts := wallet.MetricAmounts{}
			for key, cents := range byKey {
				name, target, _ := strings.Cut(strings.TrimPrefix(key, "m"), "/")
				i, err := strconv.Atoi(name)
				if err != nil {
					panic(err)
				}
				amounts[wallet.MetricAmountKey(metrics[i], target)] = cents
			}
			periods[start.Format(time.RFC3339)] = amounts
		}
		out[subs[sub]] = periods
	}
	return out
}

func TestSplitUsage(t *testing.T) {
	type wspec struct {
		balance int64
		cur     money.Currency
		code    string
	}
	// Wallet B (consumed first) and Wallet A of lago's spec.
	two := []wspec{{balance: 50}, {balance: 150}}
	charge := func(metric int, amount int64) splitFee { return splitFee{metric: metric, amount: amount} }
	f := periodFactory.from
	cases := []struct {
		name    string
		wallets []wspec
		fees    []splitFee
		want    []wantSplit
	}{
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:61
		{
			name: "usage overflows the first wallet", wallets: two, fees: []splitFee{charge(0, 80)},
			want: []wantSplit{{0: {f: {"m0": 50}}}, {0: {f: {"m0": 30}}}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:72
		{
			name: "usage exceeds every balance", wallets: two, fees: []splitFee{charge(0, 300)},
			want: []wantSplit{{0: {f: {"m0": 50}}}, {0: {f: {"m0": 150}}}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:98
		{
			name: "taxed usage", wallets: two, fees: []splitFee{{metric: 0, amount: 100, taxes: 20}},
			want: []wantSplit{{0: {f: {"m0": 42}}}, {0: {f: {"m0": 58}}}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:113
		{
			name: "a wallet absorbs nothing", wallets: two, fees: []splitFee{charge(0, 30)},
			want: []wantSplit{{0: {f: {"m0": 30}}}, {}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:121
		{
			name: "subscription fee on a draft invoice", wallets: two,
			fees: []splitFee{charge(0, 30), {kind: draftFee, typ: core.FeeTypeSubscription, metric: -1, amount: 40}},
			want: []wantSplit{{0: {f: {"m0": 10}}}, {0: {f: {"m0": 20}}}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:136
		{
			name: "coupon leaves a fraction of a cent", wallets: two,
			fees: []splitFee{{kind: draftFee, metric: 0, amount: 30, coupons: "0.4"}},
			want: []wantSplit{{0: {f: {"m0": 30}}}, {}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:148
		{
			name: "several metrics each carry half a cent", wallets: two,
			fees: []splitFee{{kind: draftFee, metric: 0, amount: 21, coupons: "0.5"}, {kind: draftFee, metric: 1, amount: 11, coupons: "0.5"}},
			want: []wantSplit{{0: {f: {"m0": 21, "m1": 10}}}, {}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:168
		{
			name: "another metric of the period is over-billed", wallets: two,
			fees: []splitFee{charge(0, 100), charge(1, 50), {kind: progressiveFee, metric: 1, amount: 300}},
			want: []wantSplit{{0: {f: {"m0": 50}}}, {0: {f: {"m0": 50}}}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:181
		{
			name: "two subscriptions share the metric", wallets: two,
			fees: []splitFee{charge(0, 60), {metric: 0, sub: 1, amount: 30}},
			want: []wantSplit{{0: {f: {"m0": 33}}, 1: {f: {"m0": 17}}}, {0: {f: {"m0": 27}}, 1: {f: {"m0": 13}}}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:199
		{
			name:    "subscriptions in two currencies share the metric",
			wallets: []wspec{{balance: 50}, {balance: 150}, {balance: 500, cur: usd}},
			fees:    []splitFee{charge(0, 80), {metric: 0, sub: 1, amount: 70, cur: usd}},
			want:    []wantSplit{{0: {f: {"m0": 50}}}, {0: {f: {"m0": 30}}}, {1: {f: {"m0": 70}}}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:220
		{
			name: "subscriptions sharing the metric are taxed differently", wallets: []wspec{{balance: 150}},
			fees: []splitFee{charge(0, 100), {metric: 0, sub: 1, amount: 100, taxes: 100}},
			want: []wantSplit{{0: {f: {"m0": 50}}, 1: {f: {"m0": 50}}}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:238
		{
			name: "last period's draft in its grace period", wallets: []wspec{{balance: 100}, {balance: 1000}},
			fees: []splitFee{
				{kind: draftFee, metric: 0, amount: 100, period: periodSep},
				{metric: 0, amount: 50, period: periodOct},
			},
			want: []wantSplit{{0: {periodSep.from: {"m0": 100}}}, {0: {periodOct.from: {"m0": 50}}}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:258
		{
			name: "last period's draft and this period's usage on different metrics", wallets: []wspec{{balance: 100}, {balance: 1000}},
			fees: []splitFee{
				{kind: draftFee, metric: 1, amount: 80, period: periodSep},
				{metric: 0, amount: 120, period: periodOct},
			},
			want: []wantSplit{
				{0: {periodSep.from: {"m1": 80}, periodOct.from: {"m0": 20}}},
				{0: {periodOct.from: {"m0": 100}}},
			},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:282
		{
			name: "this period over-billed while last period's draft is pending", wallets: []wspec{{balance: 1000}},
			fees: []splitFee{
				{kind: draftFee, metric: 0, amount: 100, period: periodSep},
				{metric: 1, amount: 10, period: periodOct},
				{kind: progressiveFee, metric: 1, amount: 60, period: periodOct},
			},
			want: []wantSplit{{0: {periodSep.from: {"m0": 100}}}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:306
		{
			name: "subscriptions on different intervals billed at different dates", wallets: []wspec{{balance: 100}},
			fees: []splitFee{
				{metric: 1, sub: 1, amount: 500, period: periodYear},
				{metric: 0, amount: 30, period: periodOct},
			},
			want: []wantSplit{{0: {periodOct.from: {"m0": 30}}, 1: {periodYear.from: {"m1": 70}}}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:330
		{
			name: "subscriptions billed on the same invoice started at different dates", wallets: []wspec{{balance: 100}},
			fees: []splitFee{
				{metric: 0, amount: 100, period: periodOct},
				{metric: 0, sub: 1, amount: 100, period: periodOct15},
			},
			want: []wantSplit{{0: {periodOct.from: {"m0": 50}}, 1: {periodOct15.from: {"m0": 50}}}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:353
		{
			name: "the fee targets a wallet", wallets: []wspec{{balance: 50}, {balance: 150, code: "wallet-a"}},
			fees: []splitFee{{metric: 0, amount: 80, target: "wallet-a"}},
			want: []wantSplit{{}, {0: {f: {"m0/wallet-a": 80}}}},
		},
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:370
		{
			name: "the targeted wallet also covers untargeted usage", wallets: []wspec{{balance: 150, code: "wallet-a"}},
			fees: []splitFee{{metric: 0, amount: 80, target: "wallet-a"}, charge(0, 30)},
			want: []wantSplit{{0: {f: {"m0/wallet-a": 80, "m0": 30}}}},
		},
	}
	ids := core.UUIDv7Generator{}
	metrics := []core.BillableMetricID{core.NewID[core.BillableMetricID](ids), core.NewID[core.BillableMetricID](ids)}
	subs := []core.SubscriptionID{core.NewID[core.SubscriptionID](ids), core.NewID[core.SubscriptionID](ids)}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := make([]*wallet.Wallet, len(tc.wallets))
			for i, spec := range tc.wallets {
				ws[i] = &wallet.Wallet{ID: core.NewID[core.WalletID](ids), BalanceAmount: spec.balance, Currency: cmp.Or(spec.cur, eur)}
				if spec.code != "" {
					ws[i].Code = &spec.code
				}
			}
			var fees []wallets.UsageFee
			for _, f := range tc.fees {
				fees = append(fees, f.usageFee(metrics, subs))
			}
			got := wallets.SplitUsage(ws, fees)
			for i := range ws {
				if want := tc.want[i].amounts(metrics, subs); !reflect.DeepEqual(got[i], want) {
					t.Errorf("wallet %d: got = %v, want = %v", i, got[i], want)
				}
			}
		})
	}
}

// fakeStreamer is a [wallets.Streamer] that streams nothing but reports
// whether the organization streams.
type fakeStreamer struct{ streams bool }

func (fakeStreamer) WalletsRefreshed(context.Context, port.Repos, core.OrganizationID, core.CustomerID, wallets.StreamTargets, wallets.ComputedUsage) (func(context.Context), error) {
	return nil, nil
}

func (f fakeStreamer) Streams(context.Context, port.Repos, core.OrganizationID) (wallets.StreamTargets, bool, error) {
	return nil, f.streams, nil
}

func TestRefreshKeepsSplit(t *testing.T) {
	cases := []struct {
		name     string
		streamer wallets.Streamer
		want     []wantSplit
	}{
		// source: spec/services/customers/refresh_wallets_service_spec.rb:98
		{name: "without a streamer", want: []wantSplit{{}, {}}},
		// source: spec/services/customers/refresh_wallets_service_spec.rb:102
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:51
		{name: "the organization streams nothing", streamer: fakeStreamer{}, want: []wantSplit{{}, {}}},
		// source: spec/services/customers/refresh_wallets_service_spec.rb:113
		// source: spec/services/wallets/balance/allocate_ongoing_usage_by_wallets_service_spec.rb:84
		{
			name: "the organization streams usage", streamer: fakeStreamer{streams: true},
			want: []wantSplit{{0: {periodFactory.from: {"m0": 50}}}, {0: {periodFactory.from: {"m0": 30}}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, s := setup(t, t0)
			c := h.Customer()
			metrics := []core.BillableMetricID{core.NewID[core.BillableMetricID](h.IDs)}
			subs := []core.SubscriptionID{core.NewID[core.SubscriptionID](h.IDs)}
			ws := make([]*wallet.Wallet, 2)
			for i, balance := range []int64{50, 150} {
				ws[i] = h.Wallet(c, "0", func(w *wallet.Wallet) {
					w.BalanceAmount, w.OngoingBalanceAmount = balance, balance
					w.CreditsBalance = money.New(balance, -2)
					w.Priority, w.Currency = i+1, eur
					// A split left from an earlier refresh is replaced.
					w.OngoingBillableMetricAmounts = wallet.OngoingBillableMetricAmounts{subs[0]: {"": {"stale": 1}}}
				})
			}
			// The first wallet's threshold rule lets its ongoing balance
			// absorb all the usage; billing still cascades past it.
			addRule(h, ws[0], thresholdRule)
			s = s.WithUsage(fakeUsage{c.ID: {splitFee{metric: 0, amount: 80}.usageFee(metrics, subs)}})
			if tc.streamer != nil {
				s = s.WithStreamer(tc.streamer)
			}
			if _, err := s.RefreshOngoingBalances(h.Ctx, h.OrgID(), c.ID); err != nil {
				t.Fatal(err)
			}
			for i, w := range ws {
				got := h.ReloadWallet(w.ID)
				if want := []int64{80, 0}[i]; got.OngoingUsageBalanceAmount != want {
					t.Errorf("wallet %d usage: got = %d, want = %d", i, got.OngoingUsageBalanceAmount, want)
				}
				if want := tc.want[i].amounts(metrics, subs); len(got.OngoingBillableMetricAmounts) != len(want) ||
					(len(want) > 0 && !reflect.DeepEqual(got.OngoingBillableMetricAmounts, want)) {
					t.Errorf("wallet %d split: got = %v, want = %v", i, got.OngoingBillableMetricAmounts, want)
				}
			}
		})
	}
}
