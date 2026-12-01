package auth

import (
	"crypto/rand"
	"testing"
	"time"
)

func TestCellAdminTokens(t *testing.T) {
	clock := &testClock{t: time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC)}
	key, err := GenerateServiceTokenKey(rand.Reader, "cp1")
	if err != nil {
		t.Fatal(err)
	}
	other, err := GenerateServiceTokenKey(rand.Reader, "cp1")
	if err != nil {
		t.Fatal(err)
	}
	signer, err := NewCellAdminSigner("fra-1", key, clock)
	if err != nil {
		t.Fatal(err)
	}
	forger, err := NewCellAdminSigner("fra-1", other, clock)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := NewCellAdminTokens("fra-1", []ServiceTokenPublicKey{key.Public()}, clock)
	if err != nil {
		t.Fatal(err)
	}
	issue := func(s *CellAdminTokens, cell string) string {
		tok, _, err := s.Issue(cell, "control-plane", time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	for _, tt := range []struct {
		name    string
		token   string
		advance time.Duration
		ok      bool
	}{
		{name: "this cell", token: issue(signer, "fra-1"), ok: true},
		{name: "any cell", token: issue(signer, ""), ok: true},
		{name: "another cell", token: issue(signer, "fra-2")},
		{name: "another key", token: issue(forger, "fra-1")},
		{name: "expired", token: issue(signer, "fra-1"), advance: time.Minute},
		{name: "malformed", token: "abc"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := &testClock{t: clock.Now().Add(tt.advance)}
			v := *verifier
			v.clock = c
			got, err := v.Verify(tt.token)
			if (err == nil) != tt.ok {
				t.Fatalf("Verify() error got = %v, want ok = %t", err, tt.ok)
			}
			if tt.ok && got.Subject != "control-plane" {
				t.Errorf("subject got = %q, want = control-plane", got.Subject)
			}
		})
	}
	if _, _, err := verifier.Issue("", "x", 0); err == nil {
		t.Error("Issue() without a signing key got = nil, want = an error")
	}
}
