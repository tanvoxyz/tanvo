package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/access"
)

// AttemptCounter keeps the counters of [Throttle]: one shared by every
// server process in production, so that a limit holds across them.
type AttemptCounter interface {
	// Incr adds one to the counter key and returns its new value; the
	// counter starts at zero and expires ttl after its first increment.
	Incr(ctx context.Context, key string, ttl time.Duration) (int64, error)
	// Delete removes the counters keys.
	Delete(ctx context.Context, keys ...string) error
}

// AttemptRule names a limit on the attempts of a public authentication
// RPC.
type AttemptRule string

// The limits of the public authentication RPCs (lago
// Auth::AttemptsThrottle::RULES).
const (
	// RuleLoginPerIP: 30 password sign-ins a minute per client address.
	RuleLoginPerIP AttemptRule = "login_per_ip"
	// RuleLoginPerEmailAndIP: 10 password sign-ins in 15 minutes per email
	// and client address, keyed on the pair so that requests from other
	// addresses cannot lock a user out.
	RuleLoginPerEmailAndIP AttemptRule = "login_per_email_and_ip"
	// RuleLoginPerEmail: 100 password sign-ins in 15 minutes per email,
	// against guessing spread over many addresses.
	RuleLoginPerEmail AttemptRule = "login_per_email"
	// RulePasswordResetPerIP: 10 reset requests an hour per client
	// address.
	RulePasswordResetPerIP AttemptRule = "password_reset_per_ip"
	// RulePasswordResetPerEmail: 3 reset requests an hour per email.
	RulePasswordResetPerEmail AttemptRule = "password_reset_per_email"
	// RuleCredentialsPerIP: 20 sign-ups, invite acceptances and password
	// resets in 10 minutes per client address.
	RuleCredentialsPerIP AttemptRule = "credentials_per_ip"
)

// attemptLimit is how many attempts a rule allows in each window, and
// what identifies the counter: "ip", "email" or both, in that order of
// the identifiers.
type attemptLimit struct {
	limit  int64
	period time.Duration
	kinds  []string
}

// attemptLimits are the limits of the rules.
//
// source: app/services/auth/attempts_throttle.rb:11-20
func attemptLimits(r AttemptRule) (attemptLimit, bool) {
	switch r {
	case RuleLoginPerIP:
		return attemptLimit{30, time.Minute, []string{"ip"}}, true
	case RuleLoginPerEmailAndIP:
		return attemptLimit{10, 15 * time.Minute, []string{"email", "ip"}}, true
	case RuleLoginPerEmail:
		return attemptLimit{100, 15 * time.Minute, []string{"email"}}, true
	case RulePasswordResetPerIP:
		return attemptLimit{10, time.Hour, []string{"ip"}}, true
	case RulePasswordResetPerEmail:
		return attemptLimit{3, time.Hour, []string{"email"}}, true
	case RuleCredentialsPerIP:
		return attemptLimit{20, 10 * time.Minute, []string{"ip"}}, true
	}
	return attemptLimit{}, false
}

// Throttle counts the attempts of the public authentication RPCs in fixed
// windows, to slow down credential stuffing, password guessing and reset
// abuse (lago Auth::AttemptsThrottle). Identifiers are hashed before they
// make a key, and emails are normalized as the user lookup does, so that
// spelling variants of an address share a counter. When the counter fails
// the attempt is let through: an outage of the store never locks users
// out.
type Throttle struct {
	c   AttemptCounter
	log *slog.Logger
}

// NewThrottle returns a throttle over c; a nil log uses slog.Default.
func NewThrottle(c AttemptCounter, log *slog.Logger) *Throttle {
	if log == nil {
		log = slog.Default()
	}
	return &Throttle{c: c, log: log}
}

