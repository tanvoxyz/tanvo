package x402

import (
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits of a Sign-In-with-X proof.
//
// source: app/services/x402/sign_in_with_x/verify_service.rb:8-15
const (
	// SignInVersion is the only message version accepted.
	SignInVersion = "1"
	// SignInMaxAge is how long after its issuedAt a proof is accepted.
	SignInMaxAge = 5 * time.Minute
	// SignInMaxClockSkew is how far ahead of the clock an issuedAt or a
	// notBefore may be.
	SignInMaxClockSkew = 30 * time.Second
	// signInMaxFieldLength is the most characters of a text field.
	signInMaxFieldLength = 512
	// signInMaxFieldsSize is the most bytes of the text fields together.
	signInMaxFieldsSize = 2048
	// signInMaxSignatureLength is the most characters of a signature.
	signInMaxSignatureLength = 16384
	// signInMaxResources is the most resources of a proof.
	signInMaxResources = 10
	// svmSignatureMaxLength is the most characters of a base58 Ed25519
	// signature.
	svmSignatureMaxLength = 88
)

// The error codes of a Sign-In-with-X proof, reported on the field siwx.
const (
	CodeSignInInvalid            = "value_is_invalid"
	CodeSignInUnsupportedVersion = "unsupported_version"
	CodeSignInUnsupportedChain   = "unsupported_chain"
	CodeSignInDomainMismatch     = "domain_mismatch"
	CodeSignInURIMismatch        = "uri_mismatch"
	CodeSignInIssuedAtTooOld     = "issued_at_too_old"
	CodeSignInIssuedAtInFuture   = "issued_at_in_future"
	CodeSignInExpired            = "expired"
	CodeSignInNotYetValid        = "not_yet_valid"
	CodeSignInInvalidNonce       = "invalid_nonce"
	CodeSignInInvalidAddress     = "invalid_address"
	CodeSignInInvalidSignature   = "invalid_signature"
)

var (
	signInRequired   = []string{"domain", "address", "uri", "version", "chainId", "type", "nonce", "issuedAt", "signature"}
	signInOptional   = []string{"statement", "expirationTime", "notBefore", "requestId", "signatureScheme"}
	signInTimestamp  = regexp.MustCompile(`\A(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)\z`)
	signInNonce      = regexp.MustCompile(`\A[A-Za-z0-9]{8,64}\z`)
	evmSignature     = regexp.MustCompile(`\A0x[0-9a-fA-F]{130}\z`)
	signInTypes      = map[string]string{"eip155": "eip191", "solana": "ed25519"}
	signInAccounts   = map[string]string{"eip155": "Ethereum", "solana": "Solana"}
	signInTimeFields = []string{"issuedAt", "expirationTime", "notBefore"}
)

// SignInError is a Sign-In-with-X proof refused, with the code of the
// first check it failed.
type SignInError struct{ Code string }

func (e *SignInError) Error() string { return "x402 sign-in: " + e.Code }

// SignIn is the signer a Sign-In-with-X proof proved.
type SignIn struct {
	// Address is the signer's address: the EIP-55 form for EVM.
	Address string
	// Family is the signer's chain family.
	Family Family
	// Nonce is the proof's nonce, used once.
	Nonce string
}

// VerifySignIn checks the Sign-In-with-X (CAIP-122) proof payload of an
// agent against the allowed origins and the networks of a connection at
// now, and returns the signer it proves. The checks run in order: the
// shape of the payload, its version, its chain (of the environment of the
// connection's first network, with the signature type of its family), its
// domain and URI (on an allowed origin), its times, its nonce, then its
// signature (EIP-191 recovered on secp256k1, or Ed25519); the first that
// fails is returned as a [*SignInError].
//
// source: app/services/x402/sign_in_with_x/verify_service.rb
func VerifySignIn(payload any, allowedOrigins []string, networks []Network, now time.Time) (SignIn, error) {
	p, ok := payload.(map[string]any)
	v := signInProof{p: p}
	code := ""
	switch {
	case !ok || !v.shapeValid():
		code = CodeSignInInvalid
	case v.str("version") != SignInVersion:
		code = CodeSignInUnsupportedVersion
	case !v.chainValid(networks):
		code = CodeSignInUnsupportedChain
	default:
		code = v.originError(allowedOrigins)
		if code == "" {
			code = v.timeError(now)
		}
		if code == "" && !signInNonce.MatchString(v.str("nonce")) {
			code = CodeSignInInvalidNonce
		}
		if code == "" {
			code = v.signerError()
		}
	}
	if code != "" {
		return SignIn{}, &SignInError{Code: code}
	}
	return SignIn{Address: v.provenAddress(), Family: families[v.namespace()], Nonce: v.str("nonce")}, nil
}

// signInProof is a proof payload under verification.
type signInProof struct {
	p     map[string]any
	times map[string]time.Time
}

func (v *signInProof) str(field string) string {
	s, _ := v.p[field].(string)
	return s
}

func (v *signInProof) has(field string) bool {
	_, ok := v.p[field]
	return ok
}

func (v *signInProof) resources() []string {
	rs, _ := v.p["resources"].([]any)
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		s, _ := r.(string)
		out = append(out, s)
	}
	return out
}

