package port_test

import (
	"context"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/access"
	"github.com/tanvoxyz/tanvo/libs/core/memstore"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// membershipMap accepts memberships; the rest of the repository is not
// used.
type membershipMap struct {
	access.MembershipRepository
	n *int
}

func (m membershipMap) Create(context.Context, *access.Membership) error { *m.n++; return nil }
func (m membershipMap) Update(context.Context, *access.Membership) error { *m.n++; return nil }

func TestWithClaimsMemberships(t *testing.T) {
	ctx := t.Context()
	ids := core.UUIDv7Generator{}
	org, user := core.NewID[core.OrganizationID](ids), core.NewID[core.UserID](ids)
	for _, tt := range []struct {
		name   string
		revoke bool
		want   string
	}{
		{name: "an active membership is claimed", want: org.String()},
		{name: "a revoked membership is released", revoke: true, want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			claims := memstore.NewClaims()
			n := 0
			r := port.WithClaims(port.Repos{Claims: claims, Memberships: membershipMap{n: &n}})
			m := access.NewMembership(core.NewID[core.MembershipID](ids), org, user, []core.RoleID{access.BuiltInRoleID("admin")}, time.Now())
			if err := r.Memberships.Create(ctx, m); err != nil {
				t.Fatal(err)
			}
			if tt.revoke {
				m.Status = access.MembershipStatusRevoked
				if err := r.Memberships.Update(ctx, m); err != nil {
					t.Fatal(err)
				}
			}
			c := port.MembershipClaim(m)
			if got := claims.Owner(c.Kind, c.Key); got != tt.want {
				t.Errorf("claim owner got = %q, want = %q", got, tt.want)
			}
		})
	}
}
