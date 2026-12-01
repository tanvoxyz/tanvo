package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core/access"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
)

// sessionEnv returns an env whose sessions follow cfg, and a stored user.
func sessionEnv(t *testing.T, cfg SessionConfig) (*env, *Sessions, *access.User) {
	t.Helper()
	e := newEnv(t)
	return e, mustSessions(t, e.deps, cfg), e.user("session@example.com", "")
}

func TestSessions(t *testing.T) {
	cfg := SessionConfig{Lifetime: 48 * time.Hour, IdleTimeout: 2 * time.Hour, TouchInterval: time.Minute}
	tests := []struct {
		name string
		step func(t *testing.T, e *env, s *Sessions, user *access.User, sess *Session, refresh string)
		ok   bool
	}{
		{name: "fresh session", ok: true},
		{name: "refreshed within the idle timeout", step: func(t *testing.T, e *env, s *Sessions, _ *access.User, _ *Session, refresh string) {
			for range 30 {
				e.clock.Advance(time.Hour)
				if _, _, err := s.Refresh(t.Context(), refresh); err != nil {
					t.Fatal(err)
				}
			}
		}, ok: true},
		{name: "idle timeout", step: func(_ *testing.T, e *env, _ *Sessions, _ *access.User, _ *Session, _ string) {
			e.clock.Advance(2 * time.Hour)
		}},
		{name: "absolute lifetime", step: func(t *testing.T, e *env, s *Sessions, _ *access.User, _ *Session, refresh string) {
			for range 48 {
				e.clock.Advance(time.Hour)
				_, _, _ = s.Refresh(t.Context(), refresh)
			}
		}},
		{name: "revoked", step: func(t *testing.T, _ *env, s *Sessions, _ *access.User, sess *Session, _ string) {
			if err := s.Revoke(t.Context(), sess.ID); err != nil {
				t.Fatal(err)
			}
			if err := s.Revoke(t.Context(), sess.ID); err != nil {
				t.Fatalf("Revoke() again error got = %v, want = nil", err)
			}
		}},
		{name: "all user sessions revoked", step: func(t *testing.T, _ *env, s *Sessions, user *access.User, _ *Session, _ string) {
			if err := s.RevokeUser(t.Context(), user.ID, SessionID{}); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, s, user := sessionEnv(t, cfg)
			refresh, at, sess, err := s.Issue(t.Context(), user.ID, organization.AuthenticationMethodEmailPassword, access.SSOClaims{}, SessionMeta{UserAgent: "ua", IP: "127.0.0.1"})
			if err != nil {
				t.Fatal(err)
			}
			if string(sess.TokenHash) == refresh || len(sess.TokenHash) != 32 {
				t.Fatal("refresh token stored in clear")
			}
			if at.Token == "" || !at.ExpiresAt.Equal(e.clock.Now().Add(DefaultAccessTokenTTL)) {
				t.Fatalf("access token got = %+v, want = one valid for %s", at, DefaultAccessTokenTTL)
			}
			if tt.step != nil {
				tt.step(t, e, s, user, sess, refresh)
			}
			got, at2, err := s.Refresh(t.Context(), refresh)
			if (err == nil) != tt.ok {
				t.Fatalf("Refresh() got = %v, want ok = %v", err, tt.ok)
			}
			if err != nil && !errors.Is(err, ErrUnauthenticated) {
				t.Errorf("Refresh() got = %v, want = ErrUnauthenticated", err)
			}
			if err != nil {
				return
			}
			if got.UserID != user.ID || got.Method != organization.AuthenticationMethodEmailPassword || got.UserAgent != "ua" {
				t.Errorf("Refresh() session = %+v", got)
			}
			auth, err := s.Authenticate(t.Context(), at2.Token)
			if err != nil || auth.ID != sess.ID || auth.UserID != user.ID || auth.Method != sess.Method {
				t.Errorf("Authenticate() got = %+v, %v, want = session %s", auth, err, sess.ID)
			}
		})
	}
	t.Run("access token denied after revocation", func(t *testing.T) {
		e, s, user := sessionEnv(t, cfg)
		_, at, sess, _ := s.Issue(t.Context(), user.ID, organization.AuthenticationMethodGoogleOAuth, access.SSOClaims{}, SessionMeta{})
		if _, err := s.Authenticate(t.Context(), at.Token); err != nil {
			t.Fatal(err)
		}
		if err := s.Revoke(t.Context(), sess.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Authenticate(t.Context(), at.Token); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("Authenticate() after Revoke got = %v, want = ErrUnauthenticated", err)
		}
		e.clock.Advance(DefaultAccessTokenTTL)
		if _, err := s.Authenticate(t.Context(), at.Token); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("Authenticate() of an expired token got = %v, want = ErrUnauthenticated", err)
		}
	})
	t.Run("access token expires", func(t *testing.T) {
		e, s, user := sessionEnv(t, cfg)
		_, at, _, _ := s.Issue(t.Context(), user.ID, organization.AuthenticationMethodGoogleOAuth, access.SSOClaims{}, SessionMeta{})
		e.clock.Advance(DefaultAccessTokenTTL - time.Second)
		if _, err := s.Authenticate(t.Context(), at.Token); err != nil {
			t.Fatalf("Authenticate() before expiry got = %v, want = nil", err)
		}
		e.clock.Advance(time.Second)
		if _, err := s.Authenticate(t.Context(), at.Token); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("Authenticate() at expiry got = %v, want = ErrUnauthenticated", err)
		}
	})
	t.Run("unknown user", func(t *testing.T) {
		_, s, _ := sessionEnv(t, cfg)
		other := newEnv(t).user("other@example.com", "")
		if _, _, _, err := s.Issue(t.Context(), other.ID, organization.AuthenticationMethodOkta, access.SSOClaims{}, SessionMeta{}); err == nil {
			t.Error("Issue() of an unknown user error got = nil, want = not found")
		}
	})
	t.Run("touch is throttled", func(t *testing.T) {
		e, s, user := sessionEnv(t, cfg)
		refresh, _, sess, _ := s.Issue(t.Context(), user.ID, organization.AuthenticationMethodGoogleOAuth, access.SSOClaims{}, SessionMeta{})
		e.clock.Advance(30 * time.Second)
		if _, _, err := s.Refresh(t.Context(), refresh); err != nil {
			t.Fatal(err)
		}
		got := e.session(sess.TokenHash)
		if !got.LastSeenAt.Equal(sess.CreatedAt) {
			t.Errorf("last_seen_at got = %s, want = unchanged within the touch interval", got.LastSeenAt)
		}
		e.clock.Advance(time.Minute)
		_, _, _ = s.Refresh(t.Context(), refresh)
		got = e.session(sess.TokenHash)
		if !got.LastSeenAt.Equal(e.clock.Now()) {
			t.Errorf("last_seen_at got = %s, want = %s", got.LastSeenAt, e.clock.Now())
		}
	})
	t.Run("revoke user keeps one session", func(t *testing.T) {
		_, s, user := sessionEnv(t, cfg)
		r1, a1, _, _ := s.Issue(t.Context(), user.ID, organization.AuthenticationMethodGoogleOAuth, access.SSOClaims{}, SessionMeta{})
		r2, a2, keep, _ := s.Issue(t.Context(), user.ID, organization.AuthenticationMethodGoogleOAuth, access.SSOClaims{}, SessionMeta{})
		if err := s.RevokeUser(t.Context(), user.ID, keep.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Authenticate(t.Context(), a1.Token); err == nil {
			t.Error("Authenticate() of a revoked session got = nil, want = ErrUnauthenticated")
		}
		if _, _, err := s.Refresh(t.Context(), r1); err == nil {
			t.Error("Refresh() of a revoked session got = nil, want = ErrUnauthenticated")
		}
		if _, err := s.Authenticate(t.Context(), a2.Token); err != nil {
			t.Errorf("Authenticate() of the kept session got = %v, want = nil", err)
		}
		if _, _, err := s.Refresh(t.Context(), r2); err != nil {
			t.Errorf("Refresh() of the kept session got = %v, want = nil", err)
		}
	})
	t.Run("unknown and empty tokens", func(t *testing.T) {
		_, s, _ := sessionEnv(t, cfg)
		for _, tok := range []string{"", "nope", "a.b"} {
			if _, err := s.Authenticate(t.Context(), tok); !errors.Is(err, ErrUnauthenticated) {
				t.Errorf("Authenticate(%q) got = %v, want = ErrUnauthenticated", tok, err)
			}
			if _, _, err := s.Refresh(t.Context(), tok); !errors.Is(err, ErrUnauthenticated) {
				t.Errorf("Refresh(%q) got = %v, want = ErrUnauthenticated", tok, err)
			}
		}
		if err := s.Revoke(t.Context(), SessionID{}); err != nil {
			t.Errorf("Revoke(unknown) got = %v, want = nil", err)
		}
	})
	t.Run("another process's key does not verify", func(t *testing.T) {
		e, s, user := sessionEnv(t, cfg)
		_, at, _, _ := s.Issue(t.Context(), user.ID, organization.AuthenticationMethodGoogleOAuth, access.SSOClaims{}, SessionMeta{})
		other := mustSessions(t, e.deps, cfg)
		if _, err := other.Authenticate(t.Context(), at.Token); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("Authenticate() with another key got = %v, want = ErrUnauthenticated", err)
		}
	})
	t.Run("purge", func(t *testing.T) {
		e, s, user := sessionEnv(t, cfg)
		_, _, _, _ = s.Issue(t.Context(), user.ID, organization.AuthenticationMethodGoogleOAuth, access.SSOClaims{}, SessionMeta{})
		e.clock.Advance(49 * time.Hour)
		_, _, _, _ = s.Issue(t.Context(), user.ID, organization.AuthenticationMethodGoogleOAuth, access.SSOClaims{}, SessionMeta{})
		sessions, states, err := s.Purge(t.Context(), 0)
		if err != nil || sessions != 1 || states != 0 {
			t.Errorf("Purge() got = %d, %d, %v, want = 1, 0, nil", sessions, states, err)
		}
	})
}
