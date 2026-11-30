package streaming_test

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/tanvoxyz/tanvo/libs/billing/streaming"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	sd "github.com/tanvoxyz/tanvo/libs/core/streaming"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/money"
)

var (
	firstWallet  = mustID[core.WalletID]("00000000-0000-4000-8000-000000000001")
	secondWallet = mustID[core.WalletID]("00000000-0000-4000-8000-000000000002")
	otherCharge  = mustID[core.ChargeID]("0190a000-0000-7000-8000-000000000005")
)

// entry is what the split tests compare of a charges_usage entry.
type entry struct {
	wallet string // "" for none
	units  string
	events int64
	amount int64
}

func entries(cs []streaming.ChargeUsage) []entry {
	out := make([]entry, 0, len(cs))
	for _, c := range cs {
		e := entry{units: c.Units, events: c.EventsCount, amount: c.AmountCents}
		if c.WalletID != nil {
			e.wallet = *c.WalletID
		}
		out = append(out, e)
	}
	return out
}

// usageOf returns the usage of the fees, of the fixture's period.
func usageOf(f *serializerFixture, fees ...*invoice.Fee) {
	var amount int64
	for _, fee := range fees {
		amount += fee.Amount
	}
	f.u.Fees, f.u.Amount, f.u.TotalAmount = fees, amount, amount
}

func TestSerializeWalletSplit(t *testing.T) {
	first, second := firstWallet.String(), secondWallet.String()
	cases := []struct {
		name string
		// amounts are by metric key, "m" standing for the fixture's metric.
		amounts map[string]map[core.WalletID]int64
		// setup changes the fixture's usage.
		setup func(f *serializerFixture)
		want  []entry
	}{
		// source: spec/serializers/event_destinations/customer_usage_serializer_spec.rb:37
		{name: "no wallet absorbed it", want: []entry{{"", "15.0", 6, 1500}}},
		// source: spec/serializers/event_destinations/customer_usage_serializer_spec.rb:60
		{
			name: "one wallet absorbed the whole charge", amounts: map[string]map[core.WalletID]int64{"m": {firstWallet: 1500}},
			want: []entry{{first, "15.0", 6, 1500}},
		},
		// source: spec/serializers/event_destinations/customer_usage_serializer_spec.rb:68
		{
			name: "two wallets share the charge", amounts: map[string]map[core.WalletID]int64{"m": {secondWallet: 600, firstWallet: 1050}},
			want: []entry{{first, "10.0", 4, 955}, {second, "5.0", 2, 545}},
		},
		// source: spec/serializers/event_destinations/customer_usage_serializer_spec.rb:79
		{
			name: "wallets absorbed only part of the charge", amounts: map[string]map[core.WalletID]int64{"m": {firstWallet: 1000}},
			want: []entry{{first, "10.0", 4, 1000}, {"", "5.0", 2, 500}},
		},
		// source: spec/serializers/event_destinations/customer_usage_serializer_spec.rb:114
		{
			name: "a wallet's share rounds to nothing", amounts: map[string]map[core.WalletID]int64{"m": {firstWallet: 1000, secondWallet: 1}},
			setup: func(f *serializerFixture) { usageOf(f, fee(f.charge, "1", 1, 100)) },
			want:  []entry{{first, "1.0", 1, 100}},
		},
		// source: spec/serializers/event_destinations/customer_usage_serializer_spec.rb:229
		{
			name: "units carry decimals", amounts: map[string]map[core.WalletID]int64{"m": {secondWallet: 600, firstWallet: 1050}},
			setup: func(f *serializerFixture) { usageOf(f, fee(f.charge, "10.25", 4, 1000), fee(f.charge, "5.5", 2, 500)) },
			want:  []entry{{first, "10.02", 4, 955}, {second, "5.73", 2, 545}},
		},
		// source: spec/serializers/event_destinations/customer_usage_serializer_spec.rb:252
		{
			name: "decimal units add up to a whole number", amounts: map[string]map[core.WalletID]int64{"m": {firstWallet: 750, secondWallet: 750}},
			setup: func(f *serializerFixture) { usageOf(f, fee(f.charge, "7.5", 1, 750), fee(f.charge, "7.5", 1, 750)) },
			want:  []entry{{first, "7.5", 1, 750}, {second, "7.5", 1, 750}},
		},
		// source: spec/serializers/event_destinations/customer_usage_serializer_spec.rb:189
		{
			name: "events targeted wallets",
			amounts: map[string]map[core.WalletID]int64{
				"m/wallet-x": {firstWallet: 100}, "m/wallet-y": {secondWallet: 700}, "m": {firstWallet: 50},
			},
			setup: func(f *serializerFixture) {
				info := f.charges[f.charge]
				info.AcceptsTargetWallet = true
				f.charges[f.charge] = info
				targeted := func(units string, events, amount int64, code string) *invoice.Fee {
					x := fee(f.charge, units, events, amount)
					x.GroupedBy = map[string]string{catalog.EventTargetWalletCode: code}
					return x
				}
				usageOf(f, targeted("10", 1, 100, "wallet-x"), targeted("90", 50, 700, "wallet-y"), fee(f.charge, "5", 5, 50))
			},
			want: []entry{{second, "90.0", 50, 700}, {first, "15.0", 6, 150}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSerializerFixture()
			if tc.setup != nil {
				tc.setup(f)
			}
			got := streaming.SerializeUsage(f.u, f.ws, f.charges, metricAmounts(f, tc.amounts))
			if diff := cmp.Diff(tc.want, entries(got.ChargesUsage), cmp.AllowUnexported(entry{})); diff != "" {
				t.Errorf("entries (-want +got):\n%s", diff)
			}
		})
	}
}

