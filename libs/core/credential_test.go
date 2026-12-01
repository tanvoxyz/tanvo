package core_test

import (
	"strings"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core"
)

func TestOrganizationOf(t *testing.T) {
	org := core.MustParseID[core.OrganizationID]("0192f5d8-8c4e-7a3b-9f1d-2c6b8e0a4d71")
	key := core.APIKey(org, "s3cr3t-Part_x")
	for _, tt := range []struct {
		name       string
		credential string
		want       core.OrganizationID
		ok         bool
	}{
		{"api key", key, org, true},
		{"scoped token", core.ScopedToken(org, "abc"), org, true},
		{"portal token", core.ScopedToken(org, "payload.mac"), org, true},
		{"api key without secret", core.APIKeyScheme + core.OrganizationBase32(org) + "_", core.OrganizationID{}, false},
		{"api key with a short organization", "tnv_abc_secret", core.OrganizationID{}, false},
		{"api key with bad base32", "tnv_" + strings.Repeat("1", 26) + "_secret", core.OrganizationID{}, false},
		{"nil organization", core.ScopedToken(core.OrganizationID{}, "abc"), core.OrganizationID{}, false},
		{"scoped token without token", org.String() + ".", core.OrganizationID{}, false},
		{"random", "Zm9vYmFyYmF6", core.OrganizationID{}, false},
		{"empty", "", core.OrganizationID{}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := core.OrganizationOf(tt.credential)
			if got != tt.want || ok != tt.ok {
				t.Errorf("OrganizationOf(%q) got = %v, %v, want = %v, %v", tt.credential, got, ok, tt.want, tt.ok)
			}
		})
	}
	if got := len(core.OrganizationBase32(org)); got != 26 {
		t.Errorf("len(OrganizationBase32) got = %d, want = 26", got)
	}
	if _, tok, ok := core.SplitScopedToken(core.ScopedToken(org, "a.b")); !ok || tok != "a.b" {
		t.Errorf("SplitScopedToken() token got = %q, %v, want = %q, true", tok, ok, "a.b")
	}
}
