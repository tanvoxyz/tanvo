package auth

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/access"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// DefaultInviteValidity is how long an invite can be accepted. Lago's
// invites never expire; Tanvo's carry an expiry (domain §5.4).
const DefaultInviteValidity = 7 * 24 * time.Hour

// InvitesConfig configures [Invites].
type InvitesConfig struct {
	// Validity is the invite lifetime; 0 uses [DefaultInviteValidity].
	Validity time.Duration
	// FrontURL is the web console's base URL; invite links are
	// FrontURL "/invitation/" token.
	FrontURL string
}

// Invites creates, changes and accepts invites (lago Invites::*Service).
type Invites struct {
	d     Deps
	users *Users
	cfg   InvitesConfig
}

// NewInvites returns the invite service; users opens sessions and hashes
// passwords for accepted invites.
func NewInvites(d Deps, users *Users, cfg InvitesConfig) *Invites {
	if cfg.Validity <= 0 {
		cfg.Validity = DefaultInviteValidity
	}
	cfg.FrontURL = strings.TrimRight(cfg.FrontURL, "/")
	return &Invites{d: d, users: users, cfg: cfg}
}

// InviteRequest is the input of [Invites.Create].
type InviteRequest struct {
	// OrganizationID is the inviting organization.
	OrganizationID core.OrganizationID
	// Actor is the inviting user; zero for system callers, which skip the
	// admin check (lago skip_admin_check).
	Actor core.UserID
	// Email is the invitee.
	Email string
	// RoleIDs are the roles granted on acceptance: at least one, each a
	// built-in role or a custom role of the organization.
	RoleIDs []core.RoleID
}

// CreatedInvite is a new invite with its token, shown once.
type CreatedInvite struct {
	// Invite is the stored invite.
	Invite *access.Invite
	// Token is the invite secret, routable ([core.ScopedToken]).
	Token string
	// URL is the invitation link.
	URL string
}

// checkGrant refuses granting roles that include admin unless actor is an
// active admin of org (lago cannot_grant_admin,
// app/services/invites/create_service.rb:56-62, update_service.rb:34-39),
// and granting added, the roles new to the grantee, unless actor holds
// every permission of them (lago cannot_grant_permissions,
// create_service.rb:65-72, update_service.rb:42-47). A zero actor is a
// system caller and skips the checks (lago skip_admin_check).
func checkGrant(ctx context.Context, r port.Repos, org core.OrganizationID, actor core.UserID, roles, added []core.RoleID) error {
	if actor.IsZero() {
		return nil
	}
	held, err := actorRoles(ctx, r, org, actor)
	if err != nil {
		return err
	}
	if access.HasAdmin(roles) && !slices.ContainsFunc(held, (*access.Role).Admin) {
		return rule(CodeCannotGrantAdmin)
	}
	grants, err := knownRoles(ctx, r, org, added)
	if err != nil {
		return err
	}
	if !access.CanGrantRoles(held, grants) {
		return rule(access.CodeCannotGrantPermissions)
	}
	return nil
}

// actorRoles returns the roles of actor's active membership of org; none
// when actor is not an active member, who can then grant nothing.
func actorRoles(ctx context.Context, r port.Repos, org core.OrganizationID, actor core.UserID) ([]*access.Role, error) {
	m, err := r.Memberships.GetActiveByUser(ctx, org, actor)
	if errors.Is(err, core.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get membership: %w", err)
	}
	return membershipRoles(ctx, r, m)
}

// knownRoles returns the roles of ids that exist in org, as lago's
// Role.with_code(...) drops the unknown ones.
func knownRoles(ctx context.Context, r port.Repos, org core.OrganizationID, ids []core.RoleID) ([]*access.Role, error) {
	out := make([]*access.Role, 0, len(ids))
	for _, id := range ids {
		if id.IsZero() {
			continue
		}
		ro, err := r.Roles.Get(ctx, org, id)
		if errors.Is(err, core.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("get role: %w", err)
		}
		out = append(out, ro)
	}
	return out, nil
}

// validRoles reports whether ids is not empty and every role exists in
// org (lago invalid_role, app/services/invites/validate_service.rb:36-46).
func validRoles(ctx context.Context, r port.Repos, org core.OrganizationID, ids []core.RoleID) (bool, error) {
	if len(ids) == 0 {
		return false, nil
	}
	for _, id := range ids {
		if id.IsZero() {
			return false, nil
		}
		_, err := r.Roles.Get(ctx, org, id)
		if errors.Is(err, core.ErrNotFound) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("get role: %w", err)
		}
	}
	return true, nil
}