// metricAmounts returns the wallet amounts keyed by "m" for the fixture's
// metric.
func metricAmounts(f *serializerFixture, in map[string]map[core.WalletID]int64) streaming.WalletAmounts {
	if in == nil {
		return nil
	}
	m := f.charges[f.charge].MetricID.String()
	out := streaming.WalletAmounts{}
	for k, v := range in {
		out[m+k[1:]] = v
	}
	return out
}

// sharedMetric adds a second charge of the fixture's metric.
func sharedMetric(f *serializerFixture) {
	f.charges[otherCharge] = streaming.ChargeInfo{Code: "other_charge", MetricID: f.charges[f.charge].MetricID, MetricCode: "api_calls"}
}

// source: spec/serializers/event_destinations/customer_usage_serializer_spec.rb:90
func TestSerializeMoreWalletsThanUnits(t *testing.T) {
	f := newSerializerFixture()
	usageOf(f, fee(f.charge, "5", 5, 1500))
	amounts := map[string]map[core.WalletID]int64{"m": {}}
	for i := range 7 {
		amounts["m"][mustID[core.WalletID]("00000000-0000-4000-8000-00000000001"+string(rune('0'+i)))] = 300
	}
	got := streaming.SerializeUsage(f.u, f.ws, f.charges, metricAmounts(f, amounts))
	sum := money.Zero
	for _, c := range got.ChargesUsage {
		u := money.MustParse(c.Units)
		if u.Sign() < 0 {
			t.Errorf("units: got = %s, want >= 0", c.Units)
		}
		sum = sum.Add(u)
	}
	if sum.Cmp(money.MustParse("5")) != 0 {
		t.Errorf("units sum: got = %s, want = 5", sum)
	}
}

// source: spec/serializers/event_destinations/customer_usage_serializer_spec.rb:134
func TestSerializeChargesShareMetric(t *testing.T) {
	f := newSerializerFixture()
	sharedMetric(f)
	f.u.Fees = append(f.u.Fees, fee(otherCharge, "15.0", 6, 1500))
	got := streaming.SerializeUsage(f.u, f.ws, f.charges, metricAmounts(f, map[string]map[core.WalletID]int64{"m": {firstWallet: 1500}}))
	var wallet, total int64
	for _, c := range got.ChargesUsage {
		total += c.AmountCents
		if c.WalletID != nil && *c.WalletID == firstWallet.String() {
			wallet += c.AmountCents
		}
	}
	if wallet != 1500 || total != 3000 {
		t.Errorf("wallet, total: got = %d, %d, want = 1500, 3000", wallet, total)
	}
}