func (v *signInProof) shapeValid() bool {
	for _, f := range signInRequired {
		if _, ok := v.p[f].(string); !ok {
			return false
		}
	}
	for _, f := range signInOptional {
		if _, ok := v.p[f].(string); v.has(f) && !ok {
			return false
		}
	}
	if v.has("resources") {
		rs, ok := v.p["resources"].([]any)
		if !ok || len(rs) > signInMaxResources {
			return false
		}
		for _, r := range rs {
			if _, ok := r.(string); !ok {
				return false
			}
		}
	}
	size := 0
	for _, f := range slices.Concat(signInRequired, signInOptional) {
		if f == "signature" || !v.has(f) {
			continue
		}
		s := v.str(f)
		if !validText(s, signInMaxFieldLength) {
			return false
		}
		size += len(s)
	}
	for _, r := range v.resources() {
		if !validText(r, signInMaxFieldLength) {
			return false
		}
		size += len(r)
	}
	if size > signInMaxFieldsSize || !validText(v.str("signature"), signInMaxSignatureLength) {
		return false
	}
	if v.has("statement") && v.str("statement") == "" {
		return false
	}
	v.times = make(map[string]time.Time, len(signInTimeFields))
	for _, f := range signInTimeFields {
		if !v.has(f) {
			continue
		}
		t, ok := parseSignInTime(v.str(f))
		if !ok {
			return false
		}
		v.times[f] = t
	}
	return true
}

// validText reports whether s is valid UTF-8 of at most max characters
// without a line break.
func validText(s string, maxLength int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= maxLength && !strings.ContainsAny(s, "\r\n")
}

// parseSignInTime parses an RFC 3339 timestamp with a zone, refusing a
// date or time that does not exist.
func parseSignInTime(s string) (time.Time, bool) {
	m := signInTimestamp.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, false
	}
	got := []int{t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second()}
	for i, c := range m[1:] {
		n, _ := strconv.Atoi(c)
		if n != got[i] {
			return time.Time{}, false
		}
	}
	return t, true
}

func (v *signInProof) namespace() string {
	ns, _, _ := strings.Cut(v.str("chainId"), ":")
	return ns
}

func (v *signInProof) chainValid(networks []Network) bool {
	env, ok := Network(v.str("chainId")).Environment()
	if !ok || len(networks) == 0 {
		return false
	}
	want, ok := networks[0].Environment()
	return ok && env == want && signInTypes[v.namespace()] == v.str("type")
}

func (v *signInProof) originError(allowed []string) string {
	domain := strings.ToLower(v.str("domain"))
	var origins []string
	for _, o := range allowed {
		if OriginHost(o) == domain {
			origins = append(origins, o)
		}
	}
	if len(origins) == 0 {
		return CodeSignInDomainMismatch
	}
	if o, ok := OriginOf(v.str("uri")); !ok || !slices.Contains(origins, o) {
		return CodeSignInURIMismatch
	}
	return ""
}

func (v *signInProof) timeError(now time.Time) string {
	issued := v.times["issuedAt"]
	switch {
	case issued.Before(now.Add(-SignInMaxAge)):
		return CodeSignInIssuedAtTooOld
	case issued.After(now.Add(SignInMaxClockSkew)):
		return CodeSignInIssuedAtInFuture
	}
	if t, ok := v.times["expirationTime"]; ok && t.Before(now) {
		return CodeSignInExpired
	}
	if t, ok := v.times["notBefore"]; ok && t.After(now.Add(SignInMaxClockSkew)) {
		return CodeSignInNotYetValid
	}
	return ""
}

