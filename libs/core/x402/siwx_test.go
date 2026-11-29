package x402_test

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core/x402"
	"github.com/tanvoxyz/tanvo/libs/core/x402/x402test"
)

// signInVector is an entry of testdata/siwx_vectors.json, signed by the
// clients it names.
//
// source: spec/fixtures/x402/sign_in_with_x/vectors.json
type signInVector struct {
	Name      string         `json:"name"`
	PublicKey string         `json:"public_key"`
	Message   string         `json:"message"`
	Payload   map[string]any `json:"payload"`
}

func signInVectors(t *testing.T) map[string][]signInVector {
	t.Helper()
	b, err := os.ReadFile("testdata/siwx_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	out := map[string][]signInVector{}
	for _, g := range []string{"evm", "svm", "x402_client"} {
		var vs []signInVector
		if err := json.Unmarshal(raw[g], &vs); err != nil {
			t.Fatal(err)
		}
		out[g] = vs
	}
	return out
}

// source: spec/services/x402/sign_in_with_x/message_spec.rb
func TestSignInMessage(t *testing.T) {
	evm := map[string]any{
		"domain": "api.example.com", "address": "0x0000000000000000000000000000000000000001",
		"statement": "Sign in to access your purchased content", "uri": "https://api.example.com/data",
		"version": "1", "chainId": "eip155:8453", "type": "eip191", "nonce": "abc123xyz",
		"issuedAt": "2026-05-27T00:00:00Z", "expirationTime": "2026-05-27T00:05:00Z", "requestId": "request-1",
		"resources": []any{"https://api.example.com/data"}, "signature": "0xdeadbeef",
	}
	solana := with(evm, map[string]any{
		"address": "6nYoFimREYaxQZZqBv7vbSd6ozGS1J8uhAAgUXPtaYy6", "chainId": "solana:5eykt4UsFv8P8NJdTREpY1vzqKqZKvdp", "type": "ed25519",
	})
	head := func(account, address, chain string) string {
		return "api.example.com wants you to sign in with your " + account + " account:\n" + address + "\n\n"
	}
	tail := func(chain string) string {
		return "URI: https://api.example.com/data\nVersion: 1\nChain ID: " + chain + "\nNonce: abc123xyz\nIssued At: 2026-05-27T00:00:00Z"
	}
	const stmt = "Sign in to access your purchased content\n\n"
	const optional = "\nExpiration Time: 2026-05-27T00:05:00Z\nRequest ID: request-1\nResources:\n- https://api.example.com/data"
	evmHead := head("Ethereum", "0x0000000000000000000000000000000000000001", "")
	svmHead := head("Solana", "6nYoFimREYaxQZZqBv7vbSd6ozGS1J8uhAAgUXPtaYy6", "")
	bare := []string{"statement", "expirationTime", "requestId", "resources"}
	tests := []struct {
		name    string
		payload map[string]any
		empty   bool
		want    string
	}{
		// source: spec/services/x402/sign_in_with_x/message_spec.rb:37
		{"an EVM payload", evm, true, evmHead + stmt + tail("8453") + optional},
		// source: spec/services/x402/sign_in_with_x/message_spec.rb:58
		{"a Solana payload", solana, true, svmHead + stmt + tail("5eykt4UsFv8P8NJdTREpY1vzqKqZKvdp") + optional},
		// source: spec/services/x402/sign_in_with_x/message_spec.rb:79
		{"without optional fields", without(evm, "expirationTime", "requestId", "resources"), true, evmHead + stmt + tail("8453")},
		// source: spec/services/x402/sign_in_with_x/message_spec.rb:97
		{"without a statement", without(evm, bare...), true, evmHead + "\n" + tail("8453")},
		// source: spec/services/x402/sign_in_with_x/message_spec.rb:113
		{"a Solana payload without a statement", without(solana, bare...), true, svmHead + "\n" + tail("5eykt4UsFv8P8NJdTREpY1vzqKqZKvdp")},
		// source: spec/services/x402/sign_in_with_x/message_spec.rb:128
		{"without the empty statement line", without(solana, bare...), false, svmHead + tail("5eykt4UsFv8P8NJdTREpY1vzqKqZKvdp")},
		// source: spec/services/x402/sign_in_with_x/message_spec.rb:146
		{"an empty resources array", with(without(evm, "expirationTime", "requestId"), map[string]any{"resources": []any{}}), true, evmHead + stmt + tail("8453")},
		// source: spec/services/x402/sign_in_with_x/message_spec.rb:157
		{
			"a not before and a request id",
			with(without(evm, "expirationTime", "resources"), map[string]any{"notBefore": "2026-05-26T23:59:00Z"}), true,
			evmHead + stmt + tail("8453") + "\nNot Before: 2026-05-26T23:59:00Z\nRequest ID: request-1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := x402.SignInMessage(tt.payload, tt.empty)
			if !ok || got != tt.want {
				t.Errorf("SignInMessage() = %q, %v, want = %q", got, ok, tt.want)
			}
		})
	}
	// source: spec/services/x402/sign_in_with_x/message_spec.rb:180
	t.Run("an unsupported chain", func(t *testing.T) {
		if _, ok := x402.SignInMessage(with(evm, map[string]any{"chainId": "cosmos:cosmoshub-4"}), true); ok {
			t.Error("SignInMessage() = true, want = false")
		}
	})
	// source: spec/services/x402/sign_in_with_x/message_spec.rb:188
	vs := signInVectors(t)
	for _, v := range append(vs["evm"], vs["svm"]...) {
		t.Run("vector "+v.Name, func(t *testing.T) {
			if got, _ := x402.SignInMessage(v.Payload, true); got != v.Message {
				t.Errorf("SignInMessage() = %q, want = %q", got, v.Message)
			}
		})
	}
}