// Create invites an email with roles. Granting admin needs an admin
// actor; a pending invite or an active membership of the email, an
// invalid email, no roles and an unknown role are field errors.
func (s *Invites) Create(ctx context.Context, req InviteRequest) (*CreatedInvite, error) {
	var out *CreatedInvite
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		if err := checkGrant(ctx, r, req.OrganizationID, req.Actor, req.RoleIDs, req.RoleIDs); err != nil {
			return err
		}
		rolesOK, err := validRoles(ctx, r, req.OrganizationID, req.RoleIDs)
		if err != nil {
			return err
		}
		email := access.NormalizeEmail(req.Email)
		var v core.Validator
		if v.Required("email", email) {
			v.Email("email", email)
		}
		if _, err := r.Invites.GetPendingByEmail(ctx, req.OrganizationID, email); err == nil {
			v.Add("invite", CodeInviteAlreadyExists)
		} else if !errors.Is(err, core.ErrNotFound) {
			return fmt.Errorf("get invite: %w", err)
		}
		member, err := activeMember(ctx, r, req.OrganizationID, email)
		if err != nil {
			return err
		}
		v.Check(!member, "email", CodeEmailAlreadyUsed)
		v.Check(rolesOK, "roles", CodeInvalidRole)
		if err := v.Err(); err != nil {
			return err
		}
		secret, err := NewSecret(s.d.Rand, secretBytes)
		if err != nil {
			return err
		}
		// The token is routable: the organization, then the secret.
		token := core.ScopedToken(req.OrganizationID, secret)
		now := s.d.now()
		inv := access.NewInvite(core.NewID[core.InviteID](s.d.IDs), req.OrganizationID, email, req.RoleIDs, HashSecret(token), now.Add(s.cfg.Validity), now)
		if err := inv.Validate(); err != nil {
			return err
		}
		if err := r.Invites.Create(ctx, inv); err != nil {
			if errors.Is(err, core.ErrConflict) {
				return fieldError("invite", CodeInviteAlreadyExists)
			}
			return fmt.Errorf("create invite: %w", err)
		}
		out = &CreatedInvite{Invite: inv, Token: token, URL: s.URL(token)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.d.record(ctx, SecurityEvent{OrganizationID: req.OrganizationID, UserID: req.Actor, Type: SecurityLogUser, Event: EventUserInvited, Resources: map[string]any{"invitee_email": out.Invite.Email}})
	return out, nil
}

// URL returns the invitation link of token.
func (s *Invites) URL(token string) string {
	return s.cfg.FrontURL + "/invitation/" + url.PathEscape(token)
}

func activeMember(ctx context.Context, r port.Repos, org core.OrganizationID, email string) (bool, error) {
	u, err := r.Users.GetByEmail(ctx, email)
	if errors.Is(err, core.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("get user: %w", err)
	}
	_, err = r.Memberships.GetActiveByUser(ctx, org, u.ID)
	if errors.Is(err, core.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("get membership: %w", err)
	}
	return true, nil
}

// Update replaces the roles of a pending invite (lago
// Invites::UpdateService).
func (s *Invites) Update(ctx context.Context, org core.OrganizationID, actor core.UserID, id core.InviteID, roleIDs []core.RoleID) (*access.Invite, error) {
	var inv *access.Invite
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		var err error
		inv, err = r.Invites.Get(ctx, org, id)
		if errors.Is(err, core.ErrNotFound) {
			return notFound("invite")
		}
		if err != nil {
			return fmt.Errorf("get invite: %w", err)
		}
		switch inv.Status {
		case access.InviteStatusAccepted:
			return rule(CodeCannotUpdateAcceptedInvite)
		case access.InviteStatusRevoked:
			return rule(CodeCannotUpdateRevokedInvite)
		case access.InviteStatusPending:
		}
		added := slices.DeleteFunc(slices.Clone(roleIDs), func(id core.RoleID) bool { return slices.Contains(inv.RoleIDs, id) })
		if err := checkGrant(ctx, r, org, actor, roleIDs, added); err != nil {
			return err
		}
		ok, err := validRoles(ctx, r, org, roleIDs)
		if err != nil {
			return err
		}
		if !ok {
			return fieldError("roles", CodeInvalidRole)
		}
		inv.RoleIDs, inv.UpdatedAt = access.NormalizeRoleIDs(roleIDs), s.d.now()
		return r.Invites.Update(ctx, inv)
	})
	if err != nil {
		return nil, err
	}
	return inv, nil
}

// Revoke revokes a pending invite; an accepted or revoked invite is not
// found, as in lago.
func (s *Invites) Revoke(ctx context.Context, org core.OrganizationID, id core.InviteID) (*access.Invite, error) {
	var inv *access.Invite
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		var err error
		inv, err = r.Invites.Get(ctx, org, id)
		if errors.Is(err, core.ErrNotFound) || (err == nil && inv.Status != access.InviteStatusPending) {
			return notFound("invite")
		}
		if err != nil {
			return fmt.Errorf("get invite: %w", err)
		}
		if err := inv.Revoke(s.d.now()); err != nil {
			return err
		}
		return r.Invites.Update(ctx, inv)
	})
	if err != nil {
		return nil, err
	}
	return inv, nil
}

