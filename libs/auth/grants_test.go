package auth

import (
	"context"
	"slices"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/access"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/permission"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// customRole creates a custom role of o holding perms.
func (e *env) customRole(o *organization.Organization, code string, perms ...permission.Permission) *access.Role {
	e.t.Helper()
	r, err := NewRoles(e.deps).Create(e.ctx, o.ID, core.UserID{}, RoleInput{Code: code, Name: code, Permissions: perms})
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

// memberWith creates an active membership of u in o with the roles ids.
func (e *env) memberWith(u *access.User, o *organization.Organization, ids ...core.RoleID) *access.Membership {
	e.t.Helper()
	m := access.NewMembership(core.NewID[core.MembershipID](e.deps.IDs), o.ID, u.ID, ids, e.clock.Now())
	e.tx(func(ctx context.Context, r port.Repos) error { return r.Memberships.Create(ctx, m) })
	return m
}

func TestRolesGrant(t *testing.T) {
	held := []permission.Permission{"roles:update", "roles:create", "customers:read", "customers:create", "addons:read"}
	tests := []struct {
		name   string
		source string
		held   []permission.Permission
		create []permission.Permission // creates a role with these when set
		update RoleUpdate
		code   string
	}{
		{name: "create with permissions held", source: "spec/services/roles/create_service_spec.rb:66", held: held, create: []permission.Permission{"customers:read"}},
		{name: "create with a permission not held", source: "spec/services/roles/create_service_spec.rb:74", held: held, create: []permission.Permission{"customers:read", "plans:read"}, code: access.CodeCannotGrantPermissions},
		{name: "add a permission held", source: "spec/services/roles/update_service_spec.rb:62", held: held, update: RoleUpdate{Permissions: &[]permission.Permission{"customers:read", "addons:read", "customers:create"}}},
		{name: "add a permission not held", source: "spec/services/roles/update_service_spec.rb:70", held: held, update: RoleUpdate{Permissions: &[]permission.Permission{"customers:read", "addons:read", "plans:read"}}, code: access.CodeCannotGrantPermissions},
		{name: "rename only", source: "spec/services/roles/update_service_spec.rb:88", held: held, update: RoleUpdate{Name: ptr("New Name")}},
		{name: "remove a permission of a role beyond the member", source: "spec/services/roles/update_service_spec.rb:99", held: []permission.Permission{"roles:update", "customers:read"}, update: RoleUpdate{Permissions: &[]permission.Permission{"customers:read"}}, code: access.CodeCannotGrantPermissions},
		{name: "rename a role beyond the member", source: "spec/services/roles/update_service_spec.rb:112", held: []permission.Permission{"roles:update", "customers:read"}, update: RoleUpdate{Name: ptr("New Name")}, code: access.CodeCannotGrantPermissions},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Log("source: " + tt.source)
			e := newEnv(t)
			o := e.org()
			actor := e.user("actor@hooli.com", "pw")
			e.memberWith(actor, o, e.customRole(o, "acting", tt.held...).ID)
			roles := NewRoles(e.deps)
			var err error
			if tt.create != nil {
				_, err = roles.Create(e.ctx, o.ID, actor.ID, RoleInput{Code: "developer", Name: "Developer", Permissions: tt.create})
			} else {
				target := e.customRole(o, "developer", "customers:read", "addons:read")
				_, err = roles.Update(e.ctx, o.ID, actor.ID, target.ID, tt.update)
			}
			if code(err) != tt.code {
				t.Errorf("code got = %q (%v), want = %q", code(err), err, tt.code)
			}
		})
	}
}

func TestRolesReservedName(t *testing.T) {
	t.Log("source: spec/models/role_spec.rb:108")
	e := newEnv(t)
	o := e.org()
	roles := NewRoles(e.deps)
	for _, name := range []string{"admin", "Finance", "MANAGER", "Admin\u00a0", "Ad\u200bmin", "\u00a0Finance"} {
		_, err := roles.Create(e.ctx, o.ID, core.UserID{}, RoleInput{Code: "custom", Name: name, Permissions: []permission.Permission{"addons:read"}})
		if fieldOf(err) != "name" || code(err) != core.CodeAlreadyExists {
			t.Errorf("create named %q got = %q on %q, want = %q on name", name, code(err), fieldOf(err), core.CodeAlreadyExists)
		}
	}
	// source: spec/models/role_spec.rb:116
	r := e.customRole(o, "custom", "addons:read")
	e.tx(func(ctx context.Context, rp port.Repos) error {
		r.Name = "Admin"
		return rp.Roles.Update(ctx, r)
	})
	if _, err := roles.Update(e.ctx, o.ID, core.UserID{}, r.ID, RoleUpdate{Name: ptr("Admin"), Description: ptr("kept")}); err != nil {
		t.Errorf("update keeping a reserved name got = %v, want = nil", err)
	}
	if _, err := roles.Update(e.ctx, o.ID, core.UserID{}, r.ID, RoleUpdate{Name: ptr("finance")}); fieldOf(err) != "name" {
		t.Errorf("rename to a reserved name got = %v, want = name error", err)
	}
}

