package x402

import "math/big"

// secp256k1 is the curve y² = x³ + 7 over the field of p, with the base
// point g of order n; its values are never changed.
var secp256k1 = struct {
	p, n, gx, gy *big.Int
}{
	p:  hexInt("fffffffffffffffffffffffffffffffffffffffffffffffffffffffefffffc2f"),
	n:  hexInt("fffffffffffffffffffffffffffffffebaaedce6af48a03bbfd25e8cd0364141"),
	gx: hexInt("79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798"),
	gy: hexInt("483ada7726a3c4655da4fbfc0e1108a8fd17b448a68554199c47d08ffb10d4b8"),
}

func hexInt(s string) *big.Int {
	n, _ := new(big.Int).SetString(s, 16)
	return n
}

const (
	// secp256k1SignatureSize is the size of a recoverable signature: r,
	// s and the recovery id.
	secp256k1SignatureSize = 65
	// secp256k1DigestSize is the size of the signed digest.
	secp256k1DigestSize = 32
)

// point is an affine point of secp256k1; nil is the point at infinity.
type point struct{ x, y *big.Int }

// RecoverSecp256k1 returns the uncompressed public key (0x04 ‖ x ‖ y)
// that made the recoverable signature r ‖ s ‖ v of the 32-byte digest,
// with v of 0, 1, 27 or 28 and r and s in [1, n−1]; false for any other
// signature, an r that is no point of the curve, or a key at infinity.
// The inputs are public, so the arithmetic need not be constant-time.
//
// source: app/services/x402/secp256k1.rb
func RecoverSecp256k1(digest, signature []byte) ([]byte, bool) {
	if len(digest) != secp256k1DigestSize || len(signature) != secp256k1SignatureSize {
		return nil, false
	}
	recid := int(signature[64])
	switch recid {
	case 0, 1:
	case 27, 28:
		recid -= 27
	default:
		return nil, false
	}
	c := secp256k1
	r := new(big.Int).SetBytes(signature[:32])
	s := new(big.Int).SetBytes(signature[32:64])
	if r.Sign() <= 0 || r.Cmp(c.n) >= 0 || s.Sign() <= 0 || s.Cmp(c.n) >= 0 {
		return nil, false
	}
	R, ok := liftX(r, recid&1 == 1)
	if !ok {
		return nil, false
	}
	z := new(big.Int).SetBytes(digest)
	rInv := new(big.Int).ModInverse(r, c.n)
	u1 := new(big.Int).Mul(s, rInv)
	u1.Mod(u1, c.n)
	u2 := new(big.Int).Sub(c.n, new(big.Int).Mod(z, c.n))
	u2.Mul(u2, rInv)
	u2.Mod(u2, c.n)
	q := add(mul(R, u1), mul(&point{c.gx, c.gy}, u2))
	if q == nil {
		return nil, false
	}
	out := make([]byte, 65)
	out[0] = 4
	q.x.FillBytes(out[1:33])
	q.y.FillBytes(out[33:])
	return out, true
}

// liftX returns the point of the curve with abscissa x and a y of the
// parity odd; false when x has none.
func liftX(x *big.Int, odd bool) (*point, bool) {
	p := secp256k1.p
	if x.Cmp(p) >= 0 {
		return nil, false
	}
	rhs := new(big.Int).Exp(x, big.NewInt(3), p)
	rhs.Add(rhs, big.NewInt(7))
	rhs.Mod(rhs, p)
	// p ≡ 3 (mod 4): the square root is rhs^((p+1)/4).
	e := new(big.Int).Add(p, big.NewInt(1))
	e.Rsh(e, 2)
	y := new(big.Int).Exp(rhs, e, p)
	if new(big.Int).Exp(y, big.NewInt(2), p).Cmp(rhs) != 0 {
		return nil, false
	}
	if (y.Bit(0) == 1) != odd {
		y.Sub(p, y)
	}
	return &point{x: new(big.Int).Set(x), y: y}, true
}

// add returns a + b.
func add(a, b *point) *point {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	p := secp256k1.p
	var lambda *big.Int
	if a.x.Cmp(b.x) == 0 {
		if new(big.Int).Add(a.y, b.y).Mod(new(big.Int).Add(a.y, b.y), p).Sign() == 0 {
			return nil
		}
		// λ = 3x² / 2y
		num := new(big.Int).Mul(a.x, a.x)
		num.Mul(num, big.NewInt(3))
		den := new(big.Int).Lsh(a.y, 1)
		lambda = num.Mul(num, den.ModInverse(den.Mod(den, p), p))
	} else {
		num := new(big.Int).Sub(b.y, a.y)
		den := new(big.Int).Sub(b.x, a.x)
		den.Mod(den, p)
		lambda = num.Mul(num, den.ModInverse(den, p))
	}
	lambda.Mod(lambda, p)
	x := new(big.Int).Mul(lambda, lambda)
	x.Sub(x, a.x)
	x.Sub(x, b.x)
	x.Mod(x, p)
	y := new(big.Int).Sub(a.x, x)
	y.Mul(y, lambda)
	y.Sub(y, a.y)
	y.Mod(y, p)
	return &point{x: x, y: y}
}

// mul returns k·a by double-and-add.
func mul(a *point, k *big.Int) *point {
	var out *point
	for i := k.BitLen() - 1; i >= 0; i-- {
		out = add(out, out)
		if k.Bit(i) == 1 {
			out = add(out, a)
		}
	}
	return out
}