// source: spec/serializers/event_destinations/customer_usage_serializer_spec.rb:151
// source: spec/serializers/event_destinations/customer_usage_serializer_spec.rb:178
func TestSerializeSpreadsLeftovers(t *testing.T) {
	f := newSerializerFixture()
	sharedMetric(f)
	usageOf(f, fee(f.charge, "1", 1, 1), fee(otherCharge, "1", 1, 1))
	amounts := metricAmounts(f, map[string]map[core.WalletID]int64{"m": {firstWallet: 1, secondWallet: 1}})
	got := streaming.SerializeUsage(f.u, f.ws, f.charges, amounts)
	type totals struct {
		amount, events int64
		units          string
	}
	sums := map[string]*totals{}
	for _, c := range got.ChargesUsage {
		s := sums[*c.WalletID]
		if s == nil {
			s = &totals{units: "0"}
			sums[*c.WalletID] = s
		}
		s.amount += c.AmountCents
		s.events += c.EventsCount
		s.units = money.MustParse(s.units).Add(money.MustParse(c.Units)).String()
	}
	for _, w := range []core.WalletID{firstWallet, secondWallet} {
		if s := sums[w.String()]; s == nil || s.amount != 1 || s.events != 1 || money.MustParse(s.units).Cmp(money.MustParse("1")) != 0 {
			t.Errorf("wallet %s: got = %+v, want = 1 cent, 1 event, 1 unit", w, s)
		}
	}
	// The same usage with its fees in the other order is the same record.
	slices.Reverse(f.u.Fees)
	if diff := cmp.Diff(got.ChargesUsage, streaming.SerializeUsage(f.u, f.ws, f.charges, amounts).ChargesUsage); diff != "" {
		t.Errorf("reversed fees (-want +got):\n%s", diff)
	}
}

func TestNewWalletAmounts(t *testing.T) {
	sub := mustID[core.SubscriptionID]("0190a000-0000-7000-8000-000000000020")
	other := mustID[core.SubscriptionID]("0190a000-0000-7000-8000-000000000021")
	metric := "0190a000-0000-7000-8000-000000000003"
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	walletWith := func(id core.WalletID, amounts wallet.OngoingBillableMetricAmounts) *wallet.Wallet {
		return &wallet.Wallet{ID: id, OngoingBillableMetricAmounts: amounts}
	}
	current := wallet.OngoingBillableMetricAmounts{sub: {"2026-10-01T00:00:00Z": {metric: 300}}}
	cases := []struct {
		name   string
		ws     []*wallet.Wallet
		from   time.Time
		billed map[string]map[core.WalletID]int64
		want   streaming.WalletAmounts
	}{
		// source: spec/services/event_destinations/wallet_amounts_service_spec.rb:24
		{
			name: "what each active wallet absorbs now", ws: []*wallet.Wallet{walletWith(firstWallet, current)},
			want: streaming.WalletAmounts{metric: {firstWallet: 300}},
		},
		// source: spec/services/event_destinations/wallet_amounts_service_spec.rb:28
		// source: spec/services/event_destinations/wallet_amounts_service_spec.rb:36
		{
			name: "plus what was billed, terminated wallets included", ws: []*wallet.Wallet{walletWith(firstWallet, current)},
			billed: map[string]map[core.WalletID]int64{metric: {firstWallet: 200, secondWallet: 100}},
			want:   streaming.WalletAmounts{metric: {firstWallet: 500, secondWallet: 100}},
		},
		// source: spec/services/event_destinations/wallet_amounts_service_spec.rb:46
		{
			name: "only this subscription's share",
			ws: []*wallet.Wallet{walletWith(firstWallet, wallet.OngoingBillableMetricAmounts{
				sub: current[sub], other: {"2026-10-01T00:00:00Z": {metric: 999}},
			})},
			want: streaming.WalletAmounts{metric: {firstWallet: 300}},
		},
		// source: spec/services/event_destinations/wallet_amounts_service_spec.rb:60
		{
			name: "last period's draft is out of the current period",
			ws: []*wallet.Wallet{walletWith(firstWallet, wallet.OngoingBillableMetricAmounts{
				sub: {"2026-09-01T00:00:00Z": {metric: 100}, "2026-10-01T00:00:00Z": {metric: 300}, "": {metric: 50}},
			})},
			want: streaming.WalletAmounts{metric: {firstWallet: 300}},
		},
		// source: spec/services/event_destinations/wallet_amounts_service_spec.rb:71
		{
			name: "last period's draft is in a window starting before it",
			ws: []*wallet.Wallet{walletWith(firstWallet, wallet.OngoingBillableMetricAmounts{
				sub: {"2026-09-01T00:00:00Z": {metric: 100}, "2026-10-01T00:00:00Z": {metric: 300}},
			})},
			from: time.Date(2026, 9, 1, 0, 0, 0, 500, time.UTC),
			want: streaming.WalletAmounts{metric: {firstWallet: 400}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			at := from
			if !tc.from.IsZero() {
				at = tc.from
			}
			got := streaming.NewWalletAmounts(sub, tc.ws, at, tc.billed)
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("amounts (-want +got):\n%s", diff)
			}
		})
	}
}

