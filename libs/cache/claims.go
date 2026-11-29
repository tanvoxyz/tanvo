package cache

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/valkey-io/valkey-go"
)

// incrByScript adds ARGV[1] to KEYS[1] and makes it expire in ARGV[2]
// milliseconds, in one atomic step: every change of the counter re-arms
// its expiry.
const incrByScript = `local n = redis.call('INCRBY', KEYS[1], ARGV[1])
redis.call('PEXPIRE', KEYS[1], ARGV[2])
return n`

// claimReleaseScript releases the claim KEYS[1] while it holds the token
// ARGV[1]: it subtracts ARGV[i+2] from each counter KEYS[i+1], re-arms
// their expiry of ARGV[2] milliseconds and deletes the claim, in one
// atomic step; it returns 1, or 0 when the claim is no longer the token's.
const claimReleaseScript = `if redis.call('GET', KEYS[1]) ~= ARGV[1] then return 0 end
for i = 2, #KEYS do
  redis.call('DECRBY', KEYS[i], ARGV[i + 1])
  redis.call('PEXPIRE', KEYS[i], ARGV[2])
end
redis.call('DEL', KEYS[1])
return 1`

// IncrBy adds delta, which may be negative, to the counter key and returns
// its new value; the counter starts at zero and expires ttl (at least one
// millisecond) after its last change. A failure is an error, as with
// [Valkey.Incr], counted and logged as a counter failure.
func (v *Valkey) IncrBy(ctx context.Context, key string, delta int64, ttl time.Duration) (int64, error) {
	c := v.load()
	if c == nil {
		return 0, ErrNotConnected
	}
	ctx, cancel := context.WithTimeout(ctx, v.cfg.timeout)
	defer cancel()
	args := []string{strconv.FormatInt(delta, 10), strconv.FormatInt(max(ttl.Milliseconds(), 1), 10)}
	n, err := v.incrBy.Exec(ctx, c, []string{v.cfg.prefix + key}, args).AsInt64()
	if err != nil {
		v.fail(ctx, "counter", err)
		return 0, fmt.Errorf("cache: incrby: %w", err)
	}
	return n, nil
}

// Counter returns the value of the counter key, zero when it is missing.
// A failure is an error, counted and logged as a counter failure.
func (v *Valkey) Counter(ctx context.Context, key string) (int64, error) {
	c := v.load()
	if c == nil {
		return 0, ErrNotConnected
	}
	ctx, cancel := context.WithTimeout(ctx, v.cfg.timeout)
	defer cancel()
	n, err := c.Do(ctx, c.B().Get().Key(v.cfg.prefix+key).Build()).AsInt64()
	if valkey.IsValkeyNil(err) {
		return 0, nil
	}
	if err != nil {
		v.fail(ctx, "counter", err)
		return 0, fmt.Errorf("cache: get counter: %w", err)
	}
	return n, nil
}

// Claim stores token under key for ttl (at least one millisecond) unless
// the key exists, and reports whether it did: the claim is the token's
// until it expires or [Valkey.ReleaseClaim] releases it. A failure is an
// error, counted and logged as a claim failure.
func (v *Valkey) Claim(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	c := v.load()
	if c == nil {
		return false, ErrNotConnected
	}
	ctx, cancel := context.WithTimeout(ctx, v.cfg.timeout)
	defer cancel()
	ms := max(ttl.Milliseconds(), 1)
	err := c.Do(ctx, c.B().Set().Key(v.cfg.prefix+key).Value(token).Nx().PxMilliseconds(ms).Build()).Error()
	if valkey.IsValkeyNil(err) {
		return false, nil
	}
	if err != nil {
		v.fail(ctx, "claim", err)
		return false, fmt.Errorf("cache: claim: %w", err)
	}
	return true, nil
}

// ReleaseClaim releases the claim key while token holds it: it subtracts
// each amount of decrements from its counter, which then expires ttl
// after this change, and deletes the claim, in one atomic step. It
// reports whether token still held the claim; a claim that expired or
// passed to another token changes nothing. In a cluster, the claim and
// its counters must share a hash slot. A failure is an error, counted and
// logged as a claim failure.
func (v *Valkey) ReleaseClaim(ctx context.Context, key, token string, decrements map[string]int64, ttl time.Duration) (bool, error) {
	c := v.load()
	if c == nil {
		return false, ErrNotConnected
	}
	ctx, cancel := context.WithTimeout(ctx, v.cfg.timeout)
	defer cancel()
	keys := make([]string, 0, len(decrements)+1)
	args := make([]string, 0, len(decrements)+2)
	keys = append(keys, v.cfg.prefix+key)
	args = append(args, token, strconv.FormatInt(max(ttl.Milliseconds(), 1), 10))
	for k, n := range decrements {
		keys = append(keys, v.cfg.prefix+k)
		args = append(args, strconv.FormatInt(n, 10))
	}
	n, err := v.release.Exec(ctx, c, keys, args).AsInt64()
	if err != nil {
		v.fail(ctx, "claim", err)
		return false, fmt.Errorf("cache: release claim: %w", err)
	}
	return n == 1, nil
}
