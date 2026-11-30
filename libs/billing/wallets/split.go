package wallets

import (
	"cmp"
	"slices"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// SplitUsage returns what each wallet of ws, ordered for application,
// covers of the charge usage of fees, per subscription, start of its
// billing period and [wallet.MetricAmountKey], excluding taxes, in minor
// units (lago Wallets::Balance::AllocateOngoingUsageByWalletsService
// with_billable_metric_amounts).
//
// It is what billing will take from each wallet, period by period. The
// fees' exact amounts are netted per fee type, metric, target wallet code
// and currency, then per billing period (known by its end, when it is
// billed) and subscription. The positive nets are covered with every fee
// of an older period first, then the largest amounts, ties broken by fee
// key. A wallet gives up to its real balance, past wallets with a
// threshold rule: the ongoing balance lets a wallet go negative, billing
// never does. A key whose net is not positive takes nothing from the
// others, since billing gives its excess back as a credit note. What a
// wallet covers of a key in a period is split between the subscriptions
// by their positive nets and made tax-exclusive with each one's subtotal
// and taxes in that period, then rounded on the wallet's running total so
// that the parts never exceed what it covers. A wallet that covers no
// charge usage gets an empty split.
//
// source: app/services/wallets/balance/allocate_ongoing_usage_by_wallets_service.rb:65-196
func SplitUsage(ws []*wallet.Wallet, fees []UsageFee) []wallet.OngoingBillableMetricAmounts {
	sp := newUsageSplit(fees)
	accs := make([]splitAcc, len(ws))
	covered := make([]money.Decimal, len(ws))
	for _, b := range sp.buckets() {
		uncovered := b.amount
		for i, w := range ws {
			if uncovered.Sign() <= 0 {
				break
			}
			if !paysUsage(w, b.key) {
				continue
			}
			take := money.Min(uncovered, money.NewFromInt(w.BalanceAmount).Sub(covered[i]))
			if take.Sign() <= 0 {
				continue
			}
			covered[i] = covered[i].Add(take)
			uncovered = uncovered.Sub(take)
			if b.key.feeType == core.FeeTypeCharge {
				sp.record(&accs[i], b, take)
			}
		}
	}
	out := make([]wallet.OngoingBillableMetricAmounts, len(ws))
	for i := range accs {
		out[i] = accs[i].rounded()
	}
	return out
}

// periodNets are the signed nets of a fee key in a billing period, per
// subscription in the order the fees named them.
type periodNets struct {
	subs []core.SubscriptionID
	net  map[core.SubscriptionID]money.Decimal
}

// shareKey is a subscription's fees for a fee key in one billing period.
type shareKey struct {
	key    usageKey
	sub    core.SubscriptionID
	period string
}

// share is the subtotal and taxes of a [shareKey].
type share struct {
	subTotal, taxes money.Decimal
}

// usageSplit is the netted usage the per-metric split reads.
type usageSplit struct {
	keys   []usageKey // in the order the fees named them
	nets   map[usageKey]map[string]*periodNets
	starts map[[2]string]string // (period, subscription) → its period start
	shares map[shareKey]*share
}

// splitBucket is a fee key in a billing period with a positive net.
type splitBucket struct {
	period string
	key    usageKey
	amount money.Decimal
}

func newUsageSplit(fees []UsageFee) *usageSplit {
	sp := &usageSplit{
		nets:   map[usageKey]map[string]*periodNets{},
		starts: map[[2]string]string{},
		shares: map[shareKey]*share{},
	}
	for _, f := range fees {
		k := usageKey{f.FeeType, f.BillableMetricID, f.TargetWalletCode, f.Currency.Code()}
		period := periodInstant(f.ChargesTo)
		byPeriod, ok := sp.nets[k]
		if !ok {
			byPeriod = map[string]*periodNets{}
			sp.nets[k] = byPeriod
			sp.keys = append(sp.keys, k)
		}
		pn, ok := byPeriod[period]
		if !ok {
			pn = &periodNets{net: map[core.SubscriptionID]money.Decimal{}}
			byPeriod[period] = pn
		}
		if _, ok := pn.net[f.SubscriptionID]; !ok {
			pn.subs = append(pn.subs, f.SubscriptionID)
		}
		pn.net[f.SubscriptionID] = pn.net[f.SubscriptionID].Add(f.Exact)
		if ps := [2]string{period, f.SubscriptionID.String()}; !hasKey(sp.starts, ps) {
			sp.starts[ps] = periodInstant(f.ChargesFrom)
		}
		if f.Share {
			sk := shareKey{k, f.SubscriptionID, period}
			s, ok := sp.shares[sk]
			if !ok {
				s = &share{}
				sp.shares[sk] = s
			}
			s.subTotal = s.subTotal.Add(f.SubTotal)
			s.taxes = s.taxes.Add(money.NewFromInt(f.Taxes))
		}
	}
	return sp
}

func hasKey[K comparable, V any](m map[K]V, k K) bool {
	_, ok := m[k]
	return ok
}

// periodInstant is how the split names a period bound: RFC 3339 in UTC to
// the second, "" when unset (lago iso8601 of nil).
func periodInstant(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Truncate(time.Second).Format(time.RFC3339)
}

// buckets returns the positive nets per billing period and fee key in
// coverage order: periods in billing order, then the largest amount, then
// the fee key.
func (sp *usageSplit) buckets() []splitBucket {
	var out []splitBucket
	for _, k := range sp.keys {
		for period, pn := range sp.nets[k] {
			var sum money.Decimal
			for _, sub := range pn.subs {
				sum = sum.Add(pn.net[sub])
			}
			if sum.Sign() > 0 {
				out = append(out, splitBucket{period, k, sum})
			}
		}
	}
	slices.SortFunc(out, func(a, b splitBucket) int {
		return cmp.Or(cmp.Compare(a.period, b.period), b.amount.Cmp(a.amount), a.key.compareStrings(b.key))
	})
	return out
}

// compareStrings orders fee keys as lago's fee_key.map(&:to_s) does: by
// fee type, metric, target wallet code and currency as strings, an unset
// metric as "".
func (k usageKey) compareStrings(o usageKey) int {
	str := func(m core.BillableMetricID) string {
		if m.IsZero() {
			return ""
		}
		return m.String()
	}
	return cmp.Or(cmp.Compare(k.feeType, o.feeType), cmp.Compare(str(k.metric), str(o.metric)),
		cmp.Compare(k.targetWallet, o.targetWallet), cmp.Compare(k.currency, o.currency))
}

// record adds to acc what a wallet covers, take, of bucket b, split
// between the subscriptions with a positive net by their nets, each
// tax-exclusive.
//
// source: app/services/wallets/balance/allocate_ongoing_usage_by_wallets_service.rb:129-141
func (sp *usageSplit) record(acc *splitAcc, b splitBucket, take money.Decimal) {
	pn := sp.nets[b.key][b.period]
	var total money.Decimal
	for _, sub := range pn.subs {
		if n := pn.net[sub]; n.Sign() > 0 {
			total = total.Add(n)
		}
	}
	key := wallet.MetricAmountKey(b.key.metric, b.key.targetWallet)
	for _, sub := range pn.subs {
		n := pn.net[sub]
		if n.Sign() <= 0 {
			continue
		}
		part := take.Mul(n).Div(total)
		// A share whose taxes cancel its subtotal out has no ratio: lago
		// fails on it, the part is then kept as it is.
		if s := sp.shares[shareKey{b.key, sub, b.period}]; s != nil && !s.taxes.IsZero() && !s.subTotal.Add(s.taxes).IsZero() {
			part = part.Mul(s.subTotal).Div(s.subTotal.Add(s.taxes))
		}
		acc.add(sub, sp.starts[[2]string{b.period, sub.String()}], key, part)
	}
}

// splitAcc accumulates a wallet's split in the order the parts were first
// recorded: per subscription, period start and metric key.
type splitAcc struct {
	subs  []core.SubscriptionID
	bySub map[core.SubscriptionID]*periodAcc
}

type periodAcc struct {
	periods  []string
	byPeriod map[string]*metricAcc
}

type metricAcc struct {
	keys   []string
	amount map[string]money.Decimal
}

func (a *splitAcc) add(sub core.SubscriptionID, start, key string, amount money.Decimal) {
	if a.bySub == nil {
		a.bySub = map[core.SubscriptionID]*periodAcc{}
	}
	p, ok := a.bySub[sub]
	if !ok {
		p = &periodAcc{byPeriod: map[string]*metricAcc{}}
		a.bySub[sub] = p
		a.subs = append(a.subs, sub)
	}
	m, ok := p.byPeriod[start]
	if !ok {
		m = &metricAcc{amount: map[string]money.Decimal{}}
		p.byPeriod[start] = m
		p.periods = append(p.periods, start)
	}
	if _, ok := m.amount[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.amount[key] = m.amount[key].Add(amount)
}

// rounded returns the split in whole minor units, rounded half up on the
// running total in the order the parts were recorded, so that they never
// add up to more than the wallet covers.
//
// source: app/services/wallets/balance/allocate_ongoing_usage_by_wallets_service.rb:154-167
func (a *splitAcc) rounded() wallet.OngoingBillableMetricAmounts {
	out := wallet.OngoingBillableMetricAmounts{}
	var running money.Decimal
	for _, sub := range a.subs {
		p := a.bySub[sub]
		byPeriod := make(map[string]wallet.MetricAmounts, len(p.periods))
		for _, start := range p.periods {
			m := p.byPeriod[start]
			amounts := make(wallet.MetricAmounts, len(m.keys))
			for _, key := range m.keys {
				next := running.Add(m.amount[key])
				amounts[key] = kernel.RoundCents(next) - kernel.RoundCents(running)
				running = next
			}
			byPeriod[start] = amounts
		}
		out[sub] = byPeriod
	}
	return out
}
