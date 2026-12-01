// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package tokens holds the credentials of the control plane: it verifies
// the access tokens of Tanvo Cloud's identity offline (cloud §4.1), signs
// the cell admin tokens it calls the cells' CellAdminService with (cloud
// §7.4), and checks the static bearer tokens of its internal callers.
//
// The formats are those of libs/auth, which this module does not import
// (an ee module uses only libs/proto): base64url(claims) "."
// base64url(signature), the claims the deterministic encoding of their
// proto message, the signature Ed25519 over a context string and the
// claims.
package tokens

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	accessv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1"
	celladminv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/celladmin/v1"
)

// The contexts and versions of the formats.
const (
	accessContext    = "tanvo.access_token.v1."
	accessVersion    = 1
	cellAdminContext = "tanvo.cell_admin_token.v1."
	cellAdminVersion = 1
)

// CellAdminTTL is the validity of the cell admin tokens [Signer] signs.
const CellAdminTTL = 5 * time.Minute

// ErrUnauthenticated reports a token that does not verify.
var ErrUnauthenticated = errors.New("tokens: unauthenticated")

// PublicKeys maps key IDs to Ed25519 public keys.
type PublicKeys map[string]ed25519.PublicKey

// ParsePublicKeys parses comma-separated "<key id>:<public key>" entries,
// the keys in base64url without padding, as `tanvo admin
// service-token-key public` prints them.
func ParsePublicKeys(s string) (PublicKeys, error) {
	keys := PublicKeys{}
	for e := range strings.SplitSeq(s, ",") {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		id, enc, ok := strings.Cut(e, ":")
		raw, err := base64.RawURLEncoding.DecodeString(enc)
		if !ok || id == "" || err != nil || len(raw) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("tokens: public key %q: want <key id>:<unpadded base64url Ed25519 public key>", id)
		}
		if _, dup := keys[id]; dup {
			return nil, fmt.Errorf("tokens: public key %q listed twice", id)
		}
		keys[id] = raw
	}
	return keys, nil
}

// PrivateKey is an Ed25519 signing key and its ID.
type PrivateKey struct {
	// ID names the key in the tokens it signs.
	ID string
	// Key is the private key.
	Key ed25519.PrivateKey
}

// ParsePrivateKey parses "<key id>:<seed>", the 32-byte seed in base64url
// without padding, as `tanvo admin service-token-key generate` prints it.
func ParsePrivateKey(s string) (PrivateKey, error) {
	id, enc, ok := strings.Cut(strings.TrimSpace(s), ":")
	seed, err := base64.RawURLEncoding.DecodeString(enc)
	if !ok || id == "" || err != nil || len(seed) != ed25519.SeedSize {
		return PrivateKey{}, errors.New("tokens: private key: want <key id>:<unpadded base64url 32-byte seed>")
	}
	return PrivateKey{ID: id, Key: ed25519.NewKeyFromSeed(seed)}, nil
}

// Public returns "<key id>:<public key>", for the cells'
// TANVO_CELL_ADMIN_PUBLIC_KEYS.
func (k PrivateKey) Public() string {
	pub, _ := k.Key.Public().(ed25519.PublicKey)
	return k.ID + ":" + base64.RawURLEncoding.EncodeToString(pub)
}

// split decodes the two parts of a token.
func split(token string) (claims, sig []byte, err error) {
	p, s, ok := strings.Cut(token, ".")
	if !ok {
		return nil, nil, ErrUnauthenticated
	}
	enc := base64.RawURLEncoding
	if claims, err = enc.DecodeString(p); err != nil {
		return nil, nil, ErrUnauthenticated
	}
	if sig, err = enc.DecodeString(s); err != nil {
		return nil, nil, ErrUnauthenticated
	}
	return claims, sig, nil
}

// Member is a member signed in to identity.
type Member struct {
	// UserID is their user ID.
	UserID string
	// SessionID is their session.
	SessionID string
	// ExpiresAt is the end of the access token's validity.
	ExpiresAt time.Time
}

// AccessVerifier verifies identity's access tokens offline.
type AccessVerifier struct {
	keys PublicKeys
	now  func() time.Time
}

// NewAccessVerifier returns the verifier of the tokens signed by keys;
// now is the clock.
func NewAccessVerifier(keys PublicKeys, now func() time.Time) *AccessVerifier {
	return &AccessVerifier{keys: keys, now: now}
}

