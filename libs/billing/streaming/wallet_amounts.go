package streaming

import (
	"context"
	"fmt"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/core/wallet"
)

// NewWalletAmounts returns what each wallet absorbed of the usage of
// subscription sub since from: what the latest refresh of the active
// wallets ws allocates to it now, for the billing periods starting at or
// after from (to the second), plus what billing charged to the wallets,
// billed, on the invoices of that window (lago EventDestinations::
// WalletAmountsService). The previous period's draft, still in the ongoing
// amounts during its grace period, thus counts in the lifetime window, not
// in the current period's.
//
// source: app/services/event_destinations/wallet_amounts_service.rb:18-31,61-68
func NewWalletAmounts(sub core.SubscriptionID, ws []*wallet.Wallet, from time.Time, billed map[string]map[core.WalletID]int64) WalletAmounts {
	out := WalletAmounts{}
	add := func(key string, w core.WalletID, cents int64) {
		if out[key] == nil {
			out[key] = map[core.WalletID]int64{}
		}
		out[key][w] += cents
	}
	start := from.UTC().Truncate(time.Second)
	for _, w := range ws {
		for period, byKey := range w.OngoingBillableMetricAmounts[sub] {
			t, err := time.Parse(time.RFC3339, period)
			if err != nil || t.Before(start) {
				continue
			}
			for key, cents := range byKey {
				add(key, w.ID, cents)
			}
		}
	}
	for key, byWallet := range billed {
		for w, cents := range byWallet {
			add(key, w, cents)
		}
	}
	return out
}

// walletAmounts returns [NewWalletAmounts] for sub since from, reading
// what billing charged to the customer's wallets.
func walletAmounts(ctx context.Context, r port.Repos, sub *subscription.Subscription, ws []*wallet.Wallet, from time.Time) (WalletAmounts, error) {
	billed, err := r.WalletTransactions.BilledMetricAmounts(ctx, sub.OrganizationID, sub.CustomerID, sub.ID, from)
	if err != nil {
		return nil, fmt.Errorf("billed wallet amounts of subscription %s: %w", sub.ID, err)
	}
	return NewWalletAmounts(sub.ID, ws, from, billed), nil
}
