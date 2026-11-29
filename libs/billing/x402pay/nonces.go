package x402pay

import (
	"context"
	"fmt"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// CleanSignInNonces deletes the sign-in nonces of org created
// [x402.SignInNonceRetention] before args.At, [x402.SignInNonceCleanupBatch]
// per transaction until a batch comes back short, and returns how many it
// deleted.
//
// source: app/jobs/clock/x402_sign_in_nonces_cleanup_job.rb
func (s *Service) CleanSignInNonces(ctx context.Context, org core.OrganizationID, args kernel.InstantArgs) (int, error) {
	before := args.At.Add(-x402.SignInNonceRetention)
	total := 0
	for {
		var n int
		err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
			var err error
			n, err = r.X402SignInNonces.DeleteCreatedBefore(ctx, org, before, x402.SignInNonceCleanupBatch)
			return err
		})
		if err != nil {
			return total, fmt.Errorf("clean x402 sign-in nonces: %w", err)
		}
		total += n
		if n < x402.SignInNonceCleanupBatch {
			return total, nil
		}
	}
}