// pendingInvite returns the pending invite of token, or "invite_not_found".
func pendingInvite(ctx context.Context, r port.Repos, token string) (*access.Invite, error) {
	if _, ok := core.OrganizationOf(token); !ok {
		return nil, notFound("invite")
	}
	return pendingInviteByHash(ctx, r, HashSecret(token))
}

// pendingInviteByHash returns the pending invite whose token has the
// SHA-256 tokenHash, or "invite_not_found".
func pendingInviteByHash(ctx context.Context, r port.Repos, tokenHash []byte) (*access.Invite, error) {
	if len(tokenHash) == 0 {
		return nil, notFound("invite")
	}
	inv, err := r.Invites.GetByTokenHash(ctx, tokenHash)
	if errors.Is(err, core.ErrNotFound) || (err == nil && inv.Status != access.InviteStatusPending) {
		return nil, notFound("invite")
	}
	if err != nil {
		return nil, fmt.Errorf("get invite: %w", err)
	}
	return inv, nil
}

// Lookup returns the pending invite of token, for the invitation page.
func (s *Invites) Lookup(ctx context.Context, token string) (*access.Invite, error) {
	var inv *access.Invite
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		var err error
		inv, err = pendingInvite(ctx, r, token)
		return err
	})
	return inv, err
}

// ExistingUser reports whether the email of inv already has an account, so
// that the invitation page asks for that account's password instead of a
// new one (lago Invite#existing_user?).
func (s *Invites) ExistingUser(ctx context.Context, inv *access.Invite) (bool, error) {
	var found bool
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		_, err := r.Users.GetByEmail(ctx, inv.Email)
		if errors.Is(err, core.ErrNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("get user: %w", err)
		}
		found = true
		return nil
	})
	return found, err
}

// Accept accepts the invite of token with a password: it creates the user,
// or signs in the one with the invite's email when password is theirs,
// then creates the membership with the invite's roles and opens a session.
func (s *Invites) Accept(ctx context.Context, token, password string, meta SessionMeta) (*SignedIn, error) {
	var out *SignedIn
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		inv, err := pendingInvite(ctx, r, token)
		if err != nil {
			return err
		}
		out, err = s.accept(ctx, r, inv, organization.AuthenticationMethodEmailPassword, access.SSOClaims{}, password)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.finish(ctx, out, organization.AuthenticationMethodEmailPassword, access.SSOClaims{}, meta)
}

func (s *Invites) finish(ctx context.Context, out *SignedIn, method organization.AuthenticationMethod, sso access.SSOClaims, meta SessionMeta) (*SignedIn, error) {
	return s.users.open(ctx, out, method, sso, meta)
}

// accept applies an invite inside r's transaction (lago
// Invites::AcceptService). With the password method a new user gets
// password, and an existing user must give theirs (lago
// AuthenticateUserService): the password of an invite never replaces an
// account's. SSO methods never set a password; the identity provider has
// checked the email.
func (s *Invites) accept(ctx context.Context, r port.Repos, inv *access.Invite, method organization.AuthenticationMethod, sso access.SSOClaims, password string) (*SignedIn, error) {
	org, err := r.Organizations.Get(ctx, inv.OrganizationID)
	if err != nil {
		return nil, fmt.Errorf("get organization: %w", err)
	}
	// source: app/services/invites/accept_service.rb:10-12
	if ok, err := acceptsSession(ctx, r, org, method, sso, s.d.CrossOrganizationSSO); err != nil {
		return nil, err
	} else if !ok {
		return nil, fieldError(string(method), CodeLoginMethodNotAuthorized)
	}
	withPassword := method == organization.AuthenticationMethodEmailPassword
	if withPassword && password == "" {
		return nil, fieldError("password", core.CodeRequired)
	}
	now := s.d.now()
	user, err := r.Users.GetByEmail(ctx, inv.Email)
	created := errors.Is(err, core.ErrNotFound)
	switch {
	case created:
		user = access.NewUser(core.NewID[core.UserID](s.d.IDs), inv.Email, nil, now)
		if withPassword {
			if err := s.users.setPassword(user, password); err != nil {
				return nil, err
			}
		}
		if err := CreateUser(ctx, r, user); err != nil {
			if errors.Is(err, core.ErrConflict) {
				return nil, fieldError("email", CodeUserAlreadyExists)
			}
			return nil, err
		}
	case err != nil:
		return nil, fmt.Errorf("get user: %w", err)
	case withPassword:
		if err := s.authenticate(ctx, r, user, password); err != nil {
			return nil, err
		}
	}
	user.SignedIn(now)
	if err := r.Users.Update(ctx, user); err != nil {
		return nil, fmt.Errorf("update user: %w", err)
	}
	m, err := s.join(ctx, r, inv, user.ID, now)
	if err != nil {
		return nil, err
	}
	return &SignedIn{User: user, Organization: org, Membership: m, newUser: created}, nil
}