// with returns a copy of p with fields set.
func with(p, fields map[string]any) map[string]any {
	out := maps.Clone(p)
	maps.Copy(out, fields)
	return out
}

// without returns a copy of p without fields.
func without(p map[string]any, fields ...string) map[string]any {
	out := maps.Clone(p)
	for _, f := range fields {
		delete(out, f)
	}
	return out
}

// source: spec/services/x402/sign_in_with_x/verify_service_spec.rb
func TestVerifySignIn(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	iso := func(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z07:00") }
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	evm, other, svm := x402test.NewEVMKey(), x402test.NewEVMKey(), x402test.NewSVMKey()
	sign := func(k x402test.SignInKey, fields map[string]any) map[string]any { return k.SignIn(now, fields) }
	f := func(kv ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	filling := func(total int) string {
		p := sign(evm, nil)
		size := total
		for k, v := range p {
			if s, ok := v.(string); ok && k != "statement" && k != "signature" {
				size -= len(s)
			}
		}
		return strings.Repeat("😀", size/4) + strings.Repeat("a", size%4)
	}
	lower := strings.ToLower(evm.Address())
	small := append([]byte{1}, make([]byte, 31)...)
	sig := func(p map[string]any) string { return p["signature"].(string) }
	signed := sign(evm, nil)

	tests := []struct {
		name    string
		payload any
		origins []string
		want    string // the error code, or the proven address
	}{
		{"a signed EVM proof", signed, nil, evm.Address()},
		{"a payload that is not an object", "token", nil, x402.CodeSignInInvalid},
		{"a payload that is an array", []any{}, nil, x402.CodeSignInInvalid},
		{"a numeric nonce", sign(evm, f("nonce", 12345678.0)), nil, x402.CodeSignInInvalid},
		{"a null domain", with(signed, f("domain", nil)), nil, x402.CodeSignInInvalid},
		{"a numeric requestId", sign(evm, f("requestId", 1.0)), nil, x402.CodeSignInInvalid},
		{"a nonce that is not valid UTF-8", with(signed, f("nonce", "abcd\xffefgh")), nil, x402.CodeSignInInvalid},
		{"a line feed in the statement", sign(evm, f("statement", "Sign in\nto use your credits")), nil, x402.CodeSignInInvalid},
		{"a carriage return in the uri", sign(evm, f("uri", "https://api.example.com/v1/generate\r")), nil, x402.CodeSignInInvalid},
		{"an address of 513 characters", sign(evm, f("address", strings.Repeat("a", 513))), nil, x402.CodeSignInInvalid},
		{"a signature of 16 385 characters", with(signed, f("signature", "0x"+strings.Repeat("a", 16383))), nil, x402.CodeSignInInvalid},
		{"text fields of 2 048 bytes", sign(evm, f("statement", filling(2048))), nil, evm.Address()},
		{"text fields of 2 049 bytes", sign(evm, f("statement", filling(2049))), nil, x402.CodeSignInInvalid},
		{"resources of 4 096 bytes", sign(evm, f("resources", []any{strings.Repeat("😀", 512), strings.Repeat("😀", 512)})), nil, x402.CodeSignInInvalid},
		{"an EIP-6492 signature", with(signed, f("signature", "0x"+strings.Repeat("ab", 1100))), nil, x402.CodeSignInInvalidSignature},
		{"resources given as a string", sign(evm, f("resources", "https://api.example.com/v1/generate")), nil, x402.CodeSignInInvalid},
		{"11 resources", sign(evm, f("resources", make([]any, 11))), nil, x402.CodeSignInInvalid},
		{"a resource that is not a string", sign(evm, f("resources", []any{1.0})), nil, x402.CodeSignInInvalid},
		{"a line feed in a resource", sign(evm, f("resources", []any{"https://api.example.com/v1\n- https://evil.example.com"})), nil, x402.CodeSignInInvalid},
		{"an empty statement", sign(evm, f("statement", "")), nil, x402.CodeSignInInvalid},
		{"a null statement", with(signed, f("statement", nil)), nil, x402.CodeSignInInvalid},
		{"an unparseable issuedAt", sign(evm, f("issuedAt", "yesterday")), nil, x402.CodeSignInInvalid},
		{"an unparseable notBefore", sign(evm, f("notBefore", "2026-13-45T10:00:00Z")), nil, x402.CodeSignInInvalid},
		{"a zone-less issuedAt", sign(evm, f("issuedAt", now.Format("2006-01-02T15:04:05"))), nil, x402.CodeSignInInvalid},
		{"an offset written without a colon", sign(evm, f("issuedAt", now.In(paris).Format("2006-01-02T15:04:05-0700"))), nil, x402.CodeSignInInvalid},
		{"an offset of 60 minutes", sign(evm, f("issuedAt", now.Add(time.Hour).Format("2006-01-02T15:04:05")+"+00:60")), nil, x402.CodeSignInInvalid},
		{"an offset of 23 hours 59 minutes", sign(evm, f("issuedAt", now.Add(23*time.Hour+59*time.Minute).Format("2006-01-02T15:04:05")+"+23:59")), nil, evm.Address()},
		{"a space instead of T", sign(evm, f("issuedAt", now.Format("2006-01-02 15:04:05Z"))), nil, x402.CodeSignInInvalid},
		{"a trailing space", sign(evm, f("issuedAt", iso(now)+" ")), nil, x402.CodeSignInInvalid},
		{"a day the month does not have", sign(evm, f("issuedAt", "2026-02-31T00:00:00Z")), nil, x402.CodeSignInInvalid},
		{"version 2", sign(evm, f("version", "2")), nil, x402.CodeSignInUnsupportedVersion},
		{"a mainnet chain on a testnet connection", sign(evm, f("chainId", "eip155:8453")), nil, x402.CodeSignInUnsupportedChain},
		{"an unsupported chain", sign(evm, f("chainId", "eip155:1")), nil, x402.CodeSignInUnsupportedChain},
		{"the ed25519 type on an EVM chain", sign(evm, f("type", "ed25519")), nil, x402.CodeSignInUnsupportedChain},
		{"another domain", sign(evm, f("domain", "evil.example.com")), nil, x402.CodeSignInDomainMismatch},
		{"the domain in another case", sign(evm, f("domain", "API.Example.com")), nil, evm.Address()},
		{"a uri on another host", sign(evm, f("uri", "https://evil.example.com/v1")), nil, x402.CodeSignInURIMismatch},
		{"a uri over http", sign(evm, f("uri", "http://api.example.com/v1")), nil, x402.CodeSignInURIMismatch},
		{
			"a uri on the origin of another host than the domain", sign(evm, f("domain", "a.example.com", "uri", "https://b.example.com/v1")),
			[]string{"https://a.example.com", "https://b.example.com"},
			x402.CodeSignInURIMismatch,
		},
		{"a localhost origin", sign(evm, f("domain", "localhost:3000", "uri", "http://localhost:3000/v1")), []string{"http://localhost:3000"}, evm.Address()},
		{"a localhost domain without the port", sign(evm, f("domain", "localhost", "uri", "http://localhost:3000/v1")), []string{"http://localhost:3000"}, x402.CodeSignInDomainMismatch},
		{"an issuedAt 6 minutes ago", sign(evm, f("issuedAt", iso(now.Add(-6*time.Minute)))), nil, x402.CodeSignInIssuedAtTooOld},
		{"an issuedAt exactly 5 minutes ago", sign(evm, f("issuedAt", iso(now.Add(-5*time.Minute)))), nil, evm.Address()},
		{"an issuedAt 31 seconds ahead", sign(evm, f("issuedAt", iso(now.Add(31*time.Second)))), nil, x402.CodeSignInIssuedAtInFuture},
		{"an issuedAt 20 seconds ahead", sign(evm, f("issuedAt", iso(now.Add(20*time.Second)))), nil, evm.Address()},
		{"an issuedAt exactly 30 seconds ahead", sign(evm, f("issuedAt", iso(now.Add(30*time.Second)))), nil, evm.Address()},
		{"an issuedAt in another time zone", sign(evm, f("issuedAt", now.Add(-time.Minute).In(paris).Format(time.RFC3339))), nil, evm.Address()},
		{"an expirationTime 1 second ago", sign(evm, f("expirationTime", iso(now.Add(-time.Second)))), nil, x402.CodeSignInExpired},
		{"an expirationTime in 1 minute", sign(evm, f("expirationTime", iso(now.Add(time.Minute)))), nil, evm.Address()},
		{"a notBefore in 1 minute", sign(evm, f("notBefore", iso(now.Add(time.Minute)))), nil, x402.CodeSignInNotYetValid},
		{"a notBefore 31 seconds ahead", sign(evm, f("notBefore", iso(now.Add(31*time.Second)))), nil, x402.CodeSignInNotYetValid},
		{"a notBefore exactly 30 seconds ahead", sign(evm, f("notBefore", iso(now.Add(30*time.Second)))), nil, evm.Address()},
		{"a notBefore 1 minute ago", sign(evm, f("notBefore", iso(now.Add(-time.Minute)))), nil, evm.Address()},
		{"a 3-character nonce", sign(evm, f("nonce", "abc")), nil, x402.CodeSignInInvalidNonce},
		{"a 65-character nonce", sign(evm, f("nonce", strings.Repeat("a", 65))), nil, x402.CodeSignInInvalidNonce},
		{"a nonce with a dash", sign(evm, f("nonce", "abc-1234")), nil, x402.CodeSignInInvalidNonce},
		{"a lowercase address signed as sent", sign(evm, f("address", lower)), nil, evm.Address()},
		{"a lowercase address signed in its EIP-55 form", with(signed, f("address", lower)), nil, evm.Address()},
		{"a lowercase address signed by another key", sign(other, f("address", lower)), nil, x402.CodeSignInInvalidSignature},
		{"a lowercase address with a statement changed", with(sign(evm, f("address", lower)), f("statement", "Sign in to use all your credits")), nil, x402.CodeSignInInvalidSignature},
		{"an uppercase address", sign(evm, f("address", "0x"+strings.ToUpper(evm.Address()[2:]))), nil, evm.Address()},
		{"a mixed-case address whose checksum is wrong", sign(evm, f("address", "0x19E7E376E7C213B7E7e7e46cc70A5dD086DAff2a")), nil, x402.CodeSignInInvalidAddress},
		{"an address that is too short", sign(evm, f("address", "0x123")), nil, x402.CodeSignInInvalidAddress},
		{"a statement changed after signing", with(signed, f("statement", "Sign in to use all your credits")), nil, x402.CodeSignInInvalidSignature},
		{"the statement removed after signing", without(signed, "statement"), nil, x402.CodeSignInInvalidSignature},
		{"without a statement", sign(evm, f("statement", nil)), nil, evm.Address()},
		{"a statement added after signing", with(sign(evm, f("statement", nil)), f("statement", "Sign in to use your credits")), nil, x402.CodeSignInInvalidSignature},
		{"a proof signed by another key", sign(other, f("address", evm.Address())), nil, x402.CodeSignInInvalidSignature},
		{"a 64-byte signature", with(signed, f("signature", sig(signed)[:130])), nil, x402.CodeSignInInvalidSignature},
		{"a signature without the 0x prefix", with(signed, f("signature", sig(signed)[2:])), nil, x402.CodeSignInInvalidSignature},
		{"a zeroed 65-byte signature", with(signed, f("signature", "0x"+strings.Repeat("00", 65))), nil, x402.CodeSignInInvalidSignature},
		{"a non-hex signature", with(signed, f("signature", "0x"+strings.Repeat("zz", 65))), nil, x402.CodeSignInInvalidSignature},
		{"an EIP-1271 signature", with(signed, f("signature", "0x"+strings.Repeat("ab", 600))), nil, x402.CodeSignInInvalidSignature},
		{"a Solana proof on an EVM connection", sign(svm, nil), nil, svm.Address()},
		{"the Solana mainnet chain", sign(svm, f("chainId", x402.NetworkSolana.String())), nil, x402.CodeSignInUnsupportedChain},
		{"a Solana statement changed after signing", with(sign(svm, nil), f("statement", "Sign in to use all your credits")), nil, x402.CodeSignInInvalidSignature},
		{"a Solana statement removed after signing", without(sign(svm, nil), "statement"), nil, x402.CodeSignInInvalidSignature},
		{"a Solana proof without a statement", sign(svm, f("statement", nil)), nil, svm.Address()},
		{
			"a small-order forgery",
			with(sign(svm, nil), f("address", x402.Base58Encode(small), "signature", x402.Base58Encode(append(bytes.Clone(small), make([]byte, 32)...)))),
			nil, x402.CodeSignInInvalidSignature,
		},
		{"a Solana address of 31 bytes", sign(svm, f("address", x402.Base58Encode(bytes.Repeat([]byte{2}, 31)))), nil, x402.CodeSignInInvalidSignature},
		{"a Solana signature that is not base58", with(sign(svm, nil), f("signature", "0x"+strings.Repeat("ab", 64))), nil, x402.CodeSignInInvalidSignature},
	}
	for _, field := range []string{"domain", "address", "uri", "version", "chainId", "type", "nonce", "issuedAt", "signature"} {
		tests = append(tests, struct {
			name    string
			payload any
			origins []string
			want    string
		}{"without " + field, without(signed, field), nil, x402.CodeSignInInvalid})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			origins := tt.origins
			if origins == nil {
				origins = []string{"https://api.example.com"}
			}
			got, err := x402.VerifySignIn(tt.payload, origins, []x402.Network{x402.NetworkBaseSepolia}, now)
			if code := signInCode(err); code != "" {
				if code != tt.want {
					t.Errorf("VerifySignIn() code = %s, want = %s", code, tt.want)
				}
				return
			}
			if got.Address != tt.want {
				t.Errorf("VerifySignIn() address = %s, want = %s", got.Address, tt.want)
			}
		})
	}

	t.Run("the signer's family and nonce", func(t *testing.T) {
		for _, k := range []x402test.SignInKey{evm, svm} {
			p := sign(k, nil)
			got, err := x402.VerifySignIn(p, []string{"https://api.example.com"}, []x402.Network{x402.NetworkBaseSepolia}, now)
			want := x402.SignIn{Address: k.Address(), Family: x402.FamilySVM, Nonce: p["nonce"].(string)}
			if k.EVM() {
				want.Family = x402.FamilyEVM
			}
			if err != nil || got != want {
				t.Errorf("VerifySignIn() = %+v, %v, want = %+v", got, err, want)
			}
		}
	})

	// source: spec/services/x402/sign_in_with_x/verify_service_spec.rb:31
	at := time.Date(2026, 10, 16, 10, 1, 0, 0, time.UTC)
	vs := signInVectors(t)
	for _, g := range []string{"evm", "svm", "x402_client"} {
		for _, v := range vs[g] {
			t.Run(g+" vector "+v.Name, func(t *testing.T) {
				want := x402.NormalizeAgentAddress(v.Payload["address"].(string))
				got, err := x402.VerifySignIn(v.Payload, []string{"https://api.example.com"}, []x402.Network{x402.Network(v.Payload["chainId"].(string))}, at)
				if err != nil || got.Address != want {
					t.Errorf("VerifySignIn() = %s, %v, want = %s", got.Address, err, want)
				}
			})
		}
	}
}

