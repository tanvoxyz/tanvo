package port

import (
	"context"
	"fmt"

	"github.com/tanvoxyz/tanvo/libs/core/access"
)

// MembershipClaim is the global claim of an active membership, by which
// the control plane indexes a member's organizations.
func MembershipClaim(m *access.Membership) GlobalClaim {
	return GlobalClaim{Kind: ClaimMembership, Key: m.UserID.String() + ":" + m.OrganizationID.String(), Owner: m.OrganizationID.String()}
}

// claimedMemberships claims an active membership when it is created, and
// releases it once revoked.
type claimedMemberships struct {
	access.MembershipRepository
	claims GlobalClaims
}

// Create implements [access.MembershipRepository].
func (c claimedMemberships) Create(ctx context.Context, m *access.Membership) error {
	if m.Active() {
		if err := c.claims.Claim(ctx, MembershipClaim(m)); err != nil {
			return fmt.Errorf("claim membership: %w", err)
		}
	}
	return c.MembershipRepository.Create(ctx, m)
}

// Update implements [access.MembershipRepository].
func (c claimedMemberships) Update(ctx context.Context, m *access.Membership) error {
	if m.Active() {
		if err := c.claims.Claim(ctx, MembershipClaim(m)); err != nil {
			return fmt.Errorf("claim membership: %w", err)
		}
	}
	if err := c.MembershipRepository.Update(ctx, m); err != nil {
		return err
	}
	if !m.Active() {
		if err := c.claims.Release(ctx, MembershipClaim(m)); err != nil {
			return fmt.Errorf("release membership: %w", err)
		}
	}
	return nil
}
