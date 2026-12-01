package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/access"
	"github.com/tanvoxyz/tanvo/libs/core/integration"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// emailClaim is the global claim of u's email (cloud §3).
func emailClaim(u *access.User) port.GlobalClaim {
	return port.GlobalClaim{Kind: port.ClaimUserEmail, Key: u.Email, Owner: u.ID.String()}
}

// slugClaim is the global claim of o's slug.
func slugClaim(o *organization.Organization, slug string) port.GlobalClaim {
	return port.GlobalClaim{Kind: port.ClaimOrganizationSlug, Key: slug, Owner: o.ID.String()}
}

// CreateUser claims u's email across every organization (cloud §3) and
// creates u; a claimed or stored email fails with an error wrapping
// core.ErrConflict.
func CreateUser(ctx context.Context, r port.Repos, u *access.User) error {
	if err := r.Claims.Claim(ctx, emailClaim(u)); err != nil {
		return fmt.Errorf("claim user email: %w", err)
	}
	if err := r.Users.Create(ctx, u); err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

// CreateOrganization claims o's slug across every organization (cloud
// §3) and creates o; a claimed or stored slug fails with an error
// wrapping core.ErrConflict.
func CreateOrganization(ctx context.Context, r port.Repos, o *organization.Organization) error {
	if err := r.Claims.Claim(ctx, slugClaim(o, o.Slug)); err != nil {
		return fmt.Errorf("claim organization slug: %w", err)
	}
	if err := r.Organizations.Create(ctx, o); err != nil {
		return fmt.Errorf("create organization: %w", err)
	}
	return nil
}

// domainClaim is the global claim of an email domain of the single sign-on
// connection i. Domains are unique per provider (lago domain_uniqueness),
// so the key names the provider.
func domainClaim(i *integration.Integration, domain string) port.GlobalClaim {
	return port.GlobalClaim{Kind: port.ClaimSSODomain, Key: string(i.Provider) + ":" + domain, Owner: i.ID.String()}
}

// claimDomains claims the domains of after that i did not have before,
// and releases those of before it no longer has; a domain another
// connection claims is domain_not_unique.
func claimDomains(ctx context.Context, r port.Repos, i *integration.Integration, before, after []string) error {
	var claim, release []port.GlobalClaim
	for _, d := range after {
		if !slices.Contains(before, d) {
			claim = append(claim, domainClaim(i, d))
		}
	}
	for _, d := range before {
		if !slices.Contains(after, d) {
			release = append(release, domainClaim(i, d))
		}
	}
	if len(claim) > 0 {
		if err := r.Claims.Claim(ctx, claim...); err != nil {
			if errors.Is(err, core.ErrConflict) {
				return fieldError("domain", CodeDomainNotUnique)
			}
			return fmt.Errorf("claim sso domains: %w", err)
		}
	}
	if len(release) > 0 {
		if err := r.Claims.Release(ctx, release...); err != nil {
			return fmt.Errorf("release sso domains: %w", err)
		}
	}
	return nil
}
