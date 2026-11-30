package wallet

import (
	"github.com/tanvoxyz/tanvo/libs/core"
)

// MetricAmounts is what a wallet paid or covers for charge usage,
// excluding taxes, in minor units, keyed by [MetricAmountKey].
type MetricAmounts map[string]int64

// BillableMetricAmounts is what an outbound transaction paid for charge
// usage per subscription (lago wallet_transactions.billable_metric_amounts:
// {subscription_id: {metric_key: cents}}). It is nil on transactions that
// record none: inbound ones, voids, and those created before it was kept.
type BillableMetricAmounts map[core.SubscriptionID]MetricAmounts

// OngoingBillableMetricAmounts is what a wallet's ongoing usage covers per
// subscription, then per start of the subscription's billing period (an
// RFC 3339 instant in UTC; "" for fees without a period), then per
// [MetricAmountKey] (lago wallets.ongoing_billable_metric_amounts). The
// period is kept because the previous period's draft invoices are still
// covered during their grace period. It is empty unless the organization
// streams usage.
type OngoingBillableMetricAmounts map[core.SubscriptionID]map[string]MetricAmounts

// MetricAmountKey is the key of the per-metric amounts: the billable
// metric, and the targeted wallet code apart, so that usage whose events
// targeted a wallet is attributed to that wallet ("metric_id" or
// "metric_id/target_wallet_code").
//
// source: app/models/wallet_transaction.rb:97-105 (billable_metric_amount_key)
func MetricAmountKey(metric core.BillableMetricID, targetWalletCode string) string {
	if targetWalletCode == "" {
		return metric.String()
	}
	return metric.String() + "/" + targetWalletCode
}
