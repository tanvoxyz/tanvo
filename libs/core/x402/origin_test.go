package x402_test

import (
	"slices"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

func TestNormalizeOrigin(t *testing.T) {
	t.Parallel()
	t.Log("source: spec/services/x402/origin_spec.rb:6-40")
	for in, want := range map[string]string{
		"https://api.example.com":             "https://api.example.com",
		"https://api.example.com/":            "https://api.example.com",
		"HTTPS://API.Example.COM":             "https://api.example.com",
		"https://api.example.com:443":         "https://api.example.com",
		"https://api.example.com:8443":        "https://api.example.com:8443",
		"http://localhost:3000":               "http://localhost:3000",
		"http://localhost:80":                 "http://localhost",
		"http://127.0.0.1:3000":               "http://127.0.0.1:3000",
		"http://[::1]:3000":                   "http://[::1]:3000",
		"https://api.example.com:65535":       "https://api.example.com:65535",
		"https://pay-1.xn--bcher-kva.example": "https://pay-1.xn--bcher-kva.example",
		"https://api.example.com:65536":       "",
		"https://api.example.com:0":           "",
		"https://*.example.com":               "",
		"https://api_v1.example.com":          "",
		"https://api..example.com":            "",
		"http://api.example.com":              "",
		"https://api.example.com/v1":          "",
		"https://api.example.com?x=1":         "",
		"https://api.example.com/#top":        "",
		"https://user:pass@api.example.com":   "",
		"ftp://api.example.com":               "",
		"api.example.com":                     "",
		" https://api.example.com":            "",
		"https://":                            "",
		"":                                    "",
	} {
		got, ok := x402.NormalizeOrigin(in)
		if got != want || ok != (want != "") {
			t.Errorf("NormalizeOrigin(%q): got = %q %v, want = %q", in, got, ok, want)
		}
	}
}

func TestOriginOf(t *testing.T) {
	t.Parallel()
	t.Log("source: spec/services/x402/origin_spec.rb:42-54")
	for in, want := range map[string]string{
		"https://api.example.com/v1/generate?x=1#y": "https://api.example.com",
		"https://API.example.com:443/v1":            "https://api.example.com",
		"http://localhost:3000/v1":                  "http://localhost:3000",
		"https://user@api.example.com/v1":           "",
		"ftp://api.example.com/v1":                  "",
		"urn:example:1":                             "",
		"not a url":                                 "",
	} {
		got, ok := x402.OriginOf(in)
		if got != want || ok != (want != "") {
			t.Errorf("OriginOf(%q): got = %q %v, want = %q", in, got, ok, want)
		}
	}
}

func TestOriginHost(t *testing.T) {
	t.Parallel()
	t.Log("source: spec/services/x402/origin_spec.rb:56-64")
	for in, want := range map[string]string{
		"https://api.example.com": "api.example.com",
		"http://localhost:3000":   "localhost:3000",
		"http://[::1]:3000":       "[::1]:3000",
	} {
		if got := x402.OriginHost(in); got != want {
			t.Errorf("OriginHost(%q): got = %q, want = %q", in, got, want)
		}
	}
}

func TestNormalizeOrigins(t *testing.T) {
	t.Parallel()
	t.Log("source: spec/models/x402/connection_spec.rb:255-262")
	got := x402.NormalizeOrigins([]string{"HTTPS://API.example.com:443/", "https://api.example.com", "ftp://x"})
	if want := []string{"https://api.example.com", "ftp://x"}; !slices.Equal(got, want) {
		t.Errorf("NormalizeOrigins: got = %v, want = %v", got, want)
	}
}