func (v *signInProof) provenAddress() string {
	a := v.str("address")
	if v.namespace() == "eip155" {
		if c, ok := Checksum(a); ok {
			return c
		}
	}
	return a
}

func (v *signInProof) signerError() string {
	if v.namespace() == "eip155" {
		if !ValidAddress(v.str("address"), FamilyEVM) {
			return CodeSignInInvalidAddress
		}
		proven := v.provenAddress()
		texts := []string{v.message(true)}
		if v.str("address") != proven {
			texts = append(texts, signInMessage(v.p, proven, true))
		}
		for _, t := range texts {
			if a, ok := recoverEVMAddress(t, v.str("signature")); ok && a == proven {
				return ""
			}
		}
		return CodeSignInInvalidSignature
	}
	key, ok := Base58Decode(v.str("address"))
	if !ok {
		return CodeSignInInvalidSignature
	}
	sigText := v.str("signature")
	if len(sigText) > svmSignatureMaxLength {
		return CodeSignInInvalidSignature
	}
	sig, ok := Base58Decode(sigText)
	if !ok {
		return CodeSignInInvalidSignature
	}
	texts := []string{v.message(true)}
	if !v.has("statement") {
		texts = append(texts, v.message(false))
	}
	for _, t := range texts {
		if VerifyEd25519(key, sig, []byte(t)) {
			return ""
		}
	}
	return CodeSignInInvalidSignature
}

func (v *signInProof) message(emptyStatementLine bool) string {
	return signInMessage(v.p, v.str("address"), emptyStatementLine)
}

// recoverEVMAddress returns the EIP-55 address that signed text by
// EIP-191 with the hexadecimal signature.
func recoverEVMAddress(text, signature string) (string, bool) {
	if !evmSignature.MatchString(signature) {
		return "", false
	}
	sig, err := hex.DecodeString(signature[2:])
	if err != nil {
		return "", false
	}
	pub, ok := RecoverSecp256k1(Keccak256(EIP191(text)), sig)
	if !ok {
		return "", false
	}
	return Checksum("0x" + hex.EncodeToString(Keccak256(pub[1:])[12:]))
}

// EIP191 returns text with the EIP-191 personal message prefix, the bytes
// whose Keccak-256 digest an Ethereum account signs.
func EIP191(text string) []byte {
	return []byte("\x19Ethereum Signed Message:\n" + strconv.Itoa(len(text)) + text)
}

// SignInMessage returns the CAIP-122 text a Sign-In-with-X payload signs;
// false for a chain of no supported namespace. Without a statement, the
// text keeps an empty statement line when emptyStatementLine is set, as
// the x402 clients write it; some Solana wallets leave it out.
//
// source: app/services/x402/sign_in_with_x/message.rb
func SignInMessage(payload map[string]any, emptyStatementLine bool) (string, bool) {
	v := signInProof{p: payload}
	if _, ok := signInAccounts[v.namespace()]; !ok {
		return "", false
	}
	return v.message(emptyStatementLine), true
}

func signInMessage(p map[string]any, address string, emptyStatementLine bool) string {
	v := signInProof{p: p}
	_, reference, _ := strings.Cut(v.str("chainId"), ":")
	lines := []string{
		v.str("domain") + " wants you to sign in with your " + signInAccounts[v.namespace()] + " account:",
		address,
		"",
	}
	switch {
	case v.p["statement"] != nil:
		lines = append(lines, v.str("statement"), "")
	case emptyStatementLine:
		lines = append(lines, "")
	}
	lines = append(lines,
		"URI: "+v.str("uri"),
		"Version: "+v.str("version"),
		"Chain ID: "+reference,
		"Nonce: "+v.str("nonce"),
		"Issued At: "+v.str("issuedAt"),
	)
	for _, f := range []struct{ field, label string }{
		{"expirationTime", "Expiration Time"}, {"notBefore", "Not Before"}, {"requestId", "Request ID"},
	} {
		if s, ok := v.p[f.field].(string); ok {
			lines = append(lines, f.label+": "+s)
		}
	}
	if rs := v.resources(); len(rs) > 0 {
		lines = append(lines, "Resources:")
		for _, r := range rs {
			lines = append(lines, "- "+r)
		}
	}
	return strings.Join(lines, "\n")
}
