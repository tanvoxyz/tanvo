package x402pay_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// source: spec/jobs/clock/x402_sign_in_nonces_cleanup_job_spec.rb
func TestCleanSignInNonces(t *testing.T) {
	at := time.Date(2026, 11, 29, 1, 30, 0, 0, time.UTC)
	for _, c := range []struct {
		name    string
		created []time.Time // one nonce each
		want    int         // deleted
		kept    []int       // indexes of created still recorded
	}{
		{
			// source: spec/jobs/clock/x402_sign_in_nonces_cleanup_job_spec.rb:13-24
			name:    "with nonces on both sides of the retention period",
			created: []time.Time{at.Add(-x402.SignInNonceRetention - time.Second), at.Add(-x402.SignInNonceRetention)},
			want:    1, kept: []int{1},
		},
		{
			// source: spec/jobs/clock/x402_sign_in_nonces_cleanup_job_spec.rb:26-35
			name:    "with more expired nonces than one batch",
			created: repeat(at.Add(-48*time.Hour), x402.SignInNonceCleanupBatch+1),
			want:    x402.SignInNonceCleanupBatch + 1,
		},
		{name: "without nonces"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t, at)
			nonce := func(i int) *x402.SignInNonce {
				return &x402.SignInNonce{OrganizationID: e.h.OrgID(), AgentAddress: evmPayer, Nonce: fmt.Sprintf("nonce%05d", i), CreatedAt: c.created[i]}
			}
			e.h.Do(func(ctx context.Context, r port.Repos) error {
				for i := range c.created {
					if _, err := r.X402SignInNonces.Record(ctx, nonce(i)); err != nil {
						return err
					}
				}
				return nil
			})
			n, err := e.svc.CleanSignInNonces(e.h.Ctx, e.h.OrgID(), kernel.InstantArgs{At: at})
			if err != nil {
				t.Fatalf("CleanSignInNonces: %v", err)
			}
			if n != c.want {
				t.Errorf("deleted: got = %d, want = %d", n, c.want)
			}
			for _, i := range c.kept {
				e.h.Do(func(ctx context.Context, r port.Repos) error {
					if fresh, err := r.X402SignInNonces.Record(ctx, nonce(i)); err != nil || fresh {
						t.Errorf("nonce %d: got = recorded anew (%v), want = kept", i, err)
					}
					return nil
				})
			}
		})
	}
}

func repeat[T any](v T, n int) []T {
	s := make([]T, n)
	for i := range s {
		s[i] = v
	}
	return s
}
