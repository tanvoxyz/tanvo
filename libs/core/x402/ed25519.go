package x402

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
)

// smallOrderKeys are the encodings, with the sign bit clear, of the
// Ed25519 points of small order, under which signatures can be forged for
// any message.
//
// source: app/services/x402/ed25519.rb:8-16
var smallOrderKeys = [...]string{
	"0000000000000000000000000000000000000000000000000000000000000000",
	"0100000000000000000000000000000000000000000000000000000000000000",
	"26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05",
	"c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a",
	"ecffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
	"edffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
	"eeffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
}

// VerifyEd25519 reports whether signature is the Ed25519 signature of
// message under the 32-byte public key, refusing the keys of small order.
//
// source: app/services/x402/ed25519.rb
func VerifyEd25519(publicKey, signature, message []byte) bool {
	if len(publicKey) != ed25519.PublicKeySize || len(signature) != ed25519.SignatureSize || smallOrder(publicKey) {
		return false
	}
	return ed25519.Verify(publicKey, message, signature)
}

// smallOrder reports whether key encodes a point of small order, with
// either sign bit.
func smallOrder(key []byte) bool {
	for _, h := range smallOrderKeys {
		k, _ := hex.DecodeString(h)
		if bytes.Equal(key[:31], k[:31]) && key[31]&0x7f == k[31] {
			return true
		}
	}
	return false
}
