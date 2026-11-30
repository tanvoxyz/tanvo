package auth

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
)

// failingAttempts is a counter store that is down.
type failingAttempts struct{}

func (failingAttempts) Incr(context.Context, string, time.Duration) (int64, error) {
	return 0, errors.New("down")
}

func (failingAttempts) Delete(context.Context, ...string) error { return errors.New("down") }

func newTestThrottle() (*Throttle, *testClock) {
	clock := &testClock{t: time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC)}
	return NewThrottle(NewMemoryAttempts(clock, 0), slog.New(slog.DiscardHandler)), clock
}

func hits(t *Throttle, n int, rule AttemptRule, ids ...string) []bool {
	out := make([]bool, n)
	for i := range out {
		out[i] = t.Hit(context.Background(), rule, ids...)
	}
	return out
}

func TestThrottleHit(t *testing.T) {
	tests := []struct {
		name   string
		source string
		run    func(th *Throttle, clock *testClock) []bool
		want   []bool
	}{
		{
			name:   "over the limit",
			source: "spec/services/auth/attempts_throttle_spec.rb:11",
			run: func(th *Throttle, _ *testClock) []bool {
				return hits(th, 4, RulePasswordResetPerEmail, "user@example.com")
			},
			want: []bool{false, false, false, true},
		},
		{
			name:   "case-insensitive",
			source: "spec/services/auth/attempts_throttle_spec.rb:17",
			run: func(th *Throttle, _ *testClock) []bool {
				hits(th, 3, RulePasswordResetPerEmail, "User@Example.com ")
				return hits(th, 1, RulePasswordResetPerEmail, "user@example.com")
			},
			want: []bool{true},
		},
		{
			name:   "spelling variants",
			source: "spec/services/auth/attempts_throttle_spec.rb:23",
			run: func(th *Throttle, _ *testClock) []bool {
				for _, v := range []string{"jane\u2013doe@example.com", "jane-d\u200Boe@example.com", "\uFEFFjane\u2212doe@example.com"} {
					th.Hit(context.Background(), RulePasswordResetPerEmail, v)
				}
				return hits(th, 1, RulePasswordResetPerEmail, "jane-doe@example.com")
			},
			want: []bool{true},
		},
		{
			name:   "rules and identifiers apart",
			source: "spec/services/auth/attempts_throttle_spec.rb:33",
			run: func(th *Throttle, _ *testClock) []bool {
				hits(th, 3, RulePasswordResetPerEmail, "user@example.com")
				return append(hits(th, 1, RulePasswordResetPerEmail, "other@example.com"),
					hits(th, 1, RuleLoginPerEmail, "user@example.com")...)
			},
			want: []bool{false, false},
		},
		{
			name:   "new window after the period",
			source: "spec/services/auth/attempts_throttle_spec.rb:40",
			run: func(th *Throttle, clock *testClock) []bool {
				hits(th, 3, RulePasswordResetPerEmail, "user@example.com")
				clock.Advance(61 * time.Minute)
				return hits(th, 1, RulePasswordResetPerEmail, "user@example.com")
			},
			want: []bool{false},
		},
		{
			name:   "blank identifier",
			source: "spec/services/auth/attempts_throttle_spec.rb:48",
			run: func(th *Throttle, _ *testClock) []bool {
				return hits(th, 5, RulePasswordResetPerEmail, "")
			},
			want: []bool{false, false, false, false, false},
		},
		{
			name:   "email and address pair",
			source: "spec/services/auth/attempts_throttle_spec.rb:52",
			run: func(th *Throttle, _ *testClock) []bool {
				hits(th, 10, RuleLoginPerEmailAndIP, "User@Example.com", "203.0.113.10")
				return append(hits(th, 1, RuleLoginPerEmailAndIP, "user@example.com", "203.0.113.11"),
					hits(th, 1, RuleLoginPerEmailAndIP, "user@example.com", "203.0.113.10")...)
			},
			want: []bool{false, true},
		},
		{
			name:   "pair with a blank part",
			source: "spec/services/auth/attempts_throttle_spec.rb:59",
			run: func(th *Throttle, _ *testClock) []bool {
				return hits(th, 11, RuleLoginPerEmailAndIP, "user@example.com", "")[10:]
			},
			want: []bool{false},
		},
		{
			name:   "reset clears the counter",
			source: "spec/services/auth/attempts_throttle_spec.rb:85",
			run: func(th *Throttle, _ *testClock) []bool {
				hits(th, 10, RuleLoginPerEmail, "user@example.com")
				th.Reset(context.Background(), RuleLoginPerEmail, "user@example.com")
				return hits(th, 1, RuleLoginPerEmail, "user@example.com")
			},
			want: []bool{false},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Log("source: " + tt.source)
			th, clock := newTestThrottle()
			if got := tt.run(th, clock); !slices.Equal(got, tt.want) {
				t.Errorf("hits got = %v, want = %v", got, tt.want)
			}
		})
	}
}

func TestThrottleFailsOpen(t *testing.T) {
	t.Log("source: spec/services/auth/attempts_throttle_spec.rb:70")
	th := NewThrottle(failingAttempts{}, slog.New(slog.DiscardHandler))
	if got := hits(th, 5, RulePasswordResetPerEmail, "user@example.com"); slices.Contains(got, true) {
		t.Errorf("hits got = %v, want = all false", got)
	}
	th.Reset(context.Background(), RuleLoginPerEmail, "user@example.com")
	var nilThrottle *Throttle
	if nilThrottle.Hit(context.Background(), RuleLoginPerIP, "203.0.113.10") {
		t.Errorf("nil throttle Hit got = true, want = false")
	}
}

func TestAttemptKey(t *testing.T) {
	t.Log("source: spec/services/auth/attempts_throttle_spec.rb:64")
	_, key := attemptKey(RuleLoginPerIP, []string{"user@example.com"})
	if strings.Contains(key, "user@example.com") {
		t.Errorf("key got = %q, want = no identifier in clear", key)
	}
	defer func() {
		if recover() == nil {
			t.Errorf("attemptKey with one identifier for a pair: got = no panic, want = panic")
		}
	}()
	attemptKey(RuleLoginPerEmailAndIP, []string{"user@example.com"})
}

func TestMemoryAttemptsBounded(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC)}
	m := NewMemoryAttempts(clock, 2)
	ctx := context.Background()
	for _, k := range []string{"a", "b"} {
		if _, err := m.Incr(ctx, k, time.Minute); err != nil {
			t.Fatal(err)
		}
		clock.Advance(time.Second)
	}
	if _, err := m.Incr(ctx, "c", time.Minute); err != nil {
		t.Fatal(err)
	}
	if got := len(m.counters); got != 2 {
		t.Errorf("counters got = %d, want = 2", got)
	}
	if _, ok := m.counters["a"]; ok {
		t.Errorf("oldest counter got = kept, want = evicted")
	}
}
