package access

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/permission"
)

// Rule codes of roles (domain §5.3).
const (
	// CodeRoleAssignedToMembers: a custom role of an active membership
	// cannot be deleted (lago app/services/roles/destroy_service.rb:15).
	CodeRoleAssignedToMembers = "role_assigned_to_members"
	// CodePredefinedRole: built-in roles cannot be changed or deleted (lago
	// app/services/roles/destroy_service.rb:14, update_service.rb:15).
	CodePredefinedRole = "predefined_role"
)

// Role is a named set of permissions (domain §5.3). Built-in roles (admin,
// finance, manager) are shared by every organization: their
// OrganizationID is zero and their IDs are fixed ([BuiltInRoleID]). Custom
// roles belong to one organization.
type Role struct {
	// ID identifies the role.
	ID core.RoleID
	// OrganizationID owns a custom role; zero for built-in roles.
	OrganizationID core.OrganizationID
	// Code is unique per organization, ≤ 100 characters of [a-z0-9_], and
	// not a built-in code.
	Code string
	// Name is required, ≤ 100 characters, whitespace collapsed.
	Name string
	// Description is ≤ 255 characters.
	Description *string
	// Permissions are the permissions of a custom role: non-empty, sorted,
	// unique, every one in the catalog. Built-in roles leave it empty and
	// take theirs from package permission.
	Permissions []permission.Permission
	// CreatedAt is the creation instant.
	CreatedAt time.Time
	// UpdatedAt is the instant of the last change.
	UpdatedAt time.Time
}

// BuiltInRoleID returns the fixed identifier of a built-in role.
func BuiltInRoleID(r permission.BuiltInRole) core.RoleID {
	switch r {
	case permission.BuiltInRoleAdmin:
		return core.MustParseID[core.RoleID]("00000000-0000-7000-8000-000000000001")
	case permission.BuiltInRoleFinance:
		return core.MustParseID[core.RoleID]("00000000-0000-7000-8000-000000000002")
	case permission.BuiltInRoleManager:
		return core.MustParseID[core.RoleID]("00000000-0000-7000-8000-000000000003")
	default:
		return core.RoleID{}
	}
}

// BuiltInRoles returns the built-in roles, admin first.
func BuiltInRoles() []*Role {
	out := make([]*Role, 0, 3)
	for _, r := range permission.BuiltInRoleValues() {
		name := string(r)
		out = append(out, &Role{ID: BuiltInRoleID(r), Code: string(r), Name: strings.ToUpper(name[:1]) + name[1:]})
	}
	return out
}

// BuiltInRoleByID returns the built-in role with that ID.
func BuiltInRoleByID(id core.RoleID) (*Role, bool) {
	for _, r := range BuiltInRoles() {
		if r.ID == id {
			return r, true
		}
	}
	return nil, false
}

// NewCustomRole returns a custom role of org with a normalized name and
// sorted, deduplicated permissions.
func NewCustomRole(id core.RoleID, org core.OrganizationID, code, name string, perms []permission.Permission, now time.Time) *Role {
	return &Role{
		ID:             id,
		OrganizationID: org,
		Code:           code,
		Name:           NormalizeRoleName(name),
		Permissions:    NormalizePermissions(perms),
		CreatedAt:      now,
		UpdatedAt:      now,
	}
}

// NormalizeRoleName puts a role name in NFKC form, drops its invisible
// characters (Unicode Default_Ignorable_Code_Point), collapses its
// whitespace and trims it, so that a name like "Admin\u00a0" or
// "Admin\u034f" cannot pass for a reserved one.
//
// source: app/models/role.rb:53-59
func NormalizeRoleName(name string) string {
	name = strings.Map(func(r rune) rune {
		if defaultIgnorable(r) {
			return -1
		}
		return r
	}, norm.NFKC.String(name))
	return strings.Join(strings.Fields(name), " ")
}

// defaultIgnorable reports whether r has the Unicode
// Default_Ignorable_Code_Point property, derived as Unicode does: the
// other default ignorables, the format characters and the variation
// selectors, less white space, the interlinear annotation characters, the
// Egyptian format controls and the prepended concatenation marks.
func defaultIgnorable(r rune) bool {
	if unicode.Is(unicode.White_Space, r) || unicode.Is(unicode.Prepended_Concatenation_Mark, r) ||
		(r >= 0xFFF9 && r <= 0xFFFB) || (r >= 0x13430 && r <= 0x1343F) {
		return false
	}
	return unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) || unicode.Is(unicode.Cf, r) ||
		unicode.Is(unicode.Variation_Selector, r)
}

// ReservedRoleName reports whether name, normalized, is the name of a
// built-in role in any case: a custom role cannot take it when created or
// renamed, so that it never looks like the built-in one.
//
// source: app/models/role.rb:18-28
func ReservedRoleName(name string) bool {
	return permission.BuiltInRole(strings.ToLower(NormalizeRoleName(name))).Valid()
}

