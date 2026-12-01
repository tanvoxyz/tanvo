package port

import (
	"context"
	"fmt"

	"github.com/tanvoxyz/tanvo/libs/core"
)

// ClaimKind is a kind of key unique across every organization (cloud §3).
type ClaimKind string

// The kinds of global claims.
const (
	// ClaimOrganizationSlug is an organization's slug, owned by the
	// organization.
	ClaimOrganizationSlug ClaimKind = "organization_slug"
	// ClaimUserEmail is a user's email, lower-case, owned by the user.
	ClaimUserEmail ClaimKind = "user_email"
	// ClaimSSODomain is an email domain of a single sign-on connection,
	// lower-case, owned by the connection's organization.
	ClaimSSODomain ClaimKind = "sso_domain"
	// ClaimX402Payment is the digest of an x402 payment, owned by the
	// organization it settles for.
	ClaimX402Payment ClaimKind = "x402_payment"
	// ClaimX402Transaction is the "<network>:<transaction hash>" of an x402
	// settlement, owned by the organization it settles for.
	ClaimX402Transaction ClaimKind = "x402_transaction"
	// ClaimMembership is "<user id>:<organization id>" of an active
	// membership, owned by the organization. It is unique by construction:
	// the control plane keeps it as its index of memberships, from which a
	// member's organization switcher lists their organizations.
	ClaimMembership ClaimKind = "membership"
)

// GlobalClaim is a key of a kind, held by an owner (an organization or a
// user ID).
type GlobalClaim struct {
	// Kind is the key's kind.
	Kind ClaimKind
	// Key is the unique value.
	Key string
	// Owner is the ID of the organization or user holding it.
	Owner string
}

// String returns "<kind>:<key>".
func (c GlobalClaim) String() string { return string(c.Kind) + ":" + c.Key }

// GlobalClaims reserves the keys that must be unique across every
// organization, which one cell cannot check alone (cloud §3). A caller
// claims a key inside the transaction that writes its row, before the row
// commits, and releases the key it no longer uses in the transaction of
// the change or deletion, after the row is written. A claim left by a
// transaction that rolled back stays with its owner, which may claim it
// again. Self-hosted Tanvo uses [NoGlobalClaims]: its unique indexes
// already decide. Tanvo Cloud's implementation asks the control plane.
type GlobalClaims interface {
	// Claim reserves every claim for its owner; claiming a key the same
	// owner holds succeeds. A key held by another owner fails with an
	// error wrapping [core.ErrConflict], and no claim of the call is kept.
	Claim(ctx context.Context, claims ...GlobalClaim) error
	// Release frees the claims their owners hold; a key the owner does not
	// hold is ignored.
	Release(ctx context.Context, claims ...GlobalClaim) error
}

// NoGlobalClaims is the [GlobalClaims] of self-hosted Tanvo: it grants
// every claim, leaving uniqueness to the store's unique indexes.
type NoGlobalClaims struct{}

var _ GlobalClaims = NoGlobalClaims{}

// Claim implements [GlobalClaims].
func (NoGlobalClaims) Claim(context.Context, ...GlobalClaim) error { return nil }

// Release implements [GlobalClaims].
func (NoGlobalClaims) Release(context.Context, ...GlobalClaim) error { return nil }

// ClaimConflict returns the error of a claim another owner holds.
func ClaimConflict(c GlobalClaim) error {
	return fmt.Errorf("global claim %s: %w", c, core.ErrConflict)
}
