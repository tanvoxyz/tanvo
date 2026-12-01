package auth

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tanvoxyz/tanvo/libs/core"
	celladminv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/celladmin/v1"
)

// cellAdminTokenVersion is the claims format version.
const cellAdminTokenVersion = 1

// cellAdminTokenContext prefixes the signed bytes, so that a signature
// made for another purpose with the same key never verifies.
const cellAdminTokenContext = "tanvo.cell_admin_token.v1."

// DefaultCellAdminTokenTTL is the validity of the cell admin tokens
// [CellAdminTokens.Issue] signs.
const DefaultCellAdminTokenTTL = 5 * time.Minute

// CellAdminClaims are the claims of a cell admin token
// (tanvo.celladmin.v1.CellAdminTokenClaims).
type CellAdminClaims struct {
	// KeyID names the signing key.
	KeyID string
	// CellID is the cell the token administers; empty for any cell.
	CellID string
	// Subject is the caller, for the logs.
	Subject string
	// IssuedAt is the issue instant.
	IssuedAt time.Time
	// ExpiresAt is the end of validity.
	ExpiresAt time.Time
}

// CellAdminTokens verifies the cell admin tokens of a cell (cloud §7.4)
// with the public keys of the control plane, and signs them with a
// private key when one is given (tests, `tanvo admin cell-token`). A
// token is base64url(claims) "." base64url(signature), where claims is
// the deterministic encoding of tanvo.celladmin.v1.CellAdminTokenClaims
// and signature the Ed25519 signature of "tanvo.cell_admin_token.v1."
// followed by claims.
type CellAdminTokens struct {
	cell   string
	keys   map[string]ed25519.PublicKey
	signer *ServiceTokenKey
	clock  core.Clock
}

// NewCellAdminTokens returns the verifier of the tokens for cell (any
// cell's tokens are refused unless they name it or no cell) signed by one
// of keys.
func NewCellAdminTokens(cell string, keys []ServiceTokenPublicKey, clock core.Clock) (*CellAdminTokens, error) {
	if len(keys) == 0 {
		return nil, errors.New("cell admin tokens: no public key is configured")
	}
	t := &CellAdminTokens{cell: cell, keys: map[string]ed25519.PublicKey{}, clock: clock}
	for _, k := range keys {
		if _, dup := t.keys[k.ID]; dup {
			return nil, fmt.Errorf("cell admin tokens: duplicate key id %q", k.ID)
		}
		t.keys[k.ID] = k.PublicKey
	}
	return t, nil
}

// NewCellAdminSigner returns the tokens of key, which sign and verify;
// the control plane's own implementation lives in ee/cloud.
func NewCellAdminSigner(cell string, key ServiceTokenKey, clock core.Clock) (*CellAdminTokens, error) {
	if !validServiceTokenKeyID(key.ID) || len(key.PrivateKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("cell admin tokens: invalid key %q", key.ID)
	}
	t, err := NewCellAdminTokens(cell, []ServiceTokenPublicKey{key.Public()}, clock)
	if err != nil {
		return nil, err
	}
	t.signer = &key
	return t, nil
}

// Issue signs a token of subject for cell (empty for any cell), valid for
// ttl (0 is [DefaultCellAdminTokenTTL]).
func (t *CellAdminTokens) Issue(cell, subject string, ttl time.Duration) (string, CellAdminClaims, error) {
	if t.signer == nil {
		return "", CellAdminClaims{}, errors.New("cell admin token: no signing key")
	}
	if subject == "" {
		return "", CellAdminClaims{}, errors.New("cell admin token: the subject is required")
	}
	if ttl <= 0 {
		ttl = DefaultCellAdminTokenTTL
	}
	now := t.clock.Now().UTC().Truncate(time.Second)
	c := CellAdminClaims{KeyID: t.signer.ID, CellID: cell, Subject: subject, IssuedAt: now, ExpiresAt: now.Add(ttl)}
	msg := celladminv1.CellAdminTokenClaims_builder{
		Version: new(int32(cellAdminTokenVersion)), KeyId: new(c.KeyID), CellId: new(cell), Subject: new(subject),
		IssuedAt: timestamppb.New(c.IssuedAt), ExpiresAt: timestamppb.New(c.ExpiresAt),
	}.Build()
	claims, err := proto.MarshalOptions{Deterministic: true}.Marshal(msg)
	if err != nil {
		return "", CellAdminClaims{}, fmt.Errorf("cell admin token: %w", err)
	}
	enc := base64.RawURLEncoding
	sig := ed25519.Sign(t.signer.PrivateKey, append([]byte(cellAdminTokenContext), claims...))
	return enc.EncodeToString(claims) + "." + enc.EncodeToString(sig), c, nil
}

// Verify checks token's signature with the key its key_id names, its
// version, its cell and its expiry, and returns its claims; any failure
// is [ErrUnauthenticated].
func (t *CellAdminTokens) Verify(token string) (CellAdminClaims, error) {
	enc := base64.RawURLEncoding
	p, s, ok := strings.Cut(token, ".")
	if !ok {
		return CellAdminClaims{}, ErrUnauthenticated
	}
	claims, err1 := enc.DecodeString(p)
	sig, err2 := enc.DecodeString(s)
	if err1 != nil || err2 != nil {
		return CellAdminClaims{}, ErrUnauthenticated
	}
	var msg celladminv1.CellAdminTokenClaims
	if err := proto.Unmarshal(claims, &msg); err != nil || msg.GetVersion() != cellAdminTokenVersion {
		return CellAdminClaims{}, ErrUnauthenticated
	}
	key, ok := t.keys[msg.GetKeyId()]
	if !ok || !ed25519.Verify(key, append([]byte(cellAdminTokenContext), claims...), sig) {
		return CellAdminClaims{}, ErrUnauthenticated
	}
	if msg.GetSubject() == "" || !msg.HasExpiresAt() || (msg.GetCellId() != "" && msg.GetCellId() != t.cell) {
		return CellAdminClaims{}, ErrUnauthenticated
	}
	exp := msg.GetExpiresAt().AsTime()
	if !t.clock.Now().Before(exp) {
		return CellAdminClaims{}, ErrUnauthenticated
	}
	return CellAdminClaims{
		KeyID: msg.GetKeyId(), CellID: msg.GetCellId(), Subject: msg.GetSubject(),
		IssuedAt: msg.GetIssuedAt().AsTime(), ExpiresAt: exp,
	}, nil
}
