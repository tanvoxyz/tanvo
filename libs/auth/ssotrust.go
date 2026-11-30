package auth

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/access"
	"github.com/tanvoxyz/tanvo/libs/core/integration"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// entraMultiTenants are the Entra ID tenants that sign in users of any
// tenant, so that they name no single identity provider tenant (lago
// EntraIdIntegration::MULTI_TENANT_IDS).
var entraMultiTenants = []string{"common", "organizations", "consumers"}

// ssoIssuer returns the identity provider tenant of a single sign-on
// integration with settings s: the Okta host, the Entra ID host and
// tenant ("" for a multi-tenant one), the OIDC issuer URL. Sessions of
// connections with the same issuer are accepted by each other's
// organizations.
//
// source: app/models/integrations/okta_integration.rb:23-25, app/models/integrations/entra_id_integration.rb:35-38
func ssoIssuer(p integration.Provider, s integration.AuthSettings) string {
	switch p {
	case integration.ProviderOkta:
		return strings.ToLower(strings.TrimPrefix(OktaIssuer(s.Host, s.OrganizationName), "https://"))
	case integration.ProviderEntraID:
		tenant := strings.ToLower(s.TenantID)
		if tenant == "" || slices.Contains(entraMultiTenants, tenant) {
			return ""
		}
		return strings.ToLower(cmp.Or(s.Host, DefaultEntraHost)) + "/" + tenant
	case integration.ProviderOIDC:
		return s.IssuerURL
	default:
		return ""
	}
}

// sessionSSO returns the claims of a session signed in through c: its
// organization and issuer for an organization's connection, none for the
// installation's Google connection.
func (c *Connection) sessionSSO() access.SSOClaims {
	if c.OrganizationID.IsZero() || !c.Method.SingleSignOn() {
		return access.SSOClaims{}
	}
	return access.SSOClaims{OrganizationID: c.OrganizationID, Issuer: c.SSOIssuer}
}

// acceptsSession reports whether o accepts a session signed in with
// method and sso. o must allow method; a single sign-on session only
// proves the user's identity to the identity provider its organization
// chose, so o also has to be that organization or have a connection of
// method with the same issuer, unless the installation lets single
// sign-on sessions cross organizations (lago
// sso_cross_organization_sessions, there set per organization by Lago
// staff).
//
// source: app/models/concerns/organizations/authentication_methods.rb:61-86
func acceptsSession(ctx context.Context, r port.Repos, o *organization.Organization, method organization.AuthenticationMethod, sso access.SSOClaims, cross bool) (bool, error) {
	if !o.AllowsAuthentication(method) {
		return false, nil
	}
	if !method.SingleSignOn() || o.ID == sso.OrganizationID || (cross && !sso.OrganizationID.IsZero()) {
		return true, nil
	}
	if sso.Issuer == "" {
		return false, nil
	}
	p, ok := providerOf(method)
	if !ok {
		return false, nil
	}
	is, err := r.Integrations.ListByProvider(ctx, o.ID, p)
	if err != nil {
		return false, fmt.Errorf("list integrations: %w", err)
	}
	for _, i := range is {
		s, err := i.AuthSettings()
		if err != nil {
			continue
		}
		if ssoIssuer(p, s) == sso.Issuer {
			return true, nil
		}
	}
	return false, nil
}

// trustedByConnection reports whether the single sign-on connection c
// vouches for the existing user: its identity provider is chosen by its
// organization, so it only signs in users of organizations that accept
// its sessions. Another organization is joined through an invite.
//
// source: app/services/auth/sso_integration_checks.rb:17-26
func trustedByConnection(ctx context.Context, r port.Repos, c *Connection, user core.UserID, cross bool) (bool, error) {
	if cross {
		return true, nil
	}
	ms, err := r.Memberships.ListActiveByUser(ctx, user)
	if err != nil {
		return false, fmt.Errorf("list memberships: %w", err)
	}
	for _, m := range ms {
		o, err := r.Organizations.Get(ctx, m.OrganizationID)
		if err != nil {
			return false, fmt.Errorf("get organization: %w", err)
		}
		ok, err := acceptsSession(ctx, r, o, c.Method, c.sessionSSO(), cross)
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// connectionAllowsMethod reports whether the organization of the single
// sign-on connection c still allows its method, which a sign-in through
// it needs.
//
// source: app/services/auth/sso_integration_checks.rb:28-31
func connectionAllowsMethod(ctx context.Context, r port.Repos, c *Connection, cross bool) error {
	if cross {
		return nil
	}
	o, err := r.Organizations.Get(ctx, c.OrganizationID)
	if err != nil {
		return fmt.Errorf("get organization: %w", err)
	}
	if !o.AllowsAuthentication(c.Method) {
		return fieldError(string(c.Method), CodeLoginMethodNotAuthorized)
	}
	return nil
}
