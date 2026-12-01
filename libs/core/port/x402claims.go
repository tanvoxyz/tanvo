package port

import (
	"context"
	"errors"
	"fmt"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// WithClaims returns r with the repositories whose unique keys span every
// organization claiming them through r.Claims (cloud §3): the x402
// settlements' payment digests and transaction hashes, and the active
// memberships, which the control plane indexes. Transactors call it
// when binding a transaction; with [NoGlobalClaims] it returns r as it is.
func WithClaims(r Repos) Repos {
	if r.Claims == nil {
		r.Claims = NoGlobalClaims{}
	}
	if _, none := r.Claims.(NoGlobalClaims); none {
		return r
	}
	if r.X402Settlements != nil {
		r.X402Settlements = claimedSettlements{SettlementRepository: r.X402Settlements, claims: r.Claims}
	}
	if r.Memberships != nil {
		r.Memberships = claimedMemberships{MembershipRepository: r.Memberships, claims: r.Claims}
	}
	return r
}

// claimedSettlements claims the payment digest of a live (pending or
// settled) settlement and the transaction hash of a settled one, as the
// store's partial unique indexes do within a cell, and releases them when
// a settlement stops holding them.
type claimedSettlements struct {
	x402.SettlementRepository
	claims GlobalClaims
}

// settlementClaims returns the claims s holds: the digest while live, the
// hash once recorded, each with the rule a conflict breaks.
func settlementClaims(s *x402.Settlement) map[string]GlobalClaim {
	out := map[string]GlobalClaim{}
	owner := s.OrganizationID.String()
	if s.Status == x402.SettlementStatusPending || s.Status == x402.SettlementStatusSettled {
		out[x402.RulePaymentDigest] = GlobalClaim{Kind: ClaimX402Payment, Key: s.PaymentDigest, Owner: owner}
	}
	if s.TransactionHash != nil && *s.TransactionHash != "" {
		out[x402.RuleTransactionHash] = GlobalClaim{Kind: ClaimX402Transaction, Key: string(s.Network) + ":" + *s.TransactionHash, Owner: owner}
	}
	return out
}

// sync claims what next holds and prev did not, and releases what prev
// held and next does not.
func (c claimedSettlements) sync(ctx context.Context, prev, next *x402.Settlement) error {
	had, has := map[string]GlobalClaim{}, settlementClaims(next)
	if prev != nil {
		had = settlementClaims(prev)
	}
	for _, rule := range []string{x402.RulePaymentDigest, x402.RuleTransactionHash} {
		n, ok := has[rule]
		if !ok || had[rule] == n {
			continue
		}
		if err := c.claims.Claim(ctx, n); err != nil {
			if errors.Is(err, core.ErrConflict) {
				return &x402.ConflictError{Rule: rule}
			}
			return fmt.Errorf("claim %s: %w", n, err)
		}
	}
	for rule, p := range had {
		if n, ok := has[rule]; ok && n == p {
			continue
		}
		if err := c.claims.Release(ctx, p); err != nil {
			return fmt.Errorf("release %s: %w", p, err)
		}
	}
	return nil
}

// Create implements [x402.SettlementRepository].
func (c claimedSettlements) Create(ctx context.Context, s *x402.Settlement) error {
	if err := c.sync(ctx, nil, s); err != nil {
		return err
	}
	return c.SettlementRepository.Create(ctx, s)
}

// Update implements [x402.SettlementRepository].
func (c claimedSettlements) Update(ctx context.Context, s *x402.Settlement) error {
	prev, err := c.Get(ctx, s.OrganizationID, s.ID)
	if err != nil {
		return fmt.Errorf("get x402 settlement %s: %w", s.ID, err)
	}
	if err := c.sync(ctx, prev, s); err != nil {
		return err
	}
	return c.SettlementRepository.Update(ctx, s)
}
