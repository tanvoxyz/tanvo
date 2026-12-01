package auth

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/access"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// SessionID identifies a session.
type SessionID = core.SessionID

// Session is a signed-in user's session (domain §5.7), stored in the
// access repositories ([port.Repos.Sessions]) under the hash of its
// refresh token. The organization is chosen per request and checked by
// [Authorizer.UserPrincipal].
type Session = access.Session

// SessionConfig bounds session validity.
type SessionConfig struct {
	// Lifetime is the absolute validity from sign-in.
	Lifetime time.Duration
	// IdleTimeout ends a session not refreshed for that long; 0 disables
	// it.
	IdleTimeout time.Duration
	// TouchInterval is the minimum delay between two last_seen_at writes.
	TouchInterval time.Duration
}

// DefaultSessionConfig returns 14 days of lifetime, a 24-hour idle timeout
// and a one-minute touch interval.
func DefaultSessionConfig() SessionConfig {
	return SessionConfig{Lifetime: 14 * 24 * time.Hour, IdleTimeout: 24 * time.Hour, TouchInterval: time.Minute}
}

// SessionMeta describes the client opening a session. apps/server fills it
// from the request, parsing the user agent into Browser, OS and
// DeviceType (lago Utils::DeviceInfo).
type SessionMeta struct {
	// UserAgent is the client's user agent; empty skips device tracking.
	UserAgent string
	// IP is the client's address.
	IP string
	// Browser is the browser name and version, if known.
	Browser string
	// OS is the operating system, if known.
	OS string
	// DeviceType is the kind of device (desktop, smartphone, …), if known.
	DeviceType string
}

// AccessToken is an access token of a session and its expiry.
type AccessToken struct {
	// Token is the signed token, sent as the bearer credential.
	Token string
	// ExpiresAt is the end of its validity.
	ExpiresAt time.Time
}

// Sessions issues, refreshes, authenticates and revokes sessions (cloud
// §4.1). A session has two credentials: the refresh token, opaque and
// stored hashed, which only [Sessions.Refresh] reads; and short-lived
// access tokens ([AccessTokens]), which [Sessions.Authenticate] verifies
// offline, checking only the deny list of revoked sessions.
type Sessions struct {
	d       Deps
	cfg     SessionConfig
	tokens  *AccessTokens
	revoked port.RevokedSessions
}

// NewSessions returns the session service over d's repositories, issuing
// and verifying access tokens with tokens and denying the sessions of
// revoked. A nil tokens signs with a key generated for this process, and
// a nil revoked keeps the deny list in the process; both suit tests and
// single-process installations only.
func NewSessions(d Deps, cfg SessionConfig, tokens *AccessTokens, revoked port.RevokedSessions) (*Sessions, error) {
	if tokens == nil {
		_, priv, err := ed25519.GenerateKey(d.Rand)
		if err != nil {
			return nil, fmt.Errorf("sessions: generate an access token key: %w", err)
		}
		if tokens, err = NewAccessTokens(AccessTokenConfig{Keys: []ServiceTokenKey{{ID: "process", PrivateKey: priv}}}, d.Clock); err != nil {
			return nil, err
		}
	}
	if revoked == nil {
		revoked = NewRevokedSessions(d.Clock, nil)
	}
	return &Sessions{d: d, cfg: cfg, tokens: tokens, revoked: revoked}, nil
}

// AccessTokens returns the access token service.
func (s *Sessions) AccessTokens() *AccessTokens { return s.tokens }

// Issue opens a session of user signed in with method, bound by sso for
// a single sign-on method, and returns its refresh token, which is never
// stored, and a first access token.
func (s *Sessions) Issue(ctx context.Context, user core.UserID, method organization.AuthenticationMethod, sso access.SSOClaims, meta SessionMeta) (string, AccessToken, *Session, error) {
	token, err := NewSecret(s.d.Rand, secretBytes)
	if err != nil {
		return "", AccessToken{}, nil, fmt.Errorf("issue session: %w", err)
	}
	now := s.d.now()
	sess := &Session{
		ID: core.NewID[SessionID](s.d.IDs), UserID: user, TokenHash: HashSecret(token), Method: method,
		UserAgent: meta.UserAgent, IP: meta.IP, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(s.cfg.Lifetime),
		SSO: sso,
	}
	if err := sess.Validate(); err != nil {
		return "", AccessToken{}, nil, fmt.Errorf("issue session: %w", err)
	}
	at, err := s.access(sess)
	if err != nil {
		return "", AccessToken{}, nil, fmt.Errorf("issue session: %w", err)
	}
	if err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error { return r.Sessions.Create(ctx, sess) }); err != nil {
		return "", AccessToken{}, nil, fmt.Errorf("issue session: %w", err)
	}
	return token, at, sess, nil
}

