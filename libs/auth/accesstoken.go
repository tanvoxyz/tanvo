package auth

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/access"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	accessv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1"
)

// DefaultAccessTokenTTL is the validity of an access token (cloud §4.1).
const DefaultAccessTokenTTL = 10 * time.Minute

// accessTokenVersion is the claims format version.
const accessTokenVersion = 1

// accessTokenContext prefixes the signed bytes of an access token, so
// that no other signature made with the same key verifies as one.
const accessTokenContext = "tanvo.access_token.v1."

// AccessClaims are the claims of an access token
// (tanvo.access.v1.AccessTokenClaims): who signed in, in which session,
// how, until when. They name no organization.
type AccessClaims struct {
	// KeyID names the signing key.
	KeyID string
	// SessionID is the session the token was issued for.
	SessionID core.SessionID
	// UserID is the signed-in user.
	UserID core.UserID
	// Method is the sign-in method.
	Method organization.AuthenticationMethod
	// SSO binds a single sign-on session to its connection.
	SSO access.SSOClaims
	// IssuedAt is the issue instant.
	IssuedAt time.Time
	// ExpiresAt is the end of validity.
	ExpiresAt time.Time
}

// Session returns the session the claims describe, as the authorizer
// needs it: its token hash, devices and last use stay with the refresh
// token.
func (c AccessClaims) Session() *Session {
	return &Session{ID: c.SessionID, UserID: c.UserID, Method: c.Method, SSO: c.SSO, CreatedAt: c.IssuedAt, LastSeenAt: c.IssuedAt, ExpiresAt: c.ExpiresAt}
}

// AccessTokenConfig configures [AccessTokens].
type AccessTokenConfig struct {
	// Keys sign the tokens, the first one signing and the others still
	// verifying during a rotation; none makes a verifier only.
	Keys []ServiceTokenKey
	// PublicKeys verify the tokens signed elsewhere, such as by Tanvo
	// Cloud's identity service.
	PublicKeys []ServiceTokenPublicKey
	// TTL is the token validity; 0 uses [DefaultAccessTokenTTL].
	TTL time.Duration
}

// AccessTokens issues and verifies the access tokens of sessions (cloud
// §4.1): base64url(claims) "." base64url(signature) without padding,
// claims being the deterministic binary encoding of
// tanvo.access.v1.AccessTokenClaims and signature the Ed25519 signature
// of "tanvo.access_token.v1." followed by claims. A cell verifies them
// offline; only the refresh of a session reads the sessions table.
type AccessTokens struct {
	sign    map[string]ed25519.PrivateKey
	verify  map[string]ed25519.PublicKey
	current string
	ttl     time.Duration
	clock   core.Clock
}

// NewAccessTokens validates cfg and returns the token service.
func NewAccessTokens(cfg AccessTokenConfig, clock core.Clock) (*AccessTokens, error) {
	if len(cfg.Keys) == 0 && len(cfg.PublicKeys) == 0 {
		return nil, errors.New("access tokens: no key is configured")
	}
	t := &AccessTokens{sign: map[string]ed25519.PrivateKey{}, verify: map[string]ed25519.PublicKey{}, ttl: cfg.TTL, clock: clock}
	add := func(id string, pub ed25519.PublicKey) error {
		if !validServiceTokenKeyID(id) {
			return fmt.Errorf("access tokens: invalid key id %q", id)
		}
		if len(pub) != ed25519.PublicKeySize {
			return fmt.Errorf("access tokens: key %q is not an Ed25519 key", id)
		}
		if _, dup := t.verify[id]; dup {
			return fmt.Errorf("access tokens: duplicate key id %q", id)
		}
		t.verify[id] = slices.Clone(pub)
		return nil
	}
	for i, k := range cfg.Keys {
		if len(k.PrivateKey) != ed25519.PrivateKeySize {
			return nil, fmt.Errorf("access tokens: key %q is not an Ed25519 private key", k.ID)
		}
		if err := add(k.ID, k.Public().PublicKey); err != nil {
			return nil, err
		}
		t.sign[k.ID] = slices.Clone(k.PrivateKey)
		if i == 0 {
			t.current = k.ID
		}
	}
	for _, k := range cfg.PublicKeys {
		if err := add(k.ID, k.PublicKey); err != nil {
			return nil, err
		}
	}
	if t.ttl <= 0 {
		t.ttl = DefaultAccessTokenTTL
	}
	return t, nil
}

// TTL returns the validity of the tokens issued.
func (t *AccessTokens) TTL() time.Duration { return t.ttl }

// CanIssue reports whether t has a signing key.
func (t *AccessTokens) CanIssue() bool { return t.current != "" }

