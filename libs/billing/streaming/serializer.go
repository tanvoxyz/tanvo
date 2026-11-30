package streaming

import (
	"cmp"
	"maps"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/usage"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// ObjectType is the object_type of the usage-refreshed records.
//
// source: app/services/event_destinations/customer_usage/refreshed_service.rb:9
const ObjectType = "customer_usage"

// Envelope is one record written to a stream.
//
// source: app/services/event_destinations/customer_usage/refreshed_service.rb:99-110
type Envelope struct {
	// EventID is a fresh UUIDv7.
	EventID string `json:"event_id"`
	// EventType is the streamed event type.
	EventType string `json:"event_type"`
	// ObjectType is [ObjectType].
	ObjectType string `json:"object_type"`
	// OrganizationID is the customer's organization.
	OrganizationID string `json:"organization_id"`
	// CustomerExternalID is the customer's external ID.
	CustomerExternalID string `json:"customer_external_id"`
	// SubscriptionExternalID is the subscription's external ID.
	SubscriptionExternalID string `json:"subscription_external_id"`
	// Version is the instant of the delivery in UTC with microseconds,
	// the same for every record of one delivery.
	Version string `json:"version"`
	// CustomerUsage is the usage of the subscription.
	CustomerUsage CustomerUsage `json:"customer_usage"`
}

// CustomerUsage is the usage of one subscription in a record: its
// pre-tax amounts, the ongoing usage of the customer's wallets and the
// charges with usage.
//
// source: app/serializers/event_destinations/customer_usage_serializer.rb
type CustomerUsage struct {
	// FromDatetime is the start of the usage period.
	FromDatetime string `json:"from_datetime"`
	// ToDatetime is the end, exclusive (domain §2.3), of the usage
	// period.
	ToDatetime string `json:"to_datetime"`
	// IssuingDate is the date the period will be invoiced.
	IssuingDate string `json:"issuing_date"`
	// Currency is the plan currency.
	Currency string `json:"currency"`
	// AmountCents is the sum of the fees before taxes.
	AmountCents int64 `json:"amount_cents"`
	// Wallets are the customer's active wallets in application order;
	// empty, never absent, without any.
	Wallets []WalletUsage `json:"wallets"`
	// ChargesUsage are the charges with usage, one per charge and
	// wallet that absorbed some of it.
	ChargesUsage []ChargeUsage `json:"charges_usage"`
}

// WalletUsage is the ongoing usage a refresh allocated to a wallet.
type WalletUsage struct {
	// LagoID is the wallet's ID.
	LagoID string `json:"lago_id"`
	// Credits is the ongoing usage in credits.
	Credits string `json:"credits"`
	// AmountCents is the ongoing usage in minor units.
	AmountCents int64 `json:"amount_cents"`
	// AmountCurrency is the wallet currency.
	AmountCurrency string `json:"amount_currency"`
}

// ChargeUsage is the part of the usage of one charge a wallet absorbed.
type ChargeUsage struct {
	// Units is the wallet's part of the summed units.
	Units string `json:"units"`
	// EventsCount is the wallet's part of the summed event count.
	EventsCount int64 `json:"events_count"`
	// AmountCents is the wallet's part of the summed amount before taxes.
	AmountCents int64 `json:"amount_cents"`
	// AmountCurrency is the currency of the charge's first fee.
	AmountCurrency string `json:"amount_currency"`
	// Charge names the charge.
	Charge Ref `json:"charge"`
	// BillableMetric names the charge's metric.
	BillableMetric Ref `json:"billable_metric"`
	// WalletID is the wallet, null for the usage no wallet absorbed.
	WalletID *string `json:"wallet_id"`
}

// Ref names an object by ID and code.
type Ref struct {
	// LagoID is the object's ID.
	LagoID string `json:"lago_id"`
	// Code is the object's code.
	Code string `json:"code"`
}

// ChargeInfo is what a record names of a charge.
type ChargeInfo struct {
	// Code is the charge code.
	Code string
	// MetricID is the charge's billable metric.
	MetricID core.BillableMetricID
	// MetricCode is the metric code.
	MetricCode string
	// AcceptsTargetWallet keeps the usage of events that targeted a wallet
	// apart, attributed to that wallet.
	AcceptsTargetWallet bool
}

// WalletAmounts are what each wallet absorbed of a subscription's usage,
// per [wallet.MetricAmountKey] (lago EventDestinations::
// WalletAmountsService#amounts).
type WalletAmounts map[string]map[core.WalletID]int64

// SerializeUsage returns the record body of the usage u, the customer's
// wallets ws, the charges of u's fees and what each wallet absorbed of the
// usage (amounts, nil for none).
//
// The fees without usage (Fee#non_zero?) are left out, as the daily usages
// trim them. The others give one entry per charge and wallet, charges in
// ID order so that rounding lands on the same wallets on every record. A
// charge's usage is split per metric key (the metric, the usage of events
// that targeted a wallet apart) in proportion to what each wallet absorbed
// for the key, weighed against the key's amount across all the charges of
// the metric; what no wallet absorbed, and the whole key when none did,
// goes to no wallet. Units, events and amounts are each split by largest
// remainder, so the entries add up exactly to the charge totals, with a
// ledger per key carrying who was shorted so far, so that the leftovers do
// not keep going to the same wallet. Entries with nothing in them are
// dropped; the others come by wallet, no wallet last, larger amounts
// first, then by wallet ID.
//
// source: app/serializers/event_destinations/customer_usage_serializer.rb:5-162
func SerializeUsage(u *usage.Usage, ws []*wallet.Wallet, charges map[core.ChargeID]ChargeInfo, amounts WalletAmounts) CustomerUsage {
	out := CustomerUsage{
		FromDatetime: u.From.UTC().Format(time.RFC3339),
		ToDatetime:   u.To.UTC().Format(time.RFC3339),
		IssuingDate:  u.IssuingDate.String(),
		Currency:     u.Currency.Code(),
		AmountCents:  u.Amount,
		Wallets:      make([]WalletUsage, 0, len(ws)),
		ChargesUsage: []ChargeUsage{},
	}
	for _, w := range ws {
		out.Wallets = append(out.Wallets, WalletUsage{
			LagoID:         w.ID.String(),
			Credits:        RubyDecimal(w.CreditsOngoingUsageBalance),
			AmountCents:    w.OngoingUsageBalanceAmount,
			AmountCurrency: w.Currency.Code(),
		})
	}
	keyOf := func(f *invoice.Fee) string {
		info := charges[f.ChargeID]
		target := ""
		if info.AcceptsTargetWallet {
			target = f.GroupedBy[catalog.EventTargetWalletCode]
		}
		return wallet.MetricAmountKey(info.MetricID, target)
	}
	byCharge := map[core.ChargeID][]*invoice.Fee{}
	amountByKey := map[string]int64{}
	for _, f := range u.Fees {
		if !f.NonZero() {
			continue
		}
		byCharge[f.ChargeID] = append(byCharge[f.ChargeID], f)
		amountByKey[keyOf(f)] += f.Amount
	}
	ids := slices.SortedFunc(maps.Keys(byCharge), func(a, b core.ChargeID) int { return strings.Compare(a.String(), b.String()) })
	ledgers := map[ledgerKey]ledger{}
	ledgerOf := func(key, field string) ledger {
		k := ledgerKey{key, field}
		if ledgers[k] == nil {
			ledgers[k] = ledger{}
		}
		return ledgers[k]
	}
	for _, id := range ids {
		fees := byCharge[id]
		parts := map[core.WalletID]*walletPart{}
		var keys []string
		byKey := map[string][]*invoice.Fee{}
		for _, f := range fees {
			k := keyOf(f)
			if _, ok := byKey[k]; !ok {
				keys = append(keys, k)
			}
			byKey[k] = append(byKey[k], f)
		}
		for _, k := range keys {
			kf := byKey[k]
			weights := walletWeights(amounts[k], amountByKey[k])
			var events, amount int64
			for _, f := range kf {
				events += f.EventsCount
				amount += f.Amount
			}
			units := splitUnits(kf, weights, ledgerOf(k, "units"))
			eventParts := splitInteger(big.NewInt(events), weights, ledgerOf(k, "events_count"), big.NewInt(1))
			amountParts := splitInteger(big.NewInt(amount), weights, ledgerOf(k, "amount_cents"), big.NewInt(1))
			for i, w := range weights {
				p := parts[w.wallet]
				if p == nil {
					p = &walletPart{wallet: w.wallet}
					parts[w.wallet] = p
				}
				p.units = p.units.Add(units[i])
				p.events += eventParts[i].Int64()
				p.amount += amountParts[i].Int64()
			}
		}
		var entries []*walletPart
		for _, p := range parts {
			if !p.units.IsZero() || p.events != 0 || p.amount != 0 {
				entries = append(entries, p)
			}
		}
		slices.SortFunc(entries, func(a, b *walletPart) int {
			return cmp.Or(cmp.Compare(boolInt(a.wallet.IsZero()), boolInt(b.wallet.IsZero())),
				cmp.Compare(b.amount, a.amount), strings.Compare(walletString(a.wallet), walletString(b.wallet)))
		})
		info := charges[id]
		for _, p := range entries {
			cu := ChargeUsage{
				Units:          RubyDecimal(p.units),
				EventsCount:    p.events,
				AmountCents:    p.amount,
				AmountCurrency: fees[0].Currency.Code(),
				Charge:         Ref{LagoID: id.String(), Code: info.Code},
				BillableMetric: Ref{LagoID: info.MetricID.String(), Code: info.MetricCode},
			}
			if !p.wallet.IsZero() {
				w := p.wallet.String()
				cu.WalletID = &w
			}
			out.ChargesUsage = append(out.ChargesUsage, cu)
		}
	}
	return out
}

// walletPart is what a wallet absorbed of a charge; the zero wallet stands
// for no wallet.
type walletPart struct {
	wallet core.WalletID
	units  money.Decimal
	events int64
	amount int64
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// walletString is the wallet ID as lago's wallet_id.to_s: "" for none.
func walletString(w core.WalletID) string {
	if w.IsZero() {
		return ""
	}
	return w.String()
}

// weight is what a wallet (the zero wallet for none) absorbed of a metric
// key.
type weight struct {
	wallet core.WalletID
	cents  int64
}

// walletWeights returns the wallets that absorbed some of a metric key,
// largest first then by wallet ID, then no wallet for what none absorbed
// of the key's amount, or alone when none absorbed anything.
//
// source: app/serializers/event_destinations/customer_usage_serializer.rb:121-136
func walletWeights(absorbed map[core.WalletID]int64, amount int64) []weight {
	var out []weight
	var sum int64
	for id, cents := range absorbed {
		if cents > 0 {
			out = append(out, weight{id, cents})
			sum += cents
		}
	}
	slices.SortFunc(out, func(a, b weight) int {
		return cmp.Or(cmp.Compare(b.cents, a.cents), strings.Compare(a.wallet.String(), b.wallet.String()))
	})
	switch {
	case amount-sum > 0:
		out = append(out, weight{cents: amount - sum})
	case len(out) == 0:
		out = []weight{{cents: 1}}
	}
	return out
}

// ledgerKey is a metric key and a split field.
type ledgerKey struct{ key, field string }

// ledger is how much each wallet has been shorted so far on a metric key
// and field, in the field's unit.
type ledger map[core.WalletID]*big.Rat

// splitInteger splits total, in units of 1/factor, between the weights by
// largest remainder: each gets the floor of its exact share, and the
// leftovers go to whoever is owed most, its ledger included, then by order
// of the weights. It returns the parts in the order of the weights and
// updates the ledger.
//
// source: app/serializers/event_destinations/customer_usage_serializer.rb:138-152
func splitInteger(total *big.Int, weights []weight, l ledger, factor *big.Int) []*big.Int {
	sum := new(big.Int)
	for _, w := range weights {
		sum.Add(sum, big.NewInt(w.cents))
	}
	parts := make([]*big.Int, len(weights))
	owed := make([]*big.Rat, len(weights))
	left := new(big.Int).Set(total)
	for i, w := range weights {
		exact := new(big.Rat).SetFrac(new(big.Int).Mul(total, big.NewInt(w.cents)), sum)
		// Div is Euclidean: the floor for a positive denominator.
		parts[i] = new(big.Int).Div(exact.Num(), exact.Denom())
		left.Sub(left, parts[i])
		rem := new(big.Rat).Sub(exact, new(big.Rat).SetInt(parts[i]))
		owed[i] = new(big.Rat).Quo(rem, new(big.Rat).SetInt(factor))
		if prev := l[w.wallet]; prev != nil {
			owed[i].Add(owed[i], prev)
		}
	}
	order := make([]int, len(weights))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return owed[b].Cmp(owed[a]) })
	unit := new(big.Rat).SetFrac(big.NewInt(1), factor)
	recipient := make([]bool, len(weights))
	for _, i := range order[:min(int(left.Int64()), len(order))] {
		recipient[i] = true
		parts[i].Add(parts[i], big.NewInt(1))
	}
	for i, w := range weights {
		if recipient[i] {
			owed[i].Sub(owed[i], unit)
		}
		l[w.wallet] = owed[i]
	}
	return parts
}

