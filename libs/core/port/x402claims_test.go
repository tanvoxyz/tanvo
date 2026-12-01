package port_test

import (
	"context"
	"errors"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/memstore"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// settlementMap stores settlements in a map; the rest of the repository
// is not used.
type settlementMap struct {
	x402.SettlementRepository
	m map[core.X402SettlementID]x402.Settlement
}

func (s settlementMap) Create(_ context.Context, st *x402.Settlement) error {
	s.m[st.ID] = *st
	return nil
}

func (s settlementMap) Update(_ context.Context, st *x402.Settlement) error {
	s.m[st.ID] = *st
	return nil
}

func (s settlementMap) Get(_ context.Context, _ core.OrganizationID, id core.X402SettlementID) (*x402.Settlement, error) {
	st, ok := s.m[id]
	if !ok {
		return nil, core.NotFound("x402 settlement")
	}
	return &st, nil
}

func TestWithClaims(t *testing.T) {
	ctx := t.Context()
	ids := core.UUIDv7Generator{}
	t.Run("no claims leaves the repositories", func(t *testing.T) {
		inner := settlementMap{m: map[core.X402SettlementID]x402.Settlement{}}
		r := port.WithClaims(port.Repos{X402Settlements: inner})
		if _, ok := r.X402Settlements.(settlementMap); !ok || r.Claims == nil {
			t.Errorf("WithClaims() got = %T, %v, want = the repository and NoGlobalClaims", r.X402Settlements, r.Claims)
		}
	})

	org, other := core.NewID[core.OrganizationID](ids), core.NewID[core.OrganizationID](ids)
	hash := "0xabc"
	for _, tt := range []struct {
		name     string
		held     map[port.ClaimKind]string
		steps    []func(*x402.Settlement)
		wantRule string
		digest   string
		tx       string
	}{
		{name: "pending claims the digest", digest: org.String()},
		{
			name:   "settled claims the hash",
			steps:  []func(*x402.Settlement){func(s *x402.Settlement) { s.Status, s.TransactionHash = x402.SettlementStatusSettled, &hash }},
			digest: org.String(), tx: org.String(),
		},
		{
			name:  "failed releases the digest",
			steps: []func(*x402.Settlement){func(s *x402.Settlement) { s.Status = x402.SettlementStatusFailed }},
		},
		{name: "digest held elsewhere", held: map[port.ClaimKind]string{port.ClaimX402Payment: "d1"}, wantRule: x402.RulePaymentDigest, digest: other.String()},
		{
			name:     "hash held elsewhere",
			held:     map[port.ClaimKind]string{port.ClaimX402Transaction: "eip155:8453:" + hash},
			steps:    []func(*x402.Settlement){func(s *x402.Settlement) { s.Status, s.TransactionHash = x402.SettlementStatusSettled, &hash }},
			wantRule: x402.RuleTransactionHash, digest: org.String(), tx: other.String(),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			claims := memstore.NewClaims()
			for k, key := range tt.held {
				claims.Hold(k, key, other.String())
			}
			inner := settlementMap{m: map[core.X402SettlementID]x402.Settlement{}}
			r := port.WithClaims(port.Repos{Claims: claims, X402Settlements: inner})
			st := &x402.Settlement{
				ID: core.NewID[core.X402SettlementID](ids), OrganizationID: org, Status: x402.SettlementStatusPending,
				PaymentDigest: "d1", Network: "eip155:8453",
			}
			err := r.X402Settlements.Create(ctx, st)
			for _, step := range tt.steps {
				if err != nil {
					break
				}
				next := *st
				step(&next)
				err = r.X402Settlements.Update(ctx, &next)
			}
			var ce *x402.ConflictError
			if tt.wantRule != "" {
				if !errors.As(err, &ce) || ce.Rule != tt.wantRule {
					t.Fatalf("error got = %v, want = conflict on %s", err, tt.wantRule)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if got := claims.Owner(port.ClaimX402Payment, "d1"); got != tt.digest {
				t.Errorf("digest owner got = %q, want = %q", got, tt.digest)
			}
			if got := claims.Owner(port.ClaimX402Transaction, "eip155:8453:"+hash); got != tt.tx {
				t.Errorf("hash owner got = %q, want = %q", got, tt.tx)
			}
			if tt.wantRule == x402.RulePaymentDigest && len(inner.m) != 0 {
				t.Errorf("stored got = %d settlements, want = none", len(inner.m))
			}
		})
	}
}
