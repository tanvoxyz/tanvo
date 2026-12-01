package memstore

import (
	"context"
	"sync"

	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// Claims is a [port.GlobalClaims] in memory, which several stores may
// share as cells share Tanvo Cloud's control plane. Claims are not
// transactional: a rolled-back transaction keeps them, as the port
// allows.
type Claims struct {
	mu   sync.Mutex
	held map[port.ClaimKind]map[string]string
}

var _ port.GlobalClaims = (*Claims)(nil)

// NewClaims returns an empty claim registry.
func NewClaims() *Claims { return &Claims{held: map[port.ClaimKind]map[string]string{}} }

// Hold records key of kind as held by owner, as another cell would.
func (c *Claims) Hold(kind port.ClaimKind, key, owner string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.put(port.GlobalClaim{Kind: kind, Key: key, Owner: owner})
}

// Owner returns the owner of key of kind, "" when free.
func (c *Claims) Owner(kind port.ClaimKind, key string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.held[kind][key]
}

func (c *Claims) put(g port.GlobalClaim) {
	if c.held[g.Kind] == nil {
		c.held[g.Kind] = map[string]string{}
	}
	c.held[g.Kind][g.Key] = g.Owner
}

// Claim implements [port.GlobalClaims].
func (c *Claims) Claim(_ context.Context, claims ...port.GlobalClaim) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, g := range claims {
		if o, ok := c.held[g.Kind][g.Key]; ok && o != g.Owner {
			return port.ClaimConflict(g)
		}
	}
	for _, g := range claims {
		c.put(g)
	}
	return nil
}

// Release implements [port.GlobalClaims].
func (c *Claims) Release(_ context.Context, claims ...port.GlobalClaim) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, g := range claims {
		if c.held[g.Kind][g.Key] == g.Owner {
			delete(c.held[g.Kind], g.Key)
		}
	}
	return nil
}