// Hit records an attempt under rule and reports whether it goes over the
// limit. An attempt with a blank identifier is not counted. A nil
// throttle allows everything.
//
// source: app/services/auth/attempts_throttle.rb:39-46
func (t *Throttle) Hit(ctx context.Context, rule AttemptRule, ids ...string) bool {
	if t == nil || blank(ids) {
		return false
	}
	l, key := attemptKey(rule, ids)
	n, err := t.c.Incr(ctx, key, l.period)
	if err != nil {
		t.log.WarnContext(ctx, "count authentication attempt", "rule", string(rule), "error", err)
		return false
	}
	return n > l.limit
}

// Reset clears the counter of rule for ids, as a successful sign-in does
// for its email.
//
// source: app/services/auth/attempts_throttle.rb:48-52
func (t *Throttle) Reset(ctx context.Context, rule AttemptRule, ids ...string) {
	if t == nil || blank(ids) {
		return
	}
	_, key := attemptKey(rule, ids)
	if err := t.c.Delete(ctx, key); err != nil {
		t.log.WarnContext(ctx, "reset authentication attempts", "rule", string(rule), "error", err)
	}
}

func blank(ids []string) bool {
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			return true
		}
	}
	return false
}

// attemptKey returns the limit of rule and the key of its counter for
// ids. It panics on an unknown rule or a wrong number of identifiers,
// which are programming errors.
//
// source: app/services/auth/attempts_throttle.rb:54-67
func attemptKey(rule AttemptRule, ids []string) (attemptLimit, string) {
	l, ok := attemptLimits(rule)
	if !ok {
		panic(fmt.Sprintf("auth: unknown attempt rule %q", rule))
	}
	if len(ids) != len(l.kinds) {
		panic(fmt.Sprintf("auth: %s expects %s", rule, strings.Join(l.kinds, ", ")))
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		if l.kinds[i] == "email" {
			id = access.NormalizeEmail(id)
		}
		parts[i] = strings.ToLower(strings.TrimSpace(id))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return l, "auth_attempts:" + string(rule) + ":" + hex.EncodeToString(sum[:])
}

// MemoryAttempts counts attempts in the process, for an installation
// without a shared cache server: each process then has its own limits.
// It keeps at most a bounded number of counters, dropping the expired
// ones first and then the oldest.
type MemoryAttempts struct {
	clock core.Clock
	max   int

	mu       sync.Mutex
	counters map[string]*memoryAttempt
}

type memoryAttempt struct {
	n       int64
	expires time.Time
}

// NewMemoryAttempts returns in-process counters, at most maxEntries of
// them (10 000 when not positive).
func NewMemoryAttempts(clock core.Clock, maxEntries int) *MemoryAttempts {
	if maxEntries <= 0 {
		maxEntries = 10_000
	}
	return &MemoryAttempts{clock: clock, max: maxEntries, counters: map[string]*memoryAttempt{}}
}

// Incr implements [AttemptCounter].
func (m *MemoryAttempts) Incr(_ context.Context, key string, ttl time.Duration) (int64, error) {
	now := m.clock.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.counters[key]
	if !ok || !now.Before(c.expires) {
		if !ok && len(m.counters) >= m.max {
			m.evict(now)
		}
		c = &memoryAttempt{expires: now.Add(ttl)}
		m.counters[key] = c
	}
	c.n++
	return c.n, nil
}

// evict drops the expired counters, else the one expiring first.
func (m *MemoryAttempts) evict(now time.Time) {
	var (
		first    string
		firstExp time.Time
	)
	dropped := false
	for k, c := range m.counters {
		if !now.Before(c.expires) {
			delete(m.counters, k)
			dropped = true
			continue
		}
		if first == "" || c.expires.Before(firstExp) {
			first, firstExp = k, c.expires
		}
	}
	if !dropped && first != "" {
		delete(m.counters, first)
	}
}

// Delete implements [AttemptCounter].
func (m *MemoryAttempts) Delete(_ context.Context, keys ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range keys {
		delete(m.counters, k)
	}
	return nil
}