// splitUnits splits the summed units of fees like [splitInteger], at the
// finest precision of the fees' units, so that no part goes negative and
// decimals adding up to a whole number are still split in decimals.
//
// source: app/serializers/event_destinations/customer_usage_serializer.rb:154-161
func splitUnits(fees []*invoice.Fee, weights []weight, l ledger) []money.Decimal {
	var (
		sum   money.Decimal
		scale int32
	)
	for _, f := range fees {
		sum = sum.Add(f.Units)
		scale = max(scale, -f.Units.Reduce().Exponent())
	}
	factor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
	total, ok := new(big.Int).SetString(sum.Mul(money.New(1, scale)).Truncate(0).StringFixed(0), 10)
	if !ok {
		total = new(big.Int)
	}
	parts := splitInteger(total, weights, l, factor)
	out := make([]money.Decimal, len(parts))
	for i, p := range parts {
		out[i] = money.MustParse(p.String() + "E-" + strconv.Itoa(int(scale)))
	}
	return out
}

// chargeIDs returns the charges of the fees of u that have usage.
func chargeIDs(u *usage.Usage) []core.ChargeID {
	var ids []core.ChargeID
	for _, f := range u.Fees {
		if f.NonZero() && !slices.Contains(ids, f.ChargeID) {
			ids = append(ids, f.ChargeID)
		}
	}
	return ids
}

// RubyDecimal formats d as the records have always carried decimals: plain
// notation without trailing zeros and with at least one fractional digit
// ("15.0", "0.5", "1.25").
func RubyDecimal(d money.Decimal) string {
	d = d.Reduce()
	if d.IsZero() {
		return "0.0"
	}
	s := d.String()
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}
