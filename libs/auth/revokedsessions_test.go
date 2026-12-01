package auth

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
)

// mapCache is a [port.Cache] in a map, honoring the TTL against a clock.
type mapCache struct {
	clock *testClock
	mu    sync.Mutex
	m     map[string]time.Time
}

func (c *mapCache) Get(_ context.Context, key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, ok := c.m[key]
	if !ok || !c.clock.Now().Before(t) {
		return nil, false
	}
	return []byte{1}, true
}

func (c *mapCache) Set(_ context.Context, key string, _ []byte, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ttl > 0 {
		c.m[key] = c.clock.Now().Add(ttl)
	}
}

func (c *mapCache) Delete(_ context.Context, keys ...string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, k := range keys {
		delete(c.m, k)
	}
	return nil
}

func TestRevokedSessions(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC)}
	cache := &mapCache{clock: clock, m: map[string]time.Time{}}
	a, b := NewRevokedSessions(clock, cache), NewRevokedSessions(clock, cache)
	alone := NewRevokedSessions(clock, nil)
	ids := core.UUIDv7Generator{}
	s1, s2 := core.NewID[core.SessionID](ids), core.NewID[core.SessionID](ids)
	ctx := t.Context()
	if err := a.Revoke(ctx, clock.Now().Add(time.Minute), s1); err != nil {
		t.Fatal(err)
	}
	if err := alone.Revoke(ctx, clock.Now().Add(time.Minute), s1); err != nil {
		t.Fatal(err)
	}
	if err := a.Revoke(ctx, clock.Now(), s2); err != nil {
		t.Fatal(err)
	}
	check := func(when string, want map[string]bool) {
		t.Helper()
		for name, got := range map[string]bool{
			"a s1": a.Revoked(ctx, s1), "b s1": b.Revoked(ctx, s1), "alone s1": alone.Revoked(ctx, s1),
			"a s2": a.Revoked(ctx, s2), "b s2": b.Revoked(ctx, s2),
		} {
			if got != want[name] {
				t.Errorf("%s: Revoked(%s) got = %v, want = %v", when, name, got, want[name])
			}
		}
	}
	check("now", map[string]bool{"a s1": true, "b s1": true, "alone s1": true})
	clock.Advance(time.Minute)
	check("after until", map[string]bool{})
}