// source: spec/services/event_destinations/customer_usage/refreshed_service_spec.rb:93
// source: spec/services/event_destinations/customer_full_usage/refreshed_service_spec.rb:77
// source: spec/services/event_destinations/customer_full_usage/refreshed_service_spec.rb:102
func TestDeliverSplitsUsagePerWallet(t *testing.T) {
	for _, typ := range []sd.EventType{sd.EventCustomerUsageRefreshed, sd.EventCustomerFullUsageRefreshed} {
		t.Run(typ.String(), func(t *testing.T) {
			f := newFixture(t)
			f.destination()
			period := f.Now().UTC().Format(time.RFC3339)
			// The first wallet paid an earlier invoice; the second absorbs
			// the ongoing usage.
			payer := f.eurWallet(1, 1000, "10")
			ongoing := f.eurWallet(2, 5000, "50")
			f.Do(func(ctx context.Context, r port.Repos) error {
				ongoing.OngoingBillableMetricAmounts = wallet.OngoingBillableMetricAmounts{f.sub.ID: {period: {f.metric.ID.String(): 100}}}
				return r.Wallets.Update(ctx, ongoing)
			})
			past := f.StoredInvoice(f.cust, func(i *invoice.Invoice) { i.Status = invoice.StatusFinalized })
			from := f.Now().AddDate(0, -5, 0)
			f.LinkSubscription(past, f.sub, invoice.InvoicingReasonSubscriptionPeriodic, from, from.AddDate(0, 1, 0))
			f.Do(func(ctx context.Context, r port.Repos) error {
				return r.WalletTransactions.Create(ctx, &wallet.Transaction{
					ID: core.NewID[core.WalletTransactionID](f.IDs), OrganizationID: f.OrgID(), WalletID: payer.ID,
					TransactionType: wallet.TransactionTypeOutbound, TransactionStatus: wallet.TransactionStatusInvoiced,
					Status: wallet.SettlementStatusSettled, Source: wallet.TransactionSourceManual, Currency: payer.Currency,
					Amount: 100, CreditAmount: money.MustParse("1"), Priority: 50, InvoiceID: past.ID,
					BillableMetricAmounts: wallet.BillableMetricAmounts{f.sub.ID: {f.metric.ID.String(): 100}},
					CreatedAt:             f.Now(), UpdatedAt: f.Now(),
				})
			})
			f.events(f.sub, 1, f.Now().AddDate(0, -4, 0))
			f.events(f.sub, 1, f.Now().Add(-time.Hour))
			f.deliver(typ, nil)
			got := f.producer.records()
			if len(got) != 1 {
				t.Fatalf("records: got = %d, want = 1", len(got))
			}
			wallets := map[string]int64{}
			for _, c := range got[0].env.CustomerUsage.ChargesUsage {
				id := "none"
				if c.WalletID != nil {
					id = *c.WalletID
				}
				wallets[id] += c.AmountCents
			}
			// The current period holds one event, all on the ongoing wallet;
			// the lifetime holds both, the earlier one on the payer.
			want := map[string]int64{ongoing.ID.String(): 100}
			if typ == sd.EventCustomerFullUsageRefreshed {
				want[payer.ID.String()] = 100
			}
			if !maps.Equal(wallets, want) {
				t.Errorf("amounts by wallet: got = %v, want = %v", wallets, want)
			}
		})
	}
}
