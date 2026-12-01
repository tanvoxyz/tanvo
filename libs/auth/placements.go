package auth

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// DefaultPlacementTTL is how long [Placements] keeps a placement: a change
// of lifecycle or epoch reaches every process within it, which a move's
// cut-over waits for (cloud §7.4).
const DefaultPlacementTTL = 2 * time.Second

// Placements reads the placements of organizations for the request and
// job paths, keeping each in memory for a short TTL, so that enforcing
// the lifecycle costs no query per request (a Tanvo addition, cloud §7.2).
type Placements struct {
	tx    port.Transactor
	clock core.Clock
	ttl   time.Duration

	mu    sync.Mutex
	cache map[core.OrganizationID]cachedPlacement
}

type cachedPlacement struct {
	p       organization.Placement
	expires time.Time
}

// NewPlacements returns the reader of placements over tx; a ttl of 0 is
// [DefaultPlacementTTL].
func NewPlacements(tx port.Transactor, clock core.Clock, ttl time.Duration) *Placements {
	if ttl <= 0 {
		ttl = DefaultPlacementTTL
	}
	return &Placements{tx: tx, clock: clock, ttl: ttl, cache: map[core.OrganizationID]cachedPlacement{}}
}

// Get returns the placement of org, or core.ErrNotFound for an unknown
// organization.
func (p *Placements) Get(ctx context.Context, org core.OrganizationID) (organization.Placement, error) {
	now := p.clock.Now()
	p.mu.Lock()
	c, ok := p.cache[org]
	p.mu.Unlock()
	if ok && now.Before(c.expires) {
		return c.p, nil
	}
	var o *organization.Organization
	err := p.tx.InTx(port.ReadOnly(ctx), func(ctx context.Context, r port.Repos) error {
		var err error
		o, err = r.Organizations.Get(ctx, org)
		return err
	})
	if errors.Is(err, core.ErrNotFound) {
		return organization.Placement{}, err
	}
	if err != nil {
		return organization.Placement{}, fmt.Errorf("read organization placement: %w", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	// Expired entries are dropped as they are replaced; organizations that
	// stop calling are swept when the map grows past what it served.
	if len(p.cache) > 1<<16 {
		for k, v := range p.cache {
			if !now.Before(v.expires) {
				delete(p.cache, k)
			}
		}
	}
	p.cache[org] = cachedPlacement{p: o.Placement, expires: now.Add(p.ttl)}
	return o.Placement, nil
}

// Forget drops the kept placement of org, so that this process reads the
// change it has just made.
func (p *Placements) Forget(org core.OrganizationID) {
	p.mu.Lock()
	delete(p.cache, org)
	p.mu.Unlock()
}
