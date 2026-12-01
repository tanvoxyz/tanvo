package auth

import (
	"context"
	"sync"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// RevokedSessions is the deny list of [port.RevokedSessions] in this
// process, shared with the other server processes through a cache when
// one is given (cloud §4.1). A revocation made in this process is always
// seen here; one made in another process is seen through the shared
// cache, or once the access tokens of the session expire
// ([DefaultAccessTokenTTL]) when there is none.
type RevokedSessions struct {
	clock  core.Clock
	shared port.Cache

	mu    sync.Mutex
	until map[core.SessionID]time.Time
}

var _ port.RevokedSessions = (*RevokedSessions)(nil)

// revokedKeyPrefix prefixes the keys of the shared cache.
const revokedKeyPrefix = "revoked_session:"

// NewRevokedSessions returns the deny list, shared through cache unless
// it is nil.
func NewRevokedSessions(clock core.Clock, cache port.Cache) *RevokedSessions {
	return &RevokedSessions{clock: clock, shared: cache, until: map[core.SessionID]time.Time{}}
}

// Revoke implements [port.RevokedSessions].
func (r *RevokedSessions) Revoke(ctx context.Context, until time.Time, ids ...core.SessionID) error {
	now := r.clock.Now()
	ttl := until.Sub(now)
	if ttl <= 0 || len(ids) == 0 {
		return nil
	}
	r.mu.Lock()
	for id, t := range r.until {
		if !now.Before(t) {
			delete(r.until, id)
		}
	}
	for _, id := range ids {
		if t, ok := r.until[id]; !ok || t.Before(until) {
			r.until[id] = until
		}
	}
	r.mu.Unlock()
	if r.shared != nil {
		for _, id := range ids {
			r.shared.Set(ctx, revokedKeyPrefix+id.String(), []byte{1}, ttl)
		}
	}
	return nil
}

// Revoked implements [port.RevokedSessions].
func (r *RevokedSessions) Revoked(ctx context.Context, id core.SessionID) bool {
	r.mu.Lock()
	t, ok := r.until[id]
	r.mu.Unlock()
	if ok && r.clock.Now().Before(t) {
		return true
	}
	if r.shared == nil {
		return false
	}
	_, ok = r.shared.Get(ctx, revokedKeyPrefix+id.String())
	return ok
}
