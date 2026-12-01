package auth

import (
	"context"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/access"
	"github.com/tanvoxyz/tanvo/libs/core/integration"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/permission"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

func TestSSOIssuer(t *testing.T) {
	tests := []struct {
		name string
		p    integration.Provider
		s    integration.AuthSettings
		want string
	}{
		{name: "okta organization", p: integration.ProviderOkta, s: integration.AuthSettings{OrganizationName: "Hooli"}, want: "hooli.okta.com"},
		{name: "okta host", p: integration.ProviderOkta, s: integration.AuthSettings{Host: "Login.Hooli.com", OrganizationName: "Hooli"}, want: "login.hooli.com"},
		{name: "entra tenant", p: integration.ProviderEntraID, s: integration.AuthSettings{TenantID: "3F2A"}, want: DefaultEntraHost + "/3f2a"},
		{name: "entra sovereign host", p: integration.ProviderEntraID, s: integration.AuthSettings{Host: "login.microsoftonline.us", TenantID: "t"}, want: "login.microsoftonline.us/t"},
		{name: "entra multi-tenant", p: integration.ProviderEntraID, s: integration.AuthSettings{TenantID: "Common"}},
		{name: "entra without tenant", p: integration.ProviderEntraID},
		{name: "oidc", p: integration.ProviderOIDC, s: integration.AuthSettings{IssuerURL: "https://id.hooli.com"}, want: "https://id.hooli.com"},
		{name: "not single sign-on", p: integration.ProviderStripe},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Log("source: app/models/integrations/okta_integration.rb:23-25, app/models/integrations/entra_id_integration.rb:35-38")
			if got := ssoIssuer(tt.p, tt.s); got != tt.want {
				t.Errorf("ssoIssuer() got = %q, want = %q", got, tt.want)
			}
		})
	}
}

func TestAcceptsSession(t *testing.T) {
	const spec = "spec/models/concerns/organizations/authentication_methods_spec.rb:"
	tests := []struct {
		name    string
		line    string
		methods []organization.AuthenticationMethod
		okta    string // organization name of an Okta integration of o
		method  organization.AuthenticationMethod
		own     bool // the session was signed in through o
		issuer  string
		cross   bool
		want    bool
	}{
		{name: "method not allowed", line: "92", methods: []organization.AuthenticationMethod{okta}, method: google},
		{name: "allowed non sso method", line: "97", method: google, want: true},
		{name: "own organization", line: "104", method: okta, own: true, issuer: "hooli.okta.com", want: true},
		{name: "same issuer", line: "108", okta: "Hooli", method: okta, issuer: "hooli.okta.com", want: true},
		{name: "another issuer", line: "112", okta: "Raviga", method: okta, issuer: "hooli.okta.com"},
		{name: "no issuer", line: "116", okta: "Hooli", method: okta},
		{name: "okta allowed without integration", line: "122", method: okta, issuer: "hooli.okta.com"},
		{name: "cross organization", line: "132", method: okta, issuer: "hooli.okta.com", cross: true, want: true},
		{name: "cross organization, method not allowed", line: "141", methods: []organization.AuthenticationMethod{google}, method: okta, issuer: "hooli.okta.com", cross: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Log("source: " + spec + tt.line)
			e := newEnv(t)
			o := e.org(tt.methods...)
			if tt.okta != "" {
				i := &integration.Integration{
					ID: core.NewID[core.IntegrationID](e.deps.IDs), OrganizationID: o.ID, Code: "okta", Name: "Okta",
					Category: integration.CategoryAuth, Provider: integration.ProviderOkta, CreatedAt: e.clock.Now(), UpdatedAt: e.clock.Now(),
				}
				if err := i.SetAuthSettings(integration.AuthSettings{ClientID: "c", Domain: "hooli.com", OrganizationName: tt.okta, DefaultRoleID: roleID(permission.BuiltInRoleFinance)}); err != nil {
					t.Fatal(err)
				}
				e.tx(func(ctx context.Context, r port.Repos) error { return r.Integrations.Create(ctx, i) })
			}
			var sso access.SSOClaims
			if tt.method.SingleSignOn() {
				sso = access.SSOClaims{OrganizationID: e.org().ID, Issuer: tt.issuer}
				if tt.own {
					sso.OrganizationID = o.ID
				}
			}
			e.tx(func(ctx context.Context, r port.Repos) error {
				got, err := acceptsSession(ctx, r, o, tt.method, sso, tt.cross)
				if err != nil {
					return err
				}
				if got != tt.want {
					t.Errorf("acceptsSession() got = %v, want = %v", got, tt.want)
				}
				return nil
			})
		})
	}
}

func TestSessionSSOClaimsRequired(t *testing.T) {
	t.Log("source: app/services/utils/auth_token.rb:26-31")
	_, s, user := sessionEnv(t, DefaultSessionConfig())
	if _, _, _, err := s.Issue(t.Context(), user.ID, okta, access.SSOClaims{}, SessionMeta{}); err == nil {
		t.Error("Issue() of an okta session without claims error got = nil, want = invalid")
	}
	if _, _, _, err := s.Issue(t.Context(), user.ID, google, access.SSOClaims{OrganizationID: core.NewID[core.OrganizationID](core.UUIDv7Generator{})}, SessionMeta{}); err == nil {
		t.Error("Issue() of a google session with claims error got = nil, want = invalid")
	}
}