func signInCode(err error) string {
	if se, ok := errors.AsType[*x402.SignInError](err); ok {
		return se.Code
	}
	return ""
}

// source: spec/services/x402/secp256k1_spec.rb
func TestRecoverSecp256k1(t *testing.T) {
	n, _ := new(big.Int).SetString("fffffffffffffffffffffffffffffffebaaedce6af48a03bbfd25e8cd0364141", 16)
	vs := signInVectors(t)["evm"]
	for _, v := range vs {
		t.Run("vector "+v.Name, func(t *testing.T) {
			sig, _ := hex.DecodeString(v.Payload["signature"].(string)[2:])
			got, ok := x402.RecoverSecp256k1(x402.Keccak256(x402.EIP191(v.Message)), sig)
			if !ok || "0x"+hex.EncodeToString(got) != v.PublicKey {
				t.Errorf("RecoverSecp256k1() = %x, %v, want = %s", got, ok, v.PublicKey)
			}
		})
	}
	v := vs[0]
	digest := x402.Keccak256(x402.EIP191(v.Message))
	sig, _ := hex.DecodeString(v.Payload["signature"].(string)[2:])
	r, s, rv := sig[:32], sig[32:64], sig[64]
	word := func(x *big.Int) []byte { return x.FillBytes(make([]byte, 32)) }
	cat := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	gx, _ := hex.DecodeString("79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	zModN := new(big.Int).Mod(new(big.Int).SetBytes(digest), n)

	t.Run("v written as 0 or 1", func(t *testing.T) {
		got, ok := x402.RecoverSecp256k1(digest, cat(r, s, []byte{rv - 27}))
		if !ok || "0x"+hex.EncodeToString(got) != v.PublicKey {
			t.Errorf("RecoverSecp256k1() = %x, %v, want = %s", got, ok, v.PublicKey)
		}
	})
	t.Run("another digest", func(t *testing.T) {
		got, _ := x402.RecoverSecp256k1(x402.Keccak256(x402.EIP191(v.Message+".")), sig)
		if "0x"+hex.EncodeToString(got) == v.PublicKey {
			t.Errorf("RecoverSecp256k1() = %x, want = another key", got)
		}
	})
	refused := []struct {
		name string
		sig  []byte
	}{
		{"the point at infinity", cat(gx, word(zModN), []byte{27})},
		{"v of 29", cat(r, s, []byte{29})},
		{"a zero r", cat(make([]byte, 32), s, []byte{rv})},
		{"a zero s", cat(r, make([]byte, 32), []byte{rv})},
		{"r equal to the order", cat(word(n), s, []byte{rv})},
		{"s equal to the order", cat(r, word(n), []byte{rv})},
		{"r above the order", cat(word(new(big.Int).Add(n, big.NewInt(2))), s, []byte{rv})},
		{"an r off the curve", cat(word(big.NewInt(5)), s, []byte{rv})},
		{"64 bytes", cat(r, s)},
	}
	for _, tt := range refused {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := x402.RecoverSecp256k1(digest, tt.sig); ok {
				t.Errorf("RecoverSecp256k1() = %x, true, want = false", got)
			}
		})
	}
}