func (s *Sessions) access(sess *Session) (AccessToken, error) {
	tok, c, err := s.tokens.Issue(sess)
	if err != nil {
		return AccessToken{}, err
	}
	return AccessToken{Token: tok, ExpiresAt: c.ExpiresAt}, nil
}

// Refresh returns a new access token of the session of the refresh token,
// recording its use; an unknown, expired, idle or revoked session fails
// with [ErrUnauthenticated]. It is the only read of the sessions table on
// the request path.
func (s *Sessions) Refresh(ctx context.Context, refresh string) (*Session, AccessToken, error) {
	if refresh == "" {
		return nil, AccessToken{}, ErrUnauthenticated
	}
	var sess *Session
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		var err error
		sess, err = r.Sessions.GetByTokenHash(ctx, HashSecret(refresh))
		if errors.Is(err, core.ErrNotFound) {
			return ErrUnauthenticated
		}
		if err != nil {
			return fmt.Errorf("refresh session: %w", err)
		}
		now := s.d.now()
		if !sess.Valid(now, s.cfg.IdleTimeout) {
			return ErrUnauthenticated
		}
		if now.Sub(sess.LastSeenAt) >= s.cfg.TouchInterval {
			if err := r.Sessions.Touch(ctx, sess.ID, now); err != nil {
				return fmt.Errorf("touch session: %w", err)
			}
			sess.LastSeenAt = now
		}
		return nil
	})
	if err != nil {
		return nil, AccessToken{}, err
	}
	at, err := s.access(sess)
	if err != nil {
		return nil, AccessToken{}, fmt.Errorf("refresh session: %w", err)
	}
	return sess, at, nil
}

// Authenticate returns the session of an access token, verified offline:
// a token that does not verify, has expired or whose session was revoked
// fails with [ErrUnauthenticated]. The session carries the claims of the
// token only (no token hash, device or last use).
func (s *Sessions) Authenticate(ctx context.Context, token string) (*Session, error) {
	if token == "" {
		return nil, ErrUnauthenticated
	}
	c, err := s.tokens.Verify(token)
	if err != nil {
		return nil, err
	}
	if s.revoked.Revoked(ctx, c.SessionID) {
		return nil, ErrUnauthenticated
	}
	return c.Session(), nil
}

// Revoke ends the session id (sign-out): its refresh token stops working
// at once, and its access tokens are denied until they expire. An
// unknown or already revoked session succeeds.
func (s *Sessions) Revoke(ctx context.Context, id SessionID) error {
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		err := r.Sessions.Revoke(ctx, id, s.d.now())
		if errors.Is(err, core.ErrNotFound) {
			return nil
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return s.deny(ctx, id)
}

// RevokeUser ends every session of user except keep (zero ends all).
func (s *Sessions) RevokeUser(ctx context.Context, user core.UserID, keep SessionID) error {
	var ids []SessionID
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		var err error
		ids, err = r.Sessions.RevokeByUser(ctx, user, keep, s.d.now())
		return err
	})
	if err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	return s.deny(ctx, ids...)
}

// deny puts ids on the deny list until every access token issued for
// them before now has expired.
func (s *Sessions) deny(ctx context.Context, ids ...SessionID) error {
	if err := s.revoked.Revoke(ctx, s.d.now().Add(s.tokens.TTL()+time.Second), ids...); err != nil {
		return fmt.Errorf("deny revoked sessions: %w", err)
	}
	return nil
}

// Purge deletes the sessions that expired or were revoked before now
// minus retain, and the expired sign-in states; it returns how many
// sessions and states it removed. apps/server runs it periodically. Lago
// has no purge because its JWT sessions are not stored; Tanvo's sessions
// are, so they must be removed.
func (s *Sessions) Purge(ctx context.Context, retain time.Duration) (sessions, states int, err error) {
	now := s.d.now()
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		var err error
		if sessions, err = r.Sessions.DeleteExpired(ctx, now.Add(-retain)); err != nil {
			return fmt.Errorf("delete expired sessions: %w", err)
		}
		if states, err = r.OIDCStates.DeleteExpired(ctx, now); err != nil {
			return fmt.Errorf("delete expired oidc states: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, 0, fmt.Errorf("purge sessions: %w", err)
	}
	return sessions, states, nil
}