// authenticate checks the password of an existing user accepting an
// invite: a user with active memberships needs one of their organizations
// to allow passwords, and the password must be the account's. A user
// without active memberships can only come back through an invite, so
// they are not held to the method.
//
// source: app/services/invites/authenticate_user_service.rb:13-25
func (s *Invites) authenticate(ctx context.Context, r port.Repos, user *access.User, password string) error {
	ms, err := r.Memberships.ListActiveByUser(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("list memberships: %w", err)
	}
	if len(ms) > 0 {
		if err := checkLoginMethod(ctx, r, user.ID, organization.AuthenticationMethodEmailPassword); err != nil {
			return err
		}
	}
	if strings.ContainsRune(password, 0) || !user.HasPassword() {
		return rule(CodeIncorrectLoginOrPassword)
	}
	ok, rehash, err := s.users.hasher.Verify(user.PasswordHash, password)
	if err != nil {
		return fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return rule(CodeIncorrectLoginOrPassword)
	}
	if rehash {
		return s.users.setPassword(user, password)
	}
	return nil
}

// join creates the membership of user with the invite's roles and marks
// the invite accepted (lago Memberships::CreateFromInviteService). An
// active member of the organization fails with email_already_used.
func (s *Invites) join(ctx context.Context, r port.Repos, inv *access.Invite, user core.UserID, now time.Time) (*access.Membership, error) {
	if _, err := r.Memberships.GetActiveByUser(ctx, inv.OrganizationID, user); err == nil {
		return nil, fieldError("email", CodeEmailAlreadyUsed)
	} else if !errors.Is(err, core.ErrNotFound) {
		return nil, fmt.Errorf("get membership: %w", err)
	}
	// lago resolves every invite role with first!
	// (app/services/memberships/create_from_invite_service.rb:19-20): a
	// role deleted since the invite fails the acceptance.
	if ok, err := validRoles(ctx, r, inv.OrganizationID, inv.RoleIDs); err != nil {
		return nil, err
	} else if !ok {
		return nil, notFound("role")
	}
	m := access.NewMembership(core.NewID[core.MembershipID](s.d.IDs), inv.OrganizationID, user, inv.RoleIDs, now)
	if err := r.Memberships.Create(ctx, m); err != nil {
		if errors.Is(err, core.ErrConflict) {
			return nil, fieldError("email", CodeEmailAlreadyUsed)
		}
		return nil, fmt.Errorf("create membership: %w", err)
	}
	if err := inv.Accept(now); err != nil {
		return nil, err
	}
	if err := r.Invites.Update(ctx, inv); err != nil {
		return nil, fmt.Errorf("accept invite: %w", err)
	}
	return m, nil
}

// Join adds a signed-in user to the organization of the invite of token,
// with the invite's roles (lago Invites::JoinService). The invite must be
// for the user's email (invite_email_mismatch), the organization must
// accept the session signed in with method and sso
// (login_method_not_authorized), and the user must not already be an
// active member (email_already_used).
//
// source: app/services/invites/join_service.rb:17-45
func (s *Invites) Join(ctx context.Context, token string, user core.UserID, method organization.AuthenticationMethod, sso access.SSOClaims) (*SignedIn, error) {
	var out *SignedIn
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		inv, err := pendingInvite(ctx, r, token)
		if err != nil {
			return err
		}
		u, err := r.Users.Get(ctx, user)
		if errors.Is(err, core.ErrNotFound) {
			return notFound("user")
		}
		if err != nil {
			return fmt.Errorf("get user: %w", err)
		}
		if !strings.EqualFold(inv.Email, u.Email) {
			return fieldError("email", CodeInviteEmailMismatch)
		}
		org, err := r.Organizations.Get(ctx, inv.OrganizationID)
		if err != nil {
			return fmt.Errorf("get organization: %w", err)
		}
		if ok, err := acceptsSession(ctx, r, org, method, sso, s.d.CrossOrganizationSSO); err != nil {
			return err
		} else if !ok {
			return fieldError(string(method), CodeLoginMethodNotAuthorized)
		}
		m, err := s.join(ctx, r, inv, u.ID, s.d.now())
		if err != nil {
			return err
		}
		out = &SignedIn{User: u, Organization: org, Membership: m}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
