package x402test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"maps"
	"math/big"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// SignInKey is a key that signs Sign-In-with-X proofs: secp256k1 for an
// EVM key, Ed25519 for a Solana key.
type SignInKey struct {
	evm *big.Int
	svm ed25519.PrivateKey
}

// NewEVMKey returns a random secp256k1 key.
func NewEVMKey() SignInKey {
	for {
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		d := new(big.Int).SetBytes(b)
		if d.Sign() > 0 && d.Cmp(curve.n) < 0 {
			return SignInKey{evm: d}
		}
	}
}

// NewSVMKey returns a random Ed25519 key.
func NewSVMKey() SignInKey {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	return SignInKey{svm: priv}
}

// EVM reports whether k is a secp256k1 key.
func (k SignInKey) EVM() bool { return k.evm != nil }

// Address returns the address of k: EIP-55 for EVM, base58 for Solana.
func (k SignInKey) Address() string {
	if !k.EVM() {
		return x402.Base58Encode(k.svm.Public().(ed25519.PublicKey))
	}
	q := scalarMul(curve.g, k.evm)
	pub := make([]byte, 64)
	q.x.FillBytes(pub[:32])
	q.y.FillBytes(pub[32:])
	a, _ := x402.Checksum("0x" + hex.EncodeToString(x402.Keccak256(pub)[12:]))
	return a
}

// SignIn returns a proof signed by k for api.example.com on the testnet
// of k's family, issued at now, with fields replacing its defaults (a nil
// field is left out).
//
// source: spec/support/x402/sign_in_with_x_signer.rb
func (k SignInKey) SignIn(now time.Time, fields map[string]any) map[string]any {
	p := map[string]any{
		"domain":    "api.example.com",
		"address":   k.Address(),
		"statement": "Sign in to use your credits",
		"uri":       "https://api.example.com/v1/generate",
		"version":   "1",
		"chainId":   x402.NetworkSolanaDevnet.String(),
		"type":      "ed25519",
		"nonce":     rand.Text(),
		"issuedAt":  now.UTC().Format("2006-01-02T15:04:05.000Z07:00"),
	}
	if k.EVM() {
		p["chainId"], p["type"] = x402.NetworkBaseSepolia.String(), "eip191"
	}
	maps.Copy(p, fields)
	maps.DeleteFunc(p, func(_ string, v any) bool { return v == nil })
	msg, _ := x402.SignInMessage(p, true)
	p["signature"] = k.Sign(msg)
	return p
}

// Sign returns the signature of text by k: EIP-191 hexadecimal for EVM,
// base58 Ed25519 for Solana.
func (k SignInKey) Sign(text string) string {
	if !k.EVM() {
		return x402.Base58Encode(ed25519.Sign(k.svm, []byte(text)))
	}
	z := new(big.Int).SetBytes(x402.Keccak256(x402.EIP191(text)))
	for {
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		nonce := new(big.Int).SetBytes(b)
		if nonce.Sign() == 0 || nonce.Cmp(curve.n) >= 0 {
			continue
		}
		R := scalarMul(curve.g, nonce)
		r := new(big.Int).Mod(R.x, curve.n)
		if r.Sign() == 0 || R.x.Cmp(curve.n) >= 0 {
			continue
		}
		s := new(big.Int).Mul(r, k.evm)
		s.Add(s, z)
		s.Mul(s, new(big.Int).ModInverse(nonce, curve.n))
		s.Mod(s, curve.n)
		if s.Sign() == 0 {
			continue
		}
		sig := make([]byte, 65)
		r.FillBytes(sig[:32])
		s.FillBytes(sig[32:64])
		sig[64] = 27 + byte(R.y.Bit(0))
		return "0x" + hex.EncodeToString(sig)
	}
}

// curve is secp256k1, for signing in tests only.
var curve = struct {
	p, n *big.Int
	g    *affine
}{
	p: hexInt("fffffffffffffffffffffffffffffffffffffffffffffffffffffffefffffc2f"),
	n: hexInt("fffffffffffffffffffffffffffffffebaaedce6af48a03bbfd25e8cd0364141"),
	g: &affine{
		x: hexInt("79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798"),
		y: hexInt("483ada7726a3c4655da4fbfc0e1108a8fd17b448a68554199c47d08ffb10d4b8"),
	},
}

func hexInt(s string) *big.Int {
	n, _ := new(big.Int).SetString(s, 16)
	return n
}

type affine struct{ x, y *big.Int }

func pointAdd(a, b *affine) *affine {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	p := curve.p
	var num, den *big.Int
	if a.x.Cmp(b.x) == 0 {
		if new(big.Int).Mod(new(big.Int).Add(a.y, b.y), p).Sign() == 0 {
			return nil
		}
		num = new(big.Int).Mul(big.NewInt(3), new(big.Int).Mul(a.x, a.x))
		den = new(big.Int).Lsh(a.y, 1)
	} else {
		num = new(big.Int).Sub(b.y, a.y)
		den = new(big.Int).Sub(b.x, a.x)
	}
	l := num.Mul(num, new(big.Int).ModInverse(den.Mod(den, p), p))
	l.Mod(l, p)
	x := new(big.Int).Mul(l, l)
	x.Sub(x, a.x).Sub(x, b.x).Mod(x, p)
	y := new(big.Int).Sub(a.x, x)
	y.Mul(y, l).Sub(y, a.y).Mod(y, p)
	return &affine{x: x, y: y}
}

func scalarMul(a *affine, k *big.Int) *affine {
	var out *affine
	for i := k.BitLen() - 1; i >= 0; i-- {
		out = pointAdd(out, out)
		if k.Bit(i) == 1 {
			out = pointAdd(out, a)
		}
	}
	return out
}
