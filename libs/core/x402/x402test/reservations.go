package x402test

import (
	"context"
	"maps"
	"sync"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// Reservations is an in-memory [x402.Reservations]; while Err is set,
// every call fails with it. Its zero value is ready to use.
type Reservations struct {
	mu       sync.Mutex
	reserved map[core.WalletID]int64
	claims   map[core.CustomerID]int
	next     int
	// Err, when set, is the error of every call.
	Err error
}

var _ x402.Reservations = (*Reservations)(nil)

// Set sets the reservations of wallet w.
func (r *Reservations) Set(w core.WalletID, cents int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reserved == nil {
		r.reserved = map[core.WalletID]int64{}
	}
	r.reserved[w] = cents
}

// Reserved returns the reservations of every wallet that has a counter.
func (r *Reservations) Reserved() map[core.WalletID]int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return maps.Clone(r.reserved)
}

// Claimed reports whether a refresh of customer c holds its claim.
func (r *Reservations) Claimed(c core.CustomerID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.claims[c]
	return ok
}

// Hold makes another refresh hold the claim of customer c.
func (r *Reservations) Hold(c core.CustomerID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.claim(c)
}

// Reserve implements [x402.Reservations].
func (r *Reservations) Reserve(_ context.Context, _ core.CustomerID, w core.WalletID, cents int64) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return 0, r.Err
	}
	if r.reserved == nil {
		r.reserved = map[core.WalletID]int64{}
	}
	r.reserved[w] += cents
	return r.reserved[w], nil
}

// Release implements [x402.Reservations].
func (r *Reservations) Release(ctx context.Context, c core.CustomerID, w core.WalletID, cents int64) error {
	_, err := r.Reserve(ctx, c, w, -cents)
	return err
}

// Capture implements [x402.Reservations].
func (r *Reservations) Capture(_ context.Context, _ core.CustomerID, w core.WalletID) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return 0, r.Err
	}
	return r.reserved[w], nil
}

// ClaimRefresh implements [x402.Reservations].
func (r *Reservations) ClaimRefresh(_ context.Context, c core.CustomerID) (x402.RefreshClaim, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	if _, ok := r.claims[c]; ok {
		return nil, nil
	}
	return &claim{r: r, c: c, token: r.claim(c)}, nil
}

// claim records a claim of customer c and returns its token.
func (r *Reservations) claim(c core.CustomerID) int {
	if r.claims == nil {
		r.claims = map[core.CustomerID]int{}
	}
	r.next++
	r.claims[c] = r.next
	return r.next
}

// claim is a refresh claim of [Reservations].
type claim struct {
	r     *Reservations
	c     core.CustomerID
	token int
}

func (c *claim) Release(_ context.Context, captured map[core.WalletID]int64) error {
	c.r.mu.Lock()
	defer c.r.mu.Unlock()
	if c.r.Err != nil {
		return c.r.Err
	}
	if c.r.claims[c.c] != c.token {
		return nil
	}
	if c.r.reserved == nil {
		c.r.reserved = map[core.WalletID]int64{}
	}
	for w, n := range captured {
		c.r.reserved[w] -= n
	}
	delete(c.r.claims, c.c)
	return nil
}

func (c *claim) Drop(ctx context.Context) error { return c.Release(ctx, nil) }
