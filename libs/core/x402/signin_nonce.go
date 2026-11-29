package x402

import (
	"context"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
)

// The retention of the sign-in nonces.
//
// source: app/jobs/clock/x402_sign_in_nonces_cleanup_job.rb:7-8
const (
	// SignInNonceRetention is how long a used nonce is kept: past
	// [SignInMaxAge], a proof carrying it is refused for its age anyway.
	SignInNonceRetention = 24 * time.Hour
	// SignInNonceCleanupBatch is the most nonces one cleanup statement
	// deletes.
	SignInNonceCleanupBatch = 10_000
)

// SignInNonce is the nonce of a Sign-In-with-X proof an agent used at a
// gate check of an organization; each is accepted once per agent.
type SignInNonce struct {
	OrganizationID core.OrganizationID
	// AgentAddress is the proven address, normalized
	// ([NormalizeAgentAddress]).
	AgentAddress string
	Nonce        string
	CreatedAt    time.Time
}

// SignInNonceRepository stores the used sign-in nonces.
type SignInNonceRepository interface {
	// Record stores n and reports whether it was new: false when the
	// agent already used the nonce in the organization.
	Record(ctx context.Context, n *SignInNonce) (bool, error)
	// DeleteCreatedBefore deletes at most limit nonces of org created
	// before before, and returns how many it deleted.
	DeleteCreatedBefore(ctx context.Context, org core.OrganizationID, before time.Time, limit int) (int, error)
}
