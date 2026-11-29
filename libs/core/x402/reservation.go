package x402

import (
	"context"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
)

const (
	// ReservationTTL is how long a wallet's reservations outlive its last
	// change.
	//
	// source: app/services/x402/reservation_counter.rb:5
	ReservationTTL = time.Hour
	// RefreshClaimTTL is how long a refresh claim outlives the refresh
	// that dropped it unreleased.
	//
	// source: app/services/x402/refresh_claim.rb:5
	RefreshClaimTTL = 5 * time.Minute
	// MaxEstimatedCallCostCents is the largest estimated call cost a gate
	// check accepts, so that a reservation stays exact in every client.
	//
	// source: app/services/x402/gate_checks/check_service.rb:7
	MaxEstimatedCallCostCents = 1<<53 - 1
)

// Reservations counts, per x402 wallet, the cents of the calls gate checks
// let through since the wallet's ongoing balance was last refreshed, so
// that concurrent calls cannot spend the same balance; a wallet refresh,
// whose usage counts those calls, hands the reservations it read off
// under a [RefreshClaim]. An error is an unavailable counter: the gate
// check then falls back on its headroom of calls.
//
// source: app/services/x402/reservation_counter.rb, app/services/x402/refresh_claim.rb
type Reservations interface {
	// Reserve adds cents to the reservations of wallet w of customer c and
	// returns their new total.
	Reserve(ctx context.Context, c core.CustomerID, w core.WalletID, cents int64) (int64, error)
	// Release subtracts cents from the reservations of wallet w.
	Release(ctx context.Context, c core.CustomerID, w core.WalletID, cents int64) error
	// Capture returns the reservations of wallet w; zero when none.
	Capture(ctx context.Context, c core.CustomerID, w core.WalletID) (int64, error)
	// ClaimRefresh claims the wallet refresh of customer c; nil without an
	// error when another refresh holds the claim.
	ClaimRefresh(ctx context.Context, c core.CustomerID) (RefreshClaim, error)
}

// RefreshClaim is a wallet refresh's claim on the reservations of its
// customer's wallets.
type RefreshClaim interface {
	// Release subtracts the captured reservations of each wallet, which the
	// refreshed ongoing balances now count, and frees the claim, in one
	// step; a claim that expired or passed to another refresh releases
	// nothing.
	Release(ctx context.Context, captured map[core.WalletID]int64) error
	// Drop frees the claim without releasing anything.
	Drop(ctx context.Context) error
}
