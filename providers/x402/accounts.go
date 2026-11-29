package x402

import (
	"context"
	"errors"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// accountsReadTimeout bounds the read of an account lookup.
//
// source: app/services/x402/cdp/accounts_client.rb:8-9
const accountsReadTimeout = 5 * time.Second

// accountPaths are the account API paths of each family.
//
// source: app/services/x402/cdp/accounts_client.rb:7
var accountPaths = map[x402.Family]string{
	x402.FamilyEVM: "/platform/v2/evm/accounts",
	x402.FamilySVM: "/platform/v2/solana/accounts",
}

// LookupAccount looks up the account with address in the credentials'
// project, without retries. A found account echoes the address.
//
// source: app/services/x402/cdp/accounts_client.rb
func (c *cdp) LookupAccount(ctx context.Context, family x402.Family, address string) (x402.AccountLookup, error) {
	ctx, span := c.start(ctx, "lookup_account")
	defer span.End()
	span.SetAttributes(attribute.String("x402.family", string(family)))
	base, ok := accountPaths[family]
	if !ok {
		return x402.AccountLookup{Family: family, Outcome: x402.AccountUnavailable}, nil
	}
	path := base + "/" + address
	a, err := c.do(ctx, http.MethodGet, c.f.root+path, path, nil, accountsReadTimeout)
	if err != nil {
		if nr := (*noResponse)(nil); errors.As(err, &nr) {
			c.logFailure(ctx, "lookup_account", "no_response", "family", string(family), "error", nr.desc)
			return x402.AccountLookup{Family: family, Outcome: x402.AccountUnavailable}, nil
		}
		return x402.AccountLookup{}, c.fail(ctx, span, err)
	}
	if a.status >= 200 && a.status < 300 {
		if !a.parsed || x402.NormalizeAddress(str(a.body["address"]), family) != address {
			c.logFailure(ctx, "lookup_account", "malformed_response", "family", string(family), "status", a.status)
			return x402.AccountLookup{Family: family, Outcome: x402.AccountUnavailable, HTTPStatus: http.StatusOK}, nil
		}
		return x402.AccountLookup{Family: family, Outcome: x402.AccountFound, HTTPStatus: http.StatusOK}, nil
	}
	errorType, correlation := str(a.body["errorType"]), str(a.body["correlationId"])
	outcome := refusalOutcome(a.status, errorType)
	c.logFailure(ctx, "lookup_account", string(outcome), "family", string(family), "status", a.status,
		"error_type", errorType, "correlation_id", correlation)
	return x402.AccountLookup{
		Family: family, Outcome: outcome, HTTPStatus: a.status, ErrorType: errorType, CorrelationID: correlation,
	}, nil
}

// refusalOutcome classifies a refused lookup.
//
// source: app/services/x402/cdp/accounts_client.rb:54-62
func refusalOutcome(status int, errorType string) x402.AccountOutcome {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return x402.AccountForbidden
	case status == http.StatusTooManyRequests:
		return x402.AccountRateLimited
	case status == http.StatusNotFound && errorType == "not_found":
		return x402.AccountNotFound
	case status == http.StatusBadRequest && errorType == "invalid_request":
		return x402.AccountInvalid
	default:
		return x402.AccountUnavailable
	}
}