func TestMembershipsGrant(t *testing.T) {
	tests := []struct {
		name   string
		source string
		before func(keys *access.Role, finance core.RoleID) []core.RoleID
		roles  func(keys, view *access.Role, finance core.RoleID) []core.RoleID
		self   bool
		code   string
	}{
		{
			name: "role with permissions not held", source: "spec/services/memberships/update_service_spec.rb:76",
			before: func(*access.Role, core.RoleID) []core.RoleID { return roleIDs(manager) },
			roles:  func(keys, _ *access.Role, _ core.RoleID) []core.RoleID { return []core.RoleID{keys.ID} },
			code:   access.CodeCannotGrantPermissions,
		},
		{
			name: "to themselves", source: "spec/services/memberships/update_service_spec.rb:95", self: true,
			roles: func(keys, _ *access.Role, finance core.RoleID) []core.RoleID { return []core.RoleID{keys.ID, finance} },
			code:  access.CodeCannotGrantPermissions,
		},
		{
			name: "keeps a role not held and adds one held", source: "spec/services/memberships/update_service_spec.rb:105",
			before: func(keys *access.Role, _ core.RoleID) []core.RoleID { return []core.RoleID{keys.ID} },
			roles:  func(keys, _ *access.Role, finance core.RoleID) []core.RoleID { return []core.RoleID{keys.ID, finance} },
		},
		{
			name: "role within their permissions", source: "spec/services/memberships/update_service_spec.rb:120",
			before: func(*access.Role, core.RoleID) []core.RoleID { return roleIDs(manager) },
			roles:  func(_, view *access.Role, _ core.RoleID) []core.RoleID { return []core.RoleID{view.ID} },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Log("source: " + tt.source)
			e := newEnv(t)
			o := e.org()
			e.member(e.user("admin@hooli.com", "pw"), o, admin)
			keys := e.customRole(o, "keys", "developers:keys:manage")
			view := e.customRole(o, "view", "organization:read")
			actor := e.user("actor@hooli.com", "pw")
			am := e.member(actor, o, finance)
			target := am
			if !tt.self {
				target = e.memberWith(e.user("target@hooli.com", "pw"), o, tt.before(keys, roleID(finance))...)
			}
			got, err := NewMemberships(e.deps).UpdateRoles(e.ctx, o.ID, actor.ID, target.ID, tt.roles(keys, view, roleID(finance)))
			if code(err) != tt.code {
				t.Fatalf("code got = %q (%v), want = %q", code(err), err, tt.code)
			}
			if want := access.NormalizeRoleIDs(tt.roles(keys, view, roleID(finance))); err == nil && !slices.Equal(access.NormalizeRoleIDs(got.RoleIDs), want) {
				t.Errorf("roles got = %v, want = %v", got.RoleIDs, want)
			}
		})
	}
}

func TestInvitesUpdateGrant(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		initial func(keys core.RoleID) []core.RoleID
		roles   func(keys core.RoleID) []core.RoleID
		code    string
	}{
		{
			name: "adds a role holding permissions not held", source: "spec/services/invites/update_service_spec.rb:57",
			initial: func(core.RoleID) []core.RoleID { return roleIDs(finance) },
			roles:   func(keys core.RoleID) []core.RoleID { return []core.RoleID{roleID(finance), keys} },
			code:    access.CodeCannotGrantPermissions,
		},
		{
			name: "keeps a role not held and removes another", source: "spec/services/invites/update_service_spec.rb:71",
			initial: func(keys core.RoleID) []core.RoleID { return []core.RoleID{roleID(finance), keys} },
			roles:   func(keys core.RoleID) []core.RoleID { return []core.RoleID{keys} },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Log("source: " + tt.source)
			e := newEnv(t)
			o := e.org()
			keys := e.customRole(o, "keys", "developers:keys:manage")
			actor := e.user("actor@hooli.com", "pw")
			e.member(actor, o, finance)
			inv, err := e.invites.Create(e.ctx, InviteRequest{OrganizationID: o.ID, Email: "x@hooli.com", RoleIDs: tt.initial(keys.ID)})
			if err != nil {
				t.Fatal(err)
			}
			_, err = e.invites.Update(e.ctx, o.ID, actor.ID, inv.Invite.ID, tt.roles(keys.ID))
			if code(err) != tt.code {
				t.Errorf("code got = %q (%v), want = %q", code(err), err, tt.code)
			}
		})
	}
}
