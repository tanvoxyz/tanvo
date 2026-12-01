// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package router

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/valkey-io/valkey-go"
	"golang.org/x/time/rate"
)

// Limiter takes a token from an organization's bucket.
type Limiter interface {
	// Allow takes a token from the bucket of key, refilled at perSecond
	// up to burst. When none is left it returns false and how long until
	// one is.
	Allow(ctx context.Context, key string, perSecond float64, burst int) (ok bool, retryAfter time.Duration, err error)
}

// LocalLimiter keeps the buckets in the process: each router replica
// limits on its own, for a single replica or when no Valkey is configured.
type LocalLimiter struct {
	mu      sync.Mutex
	buckets map[string]*rate.Limiter
	now     func() time.Time
}

// NewLocalLimiter returns an empty [LocalLimiter].
func NewLocalLimiter() *LocalLimiter {
	return &LocalLimiter{buckets: map[string]*rate.Limiter{}, now: time.Now}
}

// Allow implements [Limiter].
func (l *LocalLimiter) Allow(_ context.Context, key string, perSecond float64, burst int) (bool, time.Duration, error) {
	l.mu.Lock()
	b, ok := l.buckets[key]
	if !ok {
		b = rate.NewLimiter(rate.Limit(perSecond), burst)
		l.buckets[key] = b
	} else if b.Limit() != rate.Limit(perSecond) || b.Burst() != burst {
		b.SetLimit(rate.Limit(perSecond))
		b.SetBurst(burst)
	}
	l.mu.Unlock()
	now := l.now()
	r := b.ReserveN(now, 1)
	if d := r.DelayFrom(now); d > 0 {
		r.CancelAt(now)
		return false, d, nil
	}
	return true, 0, nil
}

// tokenBucket is the token bucket script: KEYS[1] is the bucket, ARGV the
// rate a second and the burst. It returns whether a token was taken and,
// when not, the milliseconds until one is. It reads the server's clock, so
// the router replicas need not agree on theirs.
var tokenBucket = valkey.NewLuaScript(`
local rate = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])
local t = redis.call('TIME')
local now = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
local b = redis.call('HMGET', KEYS[1], 'tokens', 'at')
local tokens = tonumber(b[1])
local at = tonumber(b[2])
if tokens == nil or at == nil then
  tokens = burst
  at = now
end
tokens = math.min(burst, tokens + math.max(0, now - at) * rate / 1000)
local ok = 0
local wait = 0
if tokens >= 1 then
  tokens = tokens - 1
  ok = 1
else
  wait = math.ceil((1 - tokens) * 1000 / rate)
end
redis.call('HSET', KEYS[1], 'tokens', tostring(tokens), 'at', tostring(now))
redis.call('PEXPIRE', KEYS[1], math.ceil(burst * 1000 / rate) + 1000)
return {ok, wait}
`)

// ValkeyLimiter keeps the buckets in the region's Valkey, shared by the
// router replicas (cloud §5.4).
type ValkeyLimiter struct {
	client valkey.Client
	prefix string
}

// NewValkeyLimiter returns a limiter over client, whose keys start with
// prefix.
func NewValkeyLimiter(client valkey.Client, prefix string) *ValkeyLimiter {
	return &ValkeyLimiter{client: client, prefix: prefix}
}

// Allow implements [Limiter].
func (l *ValkeyLimiter) Allow(ctx context.Context, key string, perSecond float64, burst int) (bool, time.Duration, error) {
	vals, err := tokenBucket.Exec(ctx, l.client, []string{l.prefix + key},
		[]string{strconv.FormatFloat(perSecond, 'g', -1, 64), strconv.Itoa(burst)}).ToArray()
	if err != nil {
		return false, 0, fmt.Errorf("router: rate limit: %w", err)
	}
	if len(vals) != 2 {
		return false, 0, fmt.Errorf("router: rate limit: %d values, want 2", len(vals))
	}
	ok, err := vals[0].AsInt64()
	if err != nil {
		return false, 0, fmt.Errorf("router: rate limit: %w", err)
	}
	wait, err := vals[1].AsInt64()
	if err != nil {
		return false, 0, fmt.Errorf("router: rate limit: %w", err)
	}
	return ok == 1, time.Duration(wait) * time.Millisecond, nil
}

// burstOf returns burst, or one second of perSecond when it is zero.
func burstOf(perSecond float64, burst int) int {
	if burst > 0 {
		return burst
	}
	return max(1, int(math.Ceil(perSecond)))
}