// source: spec/services/x402/ed25519_spec.rb
func TestVerifyEd25519(t *testing.T) {
	vs := signInVectors(t)["svm"]
	decode := func(s string) []byte {
		b, _ := x402.Base58Decode(s)
		return b
	}
	for _, v := range vs {
		t.Run("vector "+v.Name, func(t *testing.T) {
			if !x402.VerifyEd25519(decode(v.Payload["address"].(string)), decode(v.Payload["signature"].(string)), []byte(v.Message)) {
				t.Error("VerifyEd25519() = false, want = true")
			}
		})
	}
	v := vs[0]
	key, sig, msg := decode(v.Payload["address"].(string)), decode(v.Payload["signature"].(string)), []byte(v.Message)
	tests := []struct {
		name          string
		key, sig, msg []byte
	}{
		{"a message with one more character", key, sig, append(bytes.Clone(msg), '!')},
		{"the signature of another vector", key, decode(vs[len(vs)-1].Payload["signature"].(string)), msg},
		{"a 31-byte key", key[:31], sig, msg},
		{"a 63-byte signature", key, sig[:63], msg},
		{"the small-order forgery", append([]byte{1}, make([]byte, 31)...), append(append([]byte{1}, make([]byte, 31)...), make([]byte, 32)...), []byte("any")},
	}
	for _, h := range []string{
		"0000000000000000000000000000000000000000000000000000000000000000",
		"0100000000000000000000000000000000000000000000000000000000000000",
		"26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05",
		"c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a",
		"ecffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
		"edffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
		"eeffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
	} {
		for _, top := range []bool{false, true} {
			k, _ := hex.DecodeString(h)
			if top {
				k[31] |= 0x80
			}
			tests = append(tests, struct {
				name          string
				key, sig, msg []byte
			}{"the small-order key " + h + map[bool]string{false: "", true: " with the top bit"}[top], k, append([]byte{1}, make([]byte, 63)...), []byte("m0")})
		}
	}
	for range 100 {
		k, s := make([]byte, 32), make([]byte, 64)
		_, _ = rand.Read(k)
		_, _ = rand.Read(s)
		tests = append(tests, struct {
			name          string
			key, sig, msg []byte
		}{"a random key and signature", k, s, []byte("any")})
	}
	for _, tt := range tests {
		if x402.VerifyEd25519(tt.key, tt.sig, tt.msg) {
			t.Errorf("%s: VerifyEd25519() = true, want = false", tt.name)
		}
	}
}
