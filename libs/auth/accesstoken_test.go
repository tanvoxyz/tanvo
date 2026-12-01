package auth

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/access"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
)

func testAccessKey(t *testing.T, id string) ServiceTokenKey {
	t.Helper()
	k, err := GenerateServiceTokenKey(rand.Reader, id)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestAccessTokens(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC)}
	ids := core.UUIDv7Generator{}
	k1, k2 := testAccessKey(t, "k1"), testAccessKey(t, "k2")
	sess := &Session{
		ID: core.NewID[SessionID](ids), UserID: core.NewID[core.UserID](ids),
		Method: organization.AuthenticationMethodEmailPassword, ExpiresAt: clock.Now().Add(time.Hour),
	}
	ssoOrg := core.NewID[core.OrganizationID](ids)
	ssoSess := *sess
	ssoSess.Method = organization.AuthenticationMethodOkta
	ssoSess.SSO = access.SSOClaims{OrganizationID: ssoOrg, Issuer: "https://okta.example.com"}

	signer, err := NewAccessTokens(AccessTokenConfig{Keys: []ServiceTokenKey{k1, k2}}, clock)
	if err != nil {
		t.Fatal(err)
	}
	rotated, _ := NewAccessTokens(AccessTokenConfig{Keys: []ServiceTokenKey{k2, k1}}, clock)
	verifier, _ := NewAccessTokens(AccessTokenConfig{PublicKeys: []ServiceTokenPublicKey{k1.Public()}}, clock)
	stranger, _ := NewAccessTokens(AccessTokenConfig{Keys: []ServiceTokenKey{testAccessKey(t, "k1")}}, clock)

	tok, c, err := signer.Issue(sess)
	if err != nil {
		t.Fatal(err)
	}
	if c.KeyID != "k1" || !c.ExpiresAt.Equal(clock.Now().Add(DefaultAccessTokenTTL)) {
		t.Errorf("Issue() claims got = %+v, want = key k1 valid %s", c, DefaultAccessTokenTTL)
	}
	ssoTok, _, err := signer.Issue(&ssoSess)
	if err != nil {
		t.Fatal(err)
	}
	short := *sess
	short.ExpiresAt = clock.Now().Add(time.Minute)
	_, sc, _ := signer.Issue(&short)
	if !sc.ExpiresAt.Equal(short.ExpiresAt) {
		t.Errorf("Issue() expiry got = %s, want = the session's %s", sc.ExpiresAt, short.ExpiresAt)
	}
	claims, sig, _ := strings.Cut(tok, ".")
	tampered := claims + "." + base64.RawURLEncoding.EncodeToString(append([]byte{1}, []byte(sig)[1:]...))

	for _, tt := range []struct {
		name  string
		t     *AccessTokens
		token string
		ok    bool
	}{
		{"signer", signer, tok, true},
		{"rotated keys verify the old key", rotated, tok, true},
		{"public key only", verifier, tok, true},
		{"single sign-on", signer, ssoTok, true},
		{"another key with the same id", stranger, tok, false},
		{"tampered signature", signer, tampered, false},
		{"no separator", signer, claims, false},
		{"bad base64", signer, "!!.!!", false},
		{"empty", signer, "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.t.Verify(tt.token)
			if (err == nil) != tt.ok {
				t.Fatalf("Verify() got = %v, want ok = %v", err, tt.ok)
			}
			if err != nil && !errors.Is(err, ErrUnauthenticated) {
				t.Errorf("Verify() got = %v, want = ErrUnauthenticated", err)
			}
			if err == nil && (got.SessionID != sess.ID || got.UserID != sess.UserID) {
				t.Errorf("Verify() got = %+v, want = session %s", got, sess.ID)
			}
		})
	}
	t.Run("single sign-on claims survive", func(t *testing.T) {
		got, err := verifier.Verify(ssoTok)
		if err != nil || got.SSO != ssoSess.SSO || got.Method != organization.AuthenticationMethodOkta {
			t.Errorf("Verify() got = %+v, %v, want = sso %+v", got, err, ssoSess.SSO)
		}
	})
	t.Run("verifier cannot issue", func(t *testing.T) {
		if verifier.CanIssue() {
			t.Error("CanIssue() got = true, want = false")
		}
		if _, _, err := verifier.Issue(sess); err == nil {
			t.Error("Issue() got = nil, want = no signing key")
		}
	})
	t.Run("expiry", func(t *testing.T) {
		long, _, _ := signer.IssueFor(sess, 30*time.Minute)
		clock.Advance(DefaultAccessTokenTTL)
		if _, err := signer.Verify(tok); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("Verify() of an expired token got = %v, want = ErrUnauthenticated", err)
		}
		if _, err := signer.Verify(long); err != nil {
			t.Errorf("Verify() of a longer token got = %v, want = nil", err)
		}
	})
	t.Run("config", func(t *testing.T) {
		for _, cfg := range []AccessTokenConfig{
			{},
			{Keys: []ServiceTokenKey{k1, k1}},
			{Keys: []ServiceTokenKey{k1}, PublicKeys: []ServiceTokenPublicKey{k1.Public()}},
			{Keys: []ServiceTokenKey{{ID: "bad id", PrivateKey: k1.PrivateKey}}},
			{PublicKeys: []ServiceTokenPublicKey{{ID: "k", PublicKey: []byte{1}}}},
		} {
			if _, err := NewAccessTokens(cfg, clock); err == nil {
				t.Errorf("NewAccessTokens(%d keys, %d public keys) got = nil, want = error", len(cfg.Keys), len(cfg.PublicKeys))
			}
		}
	})
}
