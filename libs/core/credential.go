package core

import (
	"encoding/base32"
	"strings"

	"github.com/google/uuid"
)

// APIKeyScheme starts every generated API key: "tnv_" then the
// organization ID in [OrganizationBase32], "_", and the secret part.
const APIKeyScheme = "tnv_"

// organizationEncoding is the lower-case, unpadded base32 of the 16 bytes
// of an organization ID: 26 characters of [a-z2-7].
var organizationEncoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// organizationBase32Length is the length of an organization ID in
// [OrganizationBase32].
const organizationBase32Length = 26

// OrganizationBase32 returns org as 26 lower-case base32 characters, the
// form an API key carries it in.
func OrganizationBase32(org OrganizationID) string {
	u := org.UUID()
	return organizationEncoding.EncodeToString(u[:])
}

// APIKey returns the API key of org whose secret part is secret:
// "tnv_<org base32>_<secret>".
func APIKey(org OrganizationID, secret string) string {
	return APIKeyScheme + OrganizationBase32(org) + "_" + secret
}

// ScopedToken returns the routable form of a token of org, its canonical
// ID, ".", then token: invitation tokens and x402 payment links carry it,
// and customer portal tokens start with it.
func ScopedToken(org OrganizationID, token string) string {
	return org.String() + "." + token
}

// SplitScopedToken returns the organization and the token of a
// [ScopedToken]; ok is false when credential has not that form.
func SplitScopedToken(credential string) (org OrganizationID, token string, ok bool) {
	id, token, found := strings.Cut(credential, ".")
	if !found || len(id) != 36 || token == "" {
		return OrganizationID{}, "", false
	}
	u, err := uuid.Parse(id)
	if err != nil || u == uuid.Nil {
		return OrganizationID{}, "", false
	}
	return IDFromUUID[organizationKind](u), token, true
}

// OrganizationOf returns the organization a credential names in clear (an
// API key, or a [ScopedToken]: a portal token, an invitation, an x402
// payment token), without verifying it: the router routes on it, and the
// cell then verifies the credential, which must belong to that
// organization. ok is false for a credential naming none.
func OrganizationOf(credential string) (OrganizationID, bool) {
	if rest, found := strings.CutPrefix(credential, APIKeyScheme); found {
		enc, secret, found := strings.Cut(rest, "_")
		if !found || len(enc) != organizationBase32Length || secret == "" {
			return OrganizationID{}, false
		}
		b, err := organizationEncoding.DecodeString(enc)
		if err != nil || len(b) != 16 {
			return OrganizationID{}, false
		}
		u, err := uuid.FromBytes(b)
		if err != nil || u == uuid.Nil {
			return OrganizationID{}, false
		}
		return IDFromUUID[organizationKind](u), true
	}
	org, _, ok := SplitScopedToken(credential)
	return org, ok
}
