// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package tokens_test

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tanvoxyz/tanvo/ee/cloud/tokens"
	accessv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1"
	celladminv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/celladmin/v1"
)

var now = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func clock() time.Time { return now }

func key(t *testing.T, id string, b byte) tokens.PrivateKey {
	t.Helper()
	k, err := tokens.ParsePrivateKey(id + ":" + base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat(string(rune(b)), 32))))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// accessToken signs an access token the way libs/auth does.
func accessToken(k tokens.PrivateKey, version int32, user string, exp time.Time) string {
	claims, _ := proto.MarshalOptions{Deterministic: true}.Marshal(accessv1.AccessTokenClaims_builder{
		Version: new(version), KeyId: new(k.ID), SessionId: new("s1"), UserId: new(user), Method: new("email_password"),
		IssuedAt: timestamppb.New(now.Add(-time.Minute)), ExpiresAt: timestamppb.New(exp),
	}.Build())
	sig := ed25519.Sign(k.Key, append([]byte("tanvo.access_token.v1."), claims...))
	return base64.RawURLEncoding.EncodeToString(claims) + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestAccessVerifier(t *testing.T) {
	k, other := key(t, "id1", 'a'), key(t, "id1", 'b')
	keys, err := tokens.ParsePublicKeys(" " + k.Public() + ", ")
	if err != nil {
		t.Fatal(err)
	}
	v := tokens.NewAccessVerifier(keys, clock)
	for _, tt := range []struct {
		name  string
		token string
		user  string
	}{
		{name: "valid", token: accessToken(k, 1, "u1", now.Add(time.Minute)), user: "u1"},
		{name: "expired", token: accessToken(k, 1, "u1", now)},
		{name: "another key", token: accessToken(other, 1, "u1", now.Add(time.Minute))},
		{name: "another version", token: accessToken(k, 2, "u1", now.Add(time.Minute))},
		{name: "no user", token: accessToken(k, 1, "", now.Add(time.Minute))},
		{name: "garbage", token: "a.b.c"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, err := v.Verify(tt.token)
			if tt.user == "" {
				if !errors.Is(err, tokens.ErrUnauthenticated) {
					t.Errorf("Verify() got = %v, want = ErrUnauthenticated", err)
				}
				return
			}
			if err != nil || m.UserID != tt.user || m.SessionID != "s1" {
				t.Errorf("Verify() got = %+v (%v), want = user %s", m, err, tt.user)
			}
		})
	}
}

func TestSignerCellAdmin(t *testing.T) {
	k := key(t, "cp1", 'c')
	tok, err := tokens.NewSigner(k, "control-plane", clock).CellAdmin("fra-1")
	if err != nil {
		t.Fatal(err)
	}
	p, s, _ := strings.Cut(tok, ".")
	claims, _ := base64.RawURLEncoding.DecodeString(p)
	sig, _ := base64.RawURLEncoding.DecodeString(s)
	pub, _ := k.Key.Public().(ed25519.PublicKey)
	if !ed25519.Verify(pub, append([]byte("tanvo.cell_admin_token.v1."), claims...), sig) {
		t.Fatal("signature got = invalid, want = valid")
	}
	var msg celladminv1.CellAdminTokenClaims
	if err := proto.Unmarshal(claims, &msg); err != nil {
		t.Fatal(err)
	}
	if msg.GetCellId() != "fra-1" || msg.GetKeyId() != "cp1" || msg.GetSubject() != "control-plane" || msg.GetVersion() != 1 ||
		!msg.GetExpiresAt().AsTime().Equal(now.Add(tokens.CellAdminTTL)) {
		t.Errorf("claims got = %v, want = fra-1 by cp1 for 5 minutes", &msg)
	}
}

func TestStatic(t *testing.T) {
	tok := strings.Repeat("r", 32)
	st, err := tokens.ParseStatic("router:fra:" + tok + ", cell:fra-1:" + strings.Repeat("c", 32) + ",operator:ops:" + strings.Repeat("o", 40))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		token string
		role  tokens.Role
		ok    bool
		cell  bool
	}{
		{token: tok, role: tokens.RoleRouter, ok: true},
		{token: strings.Repeat("c", 32), role: tokens.RoleCell, ok: true, cell: true},
		{token: strings.Repeat("o", 40), role: tokens.RoleOperator, ok: true, cell: true},
		{token: "unknown"},
	} {
		c, ok := st.Lookup(tt.token)
		if ok != tt.ok || c.Role != tt.role || c.Allows(tokens.RoleCell) != tt.cell {
			t.Errorf("Lookup(%.4s…) got = %+v %v, want = %s %v", tt.token, c, ok, tt.role, tt.ok)
		}
	}
	for _, bad := range []string{"router:fra", "admin:x:" + tok, "cell:x:short", "cell:a:" + tok + ",cell:b:" + tok} {
		if _, err := tokens.ParseStatic(bad); err == nil {
			t.Errorf("ParseStatic(%q) got = nil, want = an error", bad)
		}
	}
}
