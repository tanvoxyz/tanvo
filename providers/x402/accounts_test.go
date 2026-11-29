package x402

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

const payoutEVM = "0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed"

func (f *fakeCDP) account(path string, a cdpAnswer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[path] = a
}

func TestLookupAccount(t *testing.T) {
	t.Parallel()
	t.Log("source: spec/services/x402/cdp/accounts_client_spec.rb")
	other := `{"address":"0xfB6916095ca1df60bB79Ce92cE3Ea74c37c5d359","name":"other"}`
	for name, tc := range map[string]struct {
		family  x402.Family
		address string
		answer  cdpAnswer
		want    x402.AccountLookup
		log     []string
	}{
		"found": {
			answer: cdpAnswer{status: 200, body: `{"address":"` + payoutEVM + `","name":"payout"}`},
			want:   x402.AccountLookup{Outcome: x402.AccountFound, HTTPStatus: 200},
		},
		"found echoed in lowercase": {
			answer: cdpAnswer{status: 200, body: `{"address":"` + strings.ToLower(payoutEVM) + `"}`},
			want:   x402.AccountLookup{Outcome: x402.AccountFound, HTTPStatus: 200},
		},
		"solana": {
			family: x402.FamilySVM, address: "2wKupLR9q6wXYppw8Gr2NvWxKBUqm4PPJKkQfoxHDBg4",
			answer: cdpAnswer{status: 200, body: `{"address":"2wKupLR9q6wXYppw8Gr2NvWxKBUqm4PPJKkQfoxHDBg4"}`},
			want:   x402.AccountLookup{Outcome: x402.AccountFound, HTTPStatus: 200},
		},
		"404 not_found": {
			answer: cdpAnswer{status: 404, body: `{"errorType":"not_found","correlationId":"corr-404"}`},
			want:   x402.AccountLookup{Outcome: x402.AccountNotFound, HTTPStatus: 404, ErrorType: "not_found", CorrelationID: "corr-404"},
			log:    []string{"family=evm", "status=404", "correlation_id=corr-404"},
		},
		"404 page": {
			answer: cdpAnswer{status: 404, body: "<html>Not Found</html>"},
			want:   x402.AccountLookup{Outcome: x402.AccountUnavailable, HTTPStatus: 404},
		},
		"400 invalid_request": {
			answer: cdpAnswer{status: 400, body: `{"errorType":"invalid_request","correlationId":"corr-400"}`},
			want:   x402.AccountLookup{Outcome: x402.AccountInvalid, HTTPStatus: 400, ErrorType: "invalid_request", CorrelationID: "corr-400"},
		},
		"400 other": {
			answer: cdpAnswer{status: 400, body: `{"errorType":"malformed_token"}`},
			want:   x402.AccountLookup{Outcome: x402.AccountUnavailable, HTTPStatus: 400, ErrorType: "malformed_token"},
		},
		"401 text": {
			answer: cdpAnswer{status: 401, body: "Unauthorized\n"},
			want:   x402.AccountLookup{Outcome: x402.AccountForbidden, HTTPStatus: 401},
		},
		"403": {
			answer: cdpAnswer{status: 403, body: `{"errorType":"forbidden","correlationId":"corr-403"}`},
			want:   x402.AccountLookup{Outcome: x402.AccountForbidden, HTTPStatus: 403, ErrorType: "forbidden", CorrelationID: "corr-403"},
		},
		"429": {
			answer: cdpAnswer{status: 429, body: `{"errorType":"rate_limit_exceeded"}`},
			want:   x402.AccountLookup{Outcome: x402.AccountRateLimited, HTTPStatus: 429, ErrorType: "rate_limit_exceeded"},
		},
		"503": {
			answer: cdpAnswer{status: 503},
			want:   x402.AccountLookup{Outcome: x402.AccountUnavailable, HTTPStatus: 503},
		},
		"200 page":  {answer: cdpAnswer{status: 200, body: "<html></html>"}, want: x402.AccountLookup{Outcome: x402.AccountUnavailable, HTTPStatus: 200}},
		"200 {}":    {answer: cdpAnswer{status: 200, body: "{}"}, want: x402.AccountLookup{Outcome: x402.AccountUnavailable, HTTPStatus: 200}, log: []string{"family=evm", "reason=malformed_response", "status=200"}},
		"200 []":    {answer: cdpAnswer{status: 200, body: "[]"}, want: x402.AccountLookup{Outcome: x402.AccountUnavailable, HTTPStatus: 200}},
		"200 null":  {answer: cdpAnswer{status: 200, body: "null"}, want: x402.AccountLookup{Outcome: x402.AccountUnavailable, HTTPStatus: 200}},
		"200 empty": {answer: cdpAnswer{status: 200}, want: x402.AccountLookup{Outcome: x402.AccountUnavailable, HTTPStatus: 200}},
		"200 other": {answer: cdpAnswer{status: 200, body: other}, want: x402.AccountLookup{Outcome: x402.AccountUnavailable, HTTPStatus: 200}},
		"no answer": {answer: cdpAnswer{drop: true}, want: x402.AccountLookup{Outcome: x402.AccountUnavailable}, log: []string{"reason=no_response"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFakeCDP(t)
			if tc.family == "" {
				tc.family, tc.address = x402.FamilyEVM, payoutEVM
			}
			path := accountPaths[tc.family] + "/" + tc.address
			f.account(path, tc.answer)
			got, err := f.fac.LookupAccount(context.Background(), tc.family, tc.address)
			if err != nil {
				t.Fatal(err)
			}
			tc.want.Family = tc.family
			if got != tc.want {
				t.Errorf("got = %+v, want = %+v", got, tc.want)
			}
			f.mu.Lock()
			reqs := f.reqs
			f.mu.Unlock()
			if len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].path != path {
				t.Fatalf("got requests = %+v, want one GET %s", reqs, path)
			}
			if got := claims(t, reqs[0].auth)["uri"]; got != "GET "+CDPHost+path {
				t.Errorf("got uri = %v, want = GET %s%s", got, CDPHost, path)
			}
			for _, s := range tc.log {
				if !strings.Contains(f.log.String(), s) {
					t.Errorf("got log = %q, want it to hold %q", f.log.String(), s)
				}
			}
		})
	}
}

func TestLookupAccountInvalidKey(t *testing.T) {
	t.Parallel()
	t.Log("source: spec/services/x402/cdp/accounts_client_spec.rb:189-196")
	f := newFakeCDP(t)
	_, err := f.open("key-secret").LookupAccount(context.Background(), x402.FamilyEVM, payoutEVM)
	if !errors.Is(err, x402.ErrInvalidKey) {
		t.Errorf("got err = %v, want = %v", err, x402.ErrInvalidKey)
	}
	if len(f.reqs) != 0 {
		t.Errorf("got %d requests, want = 0", len(f.reqs))
	}
}