// CanGrantPermissions reports whether a member holding roles may grant ps,
// in a role they create or change: an admin may grant anything, others
// only permissions they hold.
//
// source: app/models/membership.rb:43-50
func CanGrantPermissions(roles []*Role, ps []permission.Permission) bool {
	if slices.ContainsFunc(roles, (*Role).Admin) {
		return true
	}
	for _, p := range ps {
		if !AnyGrants(roles, p) {
			return false
		}
	}
	return true
}

// CanGrantRoles reports whether a member holding roles may give grants to
// someone: an admin any role, others no admin role and only roles whose
// permissions they all hold.
//
// source: app/models/membership.rb:52-60
func CanGrantRoles(roles, grants []*Role) bool {
	if slices.ContainsFunc(roles, (*Role).Admin) {
		return true
	}
	for _, g := range grants {
		if g.Admin() || !CanGrantPermissions(roles, g.EffectivePermissions()) {
			return false
		}
	}
	return true
}

// NormalizePermissions returns perms sorted and without duplicates.
func NormalizePermissions(perms []permission.Permission) []permission.Permission {
	out := slices.Clone(perms)
	slices.Sort(out)
	return slices.Compact(out)
}

// BuiltIn returns the built-in role r is, if any.
func (r *Role) BuiltIn() (permission.BuiltInRole, bool) {
	b := permission.BuiltInRole(r.Code)
	if r.OrganizationID.IsZero() && b.Valid() {
		return b, true
	}
	return "", false
}

// Admin reports whether r is the built-in admin role.
func (r *Role) Admin() bool {
	b, ok := r.BuiltIn()
	return ok && b == permission.BuiltInRoleAdmin
}

// Grants reports whether r holds p.
func (r *Role) Grants(p permission.Permission) bool {
	if b, ok := r.BuiltIn(); ok {
		return b.Grants(p)
	}
	_, found := slices.BinarySearch(r.Permissions, p)
	return found
}

// EffectivePermissions returns the permissions r holds, sorted.
func (r *Role) EffectivePermissions() []permission.Permission {
	if b, ok := r.BuiltIn(); ok {
		return b.Permissions()
	}
	return slices.Clone(r.Permissions)
}

var roleCodePattern = regexp.MustCompile(`^[a-z0-9_]+$`)

// Validate checks the invariants of a custom role (domain §5.3). Built-in
// roles are always valid.
func (r *Role) Validate() error {
	if _, ok := r.BuiltIn(); ok {
		return nil
	}
	var v core.Validator
	v.Check(!r.OrganizationID.IsZero(), "organization_id", core.CodeRequired)
	if v.String("code", r.Code, 100) {
		if v.Check(roleCodePattern.MatchString(r.Code), "code", core.CodeInvalid) {
			v.Check(!permission.BuiltInRole(r.Code).Valid(), "code", core.CodeAlreadyExists)
		}
	}
	v.String("name", r.Name, 100)
	v.OptionalString("description", r.Description, 255)
	if v.Check(len(r.Permissions) > 0, "permissions", core.CodeRequired) {
		for _, p := range r.Permissions {
			if !v.Check(p.Valid(), "permissions", core.CodeInvalid) {
				break
			}
		}
		v.Check(slices.IsSorted(r.Permissions) && len(slices.Compact(slices.Clone(r.Permissions))) == len(r.Permissions), "permissions", core.CodeDuplicated)
	}
	return v.Err()
}

// CheckRoleUpdate refuses changes to built-in roles.
func CheckRoleUpdate(r *Role) error {
	if _, ok := r.BuiltIn(); ok {
		return core.NewRuleError(CodePredefinedRole, "built-in roles cannot be changed")
	}
	return nil
}

// CheckRoleDeletion refuses deleting a built-in role or a custom role of
// activeMemberships active memberships; revoked memberships do not count.
func CheckRoleDeletion(r *Role, activeMemberships int) error {
	if err := CheckRoleUpdate(r); err != nil {
		return err
	}
	if activeMemberships > 0 {
		return core.NewRuleError(CodeRoleAssignedToMembers, "the role is assigned to members")
	}
	return nil
}

// AnyGrants reports whether one of roles holds p: a membership holds the
// union of its roles' permissions (lago Membership#permissions_hash,
// app/models/membership.rb:33-41).
func AnyGrants(roles []*Role, p permission.Permission) bool {
	return slices.ContainsFunc(roles, func(r *Role) bool { return r.Grants(p) })
}

// UnionPermissions returns the sorted union of the permissions roles hold.
func UnionPermissions(roles []*Role) []permission.Permission {
	var out []permission.Permission
	for _, r := range roles {
		out = append(out, r.EffectivePermissions()...)
	}
	return NormalizePermissions(out)
}