// Verify checks token's signature, version and expiry, and returns its
// member; any failure is [ErrUnauthenticated].
func (v *AccessVerifier) Verify(token string) (Member, error) {
	claims, sig, err := split(token)
	if err != nil {
		return Member{}, err
	}
	var msg accessv1.AccessTokenClaims
	if err := proto.Unmarshal(claims, &msg); err != nil || msg.GetVersion() != accessVersion {
		return Member{}, ErrUnauthenticated
	}
	key, ok := v.keys[msg.GetKeyId()]
	if !ok || !ed25519.Verify(key, append([]byte(accessContext), claims...), sig) {
		return Member{}, ErrUnauthenticated
	}
	if !msg.HasExpiresAt() || !v.now().Before(msg.GetExpiresAt().AsTime()) || msg.GetUserId() == "" || msg.GetSessionId() == "" {
		return Member{}, ErrUnauthenticated
	}
	return Member{UserID: msg.GetUserId(), SessionID: msg.GetSessionId(), ExpiresAt: msg.GetExpiresAt().AsTime()}, nil
}

// Signer signs cell admin tokens.
type Signer struct {
	key     PrivateKey
	subject string
	now     func() time.Time
}

// NewSigner returns the signer of tokens of subject with key; now is the
// clock.
func NewSigner(key PrivateKey, subject string, now func() time.Time) *Signer {
	return &Signer{key: key, subject: subject, now: now}
}

// CellAdmin signs a token for the cell, valid for [CellAdminTTL].
func (s *Signer) CellAdmin(cell string) (string, error) {
	now := s.now().UTC().Truncate(time.Second)
	msg := celladminv1.CellAdminTokenClaims_builder{
		Version: new(int32(cellAdminVersion)), KeyId: new(s.key.ID), CellId: new(cell), Subject: new(s.subject),
		IssuedAt: timestamppb.New(now), ExpiresAt: timestamppb.New(now.Add(CellAdminTTL)),
	}.Build()
	claims, err := proto.MarshalOptions{Deterministic: true}.Marshal(msg)
	if err != nil {
		return "", fmt.Errorf("tokens: cell admin: %w", err)
	}
	enc := base64.RawURLEncoding
	sig := ed25519.Sign(s.key.Key, append([]byte(cellAdminContext), claims...))
	return enc.EncodeToString(claims) + "." + enc.EncodeToString(sig), nil
}

// Role is what an internal caller may do.
type Role string

// The roles of internal callers.
const (
	// RoleRouter reads the directory.
	RoleRouter Role = "router"
	// RoleCell makes global claims and looks up organizations; Tanvo
	// Cloud's identity is a cell in this respect.
	RoleCell Role = "cell"
	// RoleOperator does everything a router and a cell do.
	RoleOperator Role = "operator"
)

// Caller is an authenticated internal caller.
type Caller struct {
	// Name names it, for the logs.
	Name string
	// Role is its role.
	Role Role
}

// Allows reports whether c's role includes role.
func (c Caller) Allows(role Role) bool { return c.Role == role || c.Role == RoleOperator }

// Static holds the bearer tokens of the internal callers, by their
// SHA-256 digests.
type Static struct {
	callers map[[sha256.Size]byte]Caller
}

// ParseStatic parses comma-separated "<role>:<name>:<token>" entries, the
// role router, cell or operator; tokens must be at least 32 characters.
func ParseStatic(s string) (*Static, error) {
	st := &Static{callers: map[[sha256.Size]byte]Caller{}}
	for e := range strings.SplitSeq(s, ",") {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		parts := strings.SplitN(e, ":", 3)
		if len(parts) != 3 || parts[1] == "" {
			return nil, errors.New("tokens: caller: want <role>:<name>:<token>")
		}
		role := Role(parts[0])
		if role != RoleRouter && role != RoleCell && role != RoleOperator {
			return nil, fmt.Errorf("tokens: caller %q: role %q: want router, cell or operator", parts[1], parts[0])
		}
		if len(parts[2]) < 32 {
			return nil, fmt.Errorf("tokens: caller %q: want a token of at least 32 characters", parts[1])
		}
		sum := sha256.Sum256([]byte(parts[2]))
		if _, dup := st.callers[sum]; dup {
			return nil, fmt.Errorf("tokens: caller %q: token listed twice", parts[1])
		}
		st.callers[sum] = Caller{Name: parts[1], Role: role}
	}
	return st, nil
}

// Lookup returns the caller of token; comparing digests keeps the
// lookup's time independent of the tokens.
func (s *Static) Lookup(token string) (Caller, bool) {
	sum := sha256.Sum256([]byte(token))
	for k, c := range s.callers {
		if subtle.ConstantTimeCompare(k[:], sum[:]) == 1 {
			return c, true
		}
	}
	return Caller{}, false
}
