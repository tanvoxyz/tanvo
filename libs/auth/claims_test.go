package auth

import (
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/memstore"
	"github.com/tanvoxyz/tanvo/libs/core/permission"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// claimedEnv returns an env whose store asks claims, where "elsewhere"
// stands for another cell.
func claimedEnv(t *testing.T) (*env, *memstore.Claims) {
	t.Helper()
	e := newEnv(t)
	claims := memstore.NewClaims()
	e.store.WithGlobalClaims(claims)
	return e, claims
}

func TestGlobalClaims(t *testing.T) {
	t.Run("sign-up claims the email and slug", func(t *testing.T) {
		e, claims := claimedEnv(t)
		out, err := e.users.Register(e.ctx, "a@example.com", "pw", "Acme", SessionMeta{})
		if err != nil {
			t.Fatal(err)
		}
		if got := claims.Owner(port.ClaimUserEmail, "a@example.com"); got != out.User.ID.String() {
			t.Errorf("email owner got = %q, want = %q", got, out.User.ID)
		}
		if got := claims.Owner(port.ClaimOrganizationSlug, "acme"); got != out.Organization.ID.String() {
			t.Errorf("slug owner got = %q, want = %q", got, out.Organization.ID)
		}
	})
	t.Run("sign-up with an email held elsewhere", func(t *testing.T) {
		e, claims := claimedEnv(t)
		claims.Hold(port.ClaimUserEmail, "a@example.com", "elsewhere")
		_, err := e.users.Register(e.ctx, "A@example.com", "pw", "Acme", SessionMeta{})
		if code(err) != CodeUserAlreadyExists || fieldOf(err) != "email" {
			t.Fatalf("Register() got = %v, want = %s on email", err, CodeUserAlreadyExists)
		}
		if _, ok := e.getUser("a@example.com"); ok {
			t.Error("user got = stored, want = none")
		}
	})
	t.Run("sign-up with a slug held elsewhere", func(t *testing.T) {
		e, claims := claimedEnv(t)
		claims.Hold(port.ClaimOrganizationSlug, "acme", "elsewhere")
		out, err := e.users.Register(e.ctx, "a@example.com", "pw", "Acme", SessionMeta{})
		if err != nil {
			t.Fatal(err)
		}
		if out.Organization.Slug != "acme-2" {
			t.Errorf("slug got = %q, want = acme-2", out.Organization.Slug)
		}
	})
	t.Run("slug change", func(t *testing.T) {
		e, claims := claimedEnv(t)
		claims.Hold(port.ClaimOrganizationSlug, "held-slug", "elsewhere")
		o := e.org()
		settings := NewOrganizationSettings(e.deps, nil)
		if _, err := settings.Update(e.ctx, o.ID, core.UserID{}, OrganizationUpdate{Slug: core.Some("held-slug")}); code(err) != core.CodeAlreadyExists || fieldOf(err) != "slug" {
			t.Fatalf("Update(held) got = %v, want = already_exists on slug", err)
		}
		if _, err := settings.Update(e.ctx, o.ID, core.UserID{}, OrganizationUpdate{Slug: core.Some("first-slug")}); err != nil {
			t.Fatal(err)
		}
		if _, err := settings.Update(e.ctx, o.ID, core.UserID{}, OrganizationUpdate{Slug: core.Some("second-slug")}); err != nil {
			t.Fatal(err)
		}
		if got := claims.Owner(port.ClaimOrganizationSlug, "second-slug"); got != o.ID.String() {
			t.Errorf("new slug owner got = %q, want = %q", got, o.ID)
		}
		if got := claims.Owner(port.ClaimOrganizationSlug, "first-slug"); got != "" {
			t.Errorf("old slug owner got = %q, want = released", got)
		}
	})
	t.Run("sso domain", func(t *testing.T) {
		e, claims := claimedEnv(t)
		claims.Hold(port.ClaimSSODomain, "entra_id:foo.bar", "elsewhere")
		o := e.org()
		s := e.ssoConnections()
		if _, err := s.Create(e.ctx, o.ID, entraInput()); code(err) != CodeDomainNotUnique || fieldOf(err) != "domain" {
			t.Fatalf("Create(held) got = %v, want = %s on domain", err, CodeDomainNotUnique)
		}
		c, err := s.Create(e.ctx, o.ID, oktaInput())
		if err != nil {
			t.Fatal(err)
		}
		if got := claims.Owner(port.ClaimSSODomain, "okta:foo.bar"); got != c.ID.String() {
			t.Errorf("domain owner got = %q, want = %q", got, c.ID)
		}
		if err := s.Delete(e.ctx, o.ID, c.ID); err != nil {
			t.Fatal(err)
		}
		if got := claims.Owner(port.ClaimSSODomain, "okta:foo.bar"); got != "" {
			t.Errorf("domain owner after delete got = %q, want = released", got)
		}
	})
	t.Run("invite of an email held elsewhere", func(t *testing.T) {
		e, claims := claimedEnv(t)
		claims.Hold(port.ClaimUserEmail, "new@example.com", "elsewhere")
		ci := newInvite(t, e, e.org(), "new@example.com", permission.BuiltInRoleAdmin)
		if _, err := e.invites.Accept(e.ctx, ci.Token, "ILoveLago", SessionMeta{}); code(err) != CodeUserAlreadyExists {
			t.Fatalf("Accept() got = %v, want = %s", err, CodeUserAlreadyExists)
		}
		if _, ok := e.getUser("new@example.com"); ok {
			t.Error("user got = stored, want = none")
		}
	})
}