// Issue returns an access token of sess, signed with the current key and
// valid for the configured TTL, but never past the session's expiry.
func (t *AccessTokens) Issue(sess *Session) (string, AccessClaims, error) {
	return t.IssueFor(sess, t.ttl)
}

// IssueFor is [AccessTokens.Issue] with a validity of ttl, for tests that
// move their clock past the TTL.
func (t *AccessTokens) IssueFor(sess *Session, ttl time.Duration) (string, AccessClaims, error) {
	if t.current == "" {
		return "", AccessClaims{}, errors.New("access token: no signing key")
	}
	if ttl <= 0 || sess == nil || sess.ID.IsZero() || sess.UserID.IsZero() {
		return "", AccessClaims{}, errors.New("access token: a session and a positive validity are required")
	}
	now := t.clock.Now().UTC().Truncate(time.Second)
	exp := now.Add(ttl)
	if !sess.ExpiresAt.IsZero() && sess.ExpiresAt.Before(exp) {
		exp = sess.ExpiresAt.UTC()
	}
	c := AccessClaims{KeyID: t.current, SessionID: sess.ID, UserID: sess.UserID, Method: sess.Method, SSO: sess.SSO, IssuedAt: now, ExpiresAt: exp}
	b := accessv1.AccessTokenClaims_builder{
		Version: new(int32(accessTokenVersion)), KeyId: new(c.KeyID), SessionId: new(c.SessionID.String()),
		UserId: new(c.UserID.String()), Method: new(string(c.Method)),
		IssuedAt: timestamppb.New(c.IssuedAt), ExpiresAt: timestamppb.New(c.ExpiresAt),
	}
	if !c.SSO.OrganizationID.IsZero() {
		b.SsoOrganizationId = new(c.SSO.OrganizationID.String())
		b.SsoIssuer = new(c.SSO.Issuer)
	}
	claims, err := proto.MarshalOptions{Deterministic: true}.Marshal(b.Build())
	if err != nil {
		return "", AccessClaims{}, fmt.Errorf("access token: %w", err)
	}
	enc := base64.RawURLEncoding
	sig := ed25519.Sign(t.sign[t.current], append([]byte(accessTokenContext), claims...))
	return enc.EncodeToString(claims) + "." + enc.EncodeToString(sig), c, nil
}

// Verify checks the signature of token with the key its key_id names, its
// version and its expiry, and returns its claims; any failure is
// [ErrUnauthenticated].
func (t *AccessTokens) Verify(token string) (AccessClaims, error) {
	enc := base64.RawURLEncoding
	p, s, ok := strings.Cut(token, ".")
	if !ok {
		return AccessClaims{}, ErrUnauthenticated
	}
	claims, err1 := enc.DecodeString(p)
	sig, err2 := enc.DecodeString(s)
	if err1 != nil || err2 != nil {
		return AccessClaims{}, ErrUnauthenticated
	}
	var msg accessv1.AccessTokenClaims
	if err := proto.Unmarshal(claims, &msg); err != nil || msg.GetVersion() != accessTokenVersion {
		return AccessClaims{}, ErrUnauthenticated
	}
	pub, ok := t.verify[msg.GetKeyId()]
	if !ok || !ed25519.Verify(pub, append([]byte(accessTokenContext), claims...), sig) {
		return AccessClaims{}, ErrUnauthenticated
	}
	if !msg.HasExpiresAt() || !t.clock.Now().Before(msg.GetExpiresAt().AsTime()) {
		return AccessClaims{}, ErrUnauthenticated
	}
	sid, err1 := core.ParseID[core.SessionID](msg.GetSessionId())
	uid, err2 := core.ParseID[core.UserID](msg.GetUserId())
	method := organization.AuthenticationMethod(msg.GetMethod())
	if err1 != nil || err2 != nil || sid.IsZero() || uid.IsZero() || !method.Valid() {
		return AccessClaims{}, ErrUnauthenticated
	}
	c := AccessClaims{
		KeyID: msg.GetKeyId(), SessionID: sid, UserID: uid, Method: method,
		IssuedAt: msg.GetIssuedAt().AsTime(), ExpiresAt: msg.GetExpiresAt().AsTime(),
	}
	if msg.HasSsoOrganizationId() {
		org, err := core.ParseID[core.OrganizationID](msg.GetSsoOrganizationId())
		if err != nil || org.IsZero() {
			return AccessClaims{}, ErrUnauthenticated
		}
		c.SSO = access.SSOClaims{OrganizationID: org, Issuer: msg.GetSsoIssuer()}
	}
	if method.SingleSignOn() == c.SSO.OrganizationID.IsZero() {
		return AccessClaims{}, ErrUnauthenticated
	}
	return c, nil
}
