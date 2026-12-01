// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package router

import (
	"encoding/base32"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

// OrganizationHeader names the organization of a session request.
const OrganizationHeader = "X-Tanvo-Organization"

// apiKeyScheme starts every API key: "tnv_", the organization ID in
// lower-case unpadded base32 (26 characters), "_" and the secret.
const apiKeyScheme = "tnv_"

var organizationEncoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// OrganizationOf returns the ID of the organization a request names in
// clear, without verifying anything (cloud §5.3); the cell verifies the
// credential, which must belong to that organization. In order:
//
//   - the paths carrying it: provider webhooks
//     (/webhooks/{provider}/{org}/{connection}), x402 payment links
//     (/x402/invoice_payments/{org}.{token}) and file links
//     (/files/{org}/…, /blobs/{org}/…);
//   - the bearer credential: an API key, or a scoped token
//     ("<org id>.<rest>", such as a customer portal token);
//   - the organization header of a session;
//   - the state of an OAuth callback, a scoped token.
//
// ok is false for a request naming none, such as a sign-in.
func OrganizationOf(r *http.Request) (org string, ok bool) {
	p := r.URL.Path
	if rest, found := strings.CutPrefix(p, "/webhooks/"); found {
		if parts := strings.SplitN(rest, "/", 3); len(parts) == 3 {
			return canonical(parts[1])
		}
		return "", false
	}
	if rest, found := strings.CutPrefix(p, "/x402/invoice_payments/"); found {
		return scoped(rest)
	}
	for _, prefix := range []string{"/files/", "/blobs/"} {
		if rest, found := strings.CutPrefix(p, prefix); found {
			id, _, _ := strings.Cut(rest, "/")
			return canonical(id)
		}
	}
	if auth := r.Header.Get("Authorization"); len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") {
		if org, ok := credential(strings.TrimSpace(auth[7:])); ok {
			return org, true
		}
	}
	if h := r.Header.Get(OrganizationHeader); h != "" {
		return canonical(h)
	}
	if s := r.URL.Query().Get("state"); s != "" {
		return scoped(s)
	}
	return "", false
}

// credential returns the organization an API key or a scoped token names.
func credential(c string) (string, bool) {
	if rest, found := strings.CutPrefix(c, apiKeyScheme); found {
		enc, secret, found := strings.Cut(rest, "_")
		if !found || len(enc) != 26 || secret == "" {
			return "", false
		}
		b, err := organizationEncoding.DecodeString(enc)
		if err != nil || len(b) != 16 {
			return "", false
		}
		u, err := uuid.FromBytes(b)
		if err != nil || u == uuid.Nil {
			return "", false
		}
		return u.String(), true
	}
	return scoped(c)
}

// scoped returns the organization of "<org id>.<rest>".
func scoped(s string) (string, bool) {
	id, rest, found := strings.Cut(s, ".")
	if !found || rest == "" {
		return "", false
	}
	return canonical(id)
}

// canonical returns id as a canonical UUID, when it is one.
func canonical(id string) (string, bool) {
	if len(id) != 36 {
		return "", false
	}
	u, err := uuid.Parse(id)
	if err != nil || u == uuid.Nil {
		return "", false
	}
	return u.String(), true
}
