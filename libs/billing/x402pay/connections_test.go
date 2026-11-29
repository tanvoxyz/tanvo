package x402pay_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/tanvoxyz/tanvo/libs/billing/x402pay"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
)

// The connection management services.
//
// source: spec/services/x402/connections/{create,update,destroy,verify,verify_payout_address}_service_spec.rb

type loggedEvent struct {
	Event     string
	Resources map[string]any
}

type securityLog struct {
	mu     sync.Mutex
	events []loggedEvent
}

func (l *securityLog) RecordIntegration(_ context.Context, _ core.OrganizationID, event string, resources map[string]any) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, loggedEvent{event, resources})
	return nil
}

const (
	keyID     = "organizations/test/apiKeys/x402"
	keySecret = "test-key-secret"
)

// connEnv is an x402 service with a security log.
type connEnv struct {
	*env
	seclog *securityLog
}

func newConnEnv(t *testing.T) *connEnv {
	e := newEnv(t, now)
	e.fac.supported = []func() (x402.SupportedResult, error){func() (x402.SupportedResult, error) {
		return supportedWith(devnet, feePayer, baseSepolia, x402.NetworkBase, x402.NetworkSolana), nil
	}}
	l := &securityLog{}
	e.svc.WithSecurityLog(l)
	return &connEnv{env: e, seclog: l}
}

func createInput() x402pay.ConnectionInput {
	return x402pay.ConnectionInput{
		Code: "cdp_main", Name: "Coinbase CDP", Networks: []x402.Network{baseSepolia},
		PayoutAddresses: map[x402.Family]string{x402.FamilyEVM: otherPayTo},
		AllowedOrigins:  []string{"https://api.example.com"},
		Credentials:     x402.Credentials{APIKeyID: keyID, APIKeySecret: keySecret},
	}
}

func (e *connEnv) create(in x402pay.ConnectionInput) (*x402.Connection, error) {
	return e.svc.CreateConnection(e.h.Ctx, e.h.OrgID(), in)
}

// stored creates the two-family connection of the update specs.
func (e *connEnv) stored(opts ...func(*x402pay.ConnectionInput)) *x402.Connection {
	e.t.Helper()
	in := createInput()
	in.Networks = []x402.Network{baseSepolia, devnet}
	in.PayoutAddresses = map[x402.Family]string{x402.FamilyEVM: otherPayTo, x402.FamilySVM: otherSVM}
	for _, o := range opts {
		o(&in)
	}
	var c *x402.Connection
	var err error
	e.fac.quiet(func() { c, err = e.create(in) })
	if err != nil {
		e.t.Fatalf("CreateConnection: %v", err)
	}
	e.seclog.events = nil
	return c
}

func (e *connEnv) update(u x402pay.ConnectionUpdate) (*x402.Connection, error) {
	return e.svc.UpdateConnection(e.h.Ctx, e.h.OrgID(), "cdp_main", u)
}

// row reads the connection, deleted or not.
func (e *connEnv) row(id core.X402ConnectionID) *x402.Connection {
	e.t.Helper()
	var c *x402.Connection
	e.h.Do(func(ctx context.Context, r port.Repos) error {
		var err error
		c, err = r.X402Connections.Get(ctx, e.h.OrgID(), id)
		return err
	})
	return c
}

func (e *connEnv) count() int {
	e.t.Helper()
	page, err := e.svc.ListConnections(e.h.Ctx, e.h.OrgID(), core.PageRequest{})
	if err != nil {
		e.t.Fatal(err)
	}
	return len(page.Items)
}

func refused(status int) func() (x402.SupportedResult, error) {
	kind := x402.ErrFacilitatorCredentials
	switch {
	case status == 429:
		kind = x402.ErrFacilitatorRateLimited
	case status >= 500:
		kind = x402.ErrFacilitatorUnavailable
	}
	return func() (x402.SupportedResult, error) {
		return x402.SupportedResult{}, &x402.FacilitatorError{Kind: kind, Message: "supported: HTTP " + strconv.Itoa(status), HTTPStatus: status}
	}
}

func lookup(outcome x402.AccountOutcome, status int) func() (x402.AccountLookup, error) {
	return func() (x402.AccountLookup, error) {
		return x402.AccountLookup{Outcome: outcome, HTTPStatus: status}, nil
	}
}

func TestCreateConnection(t *testing.T) {
	t.Parallel()
	// source: spec/services/x402/connections/create_service_spec.rb:31-72
	t.Run("with valid params", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		in := createInput()
		in.AllowedOrigins = []string{"HTTPS://API.Example.com:443/", "http://localhost:3000"}
		c, err := e.create(in)
		if err != nil {
			t.Fatal(err)
		}
		got := e.row(c.ID)
		if got.Code != "cdp_main" || got.Name != "Coinbase CDP" || got.Facilitator != x402.FacilitatorCoinbaseCDP ||
			got.Asset != x402.AssetUSDC || !got.AutoCreateCustomers || !slices.Equal(got.Networks, []x402.Network{baseSepolia}) {
			t.Errorf("got = %+v", got)
		}
		if want := []string{"https://api.example.com", "http://localhost:3000"}; !slices.Equal(got.AllowedOrigins, want) {
			t.Errorf("allowed origins: got = %v, want = %v", got.AllowedOrigins, want)
		}
		if creds := e.fac.creds; len(creds) != 1 || creds[0] != in.Credentials {
			t.Errorf("credentials: got = %v, want = %v", creds, in.Credentials)
		}
		if want := []string{"supported", "lookup_account"}; !slices.Equal(e.fac.calls, want) {
			t.Errorf("calls: got = %v, want = %v", e.fac.calls, want)
		}
		want := []loggedEvent{{"integration.created", map[string]any{"integration_name": "Coinbase CDP", "integration_type": "x402"}}}
		if diff := cmp.Diff(want, e.seclog.events); diff != "" {
			t.Errorf("security log (-want +got):\n%s", diff)
		}
	})
	for _, tc := range []struct {
		name, lines string
		setup       func(*connEnv, *x402pay.ConnectionInput)
		want        string
		calls       []string
	}{
		{
			"without allowed origins", "74-84", func(_ *connEnv, in *x402pay.ConnectionInput) { in.AllowedOrigins = nil },
			"allowed_origins: value_is_mandatory", nil,
		},
		{"with an invalid connection", "86-106", func(_ *connEnv, in *x402pay.ConnectionInput) {
			in.Code, in.PayoutAddresses = "", map[x402.Family]string{x402.FamilyEVM: "0x1234"}
		}, "code: value_is_mandatory, payout_addresses.evm: invalid_format", nil},
		{"with mainnet networks on a testnet organization", "connection_spec.rb:120-128", func(_ *connEnv, in *x402pay.ConnectionInput) {
			in.Networks = []x402.Network{x402.NetworkBase}
		}, "networks: environment_not_enabled", nil},
		{"with mixed environments", "connection_spec.rb:110-118", func(_ *connEnv, in *x402pay.ConnectionInput) {
			in.Networks = []x402.Network{x402.NetworkBase, baseSepolia}
		}, "networks: mixed_environments", nil},
		{"when the payout address is not in the key's CDP project", "108-122", func(e *connEnv, _ *x402pay.ConnectionInput) {
			e.fac.accounts = map[x402.Family]func() (x402.AccountLookup, error){x402.FamilyEVM: lookup(x402.AccountNotFound, 404)}
		}, "payout_addresses.evm: not_in_cdp_project", []string{"supported", "lookup_account"}},
		{"when CDP is unavailable", "124-134", func(e *connEnv, _ *x402pay.ConnectionInput) {
			e.fac.supported = []func() (x402.SupportedResult, error){refused(503)}
		}, "unavailable_error: supported: HTTP 503", []string{"supported"}},
		{
			"when the code is taken", "connection_spec.rb:20", func(e *connEnv, _ *x402pay.ConnectionInput) { e.stored() },
			"code: value_already_exist", nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			t.Log("source: spec/services/x402/connections/create_service_spec.rb:" + tc.lines)
			e := newConnEnv(t)
			in := createInput()
			tc.setup(e, &in)
			before := e.count()
			_, err := e.create(in)
			wantError(t, err, tc.want)
			if !slices.Equal(e.fac.calls, tc.calls) {
				t.Errorf("calls: got = %v, want = %v", e.fac.calls, tc.calls)
			}
			if got := e.count(); got != before {
				t.Errorf("connections: got = %d, want = %d", got, before)
			}
			if len(e.seclog.events) != 0 {
				t.Errorf("security log: got = %v, want none", e.seclog.events)
			}
		})
	}
	// source: spec/services/x402/connections/create_service_spec.rb:136-150
	t.Run("when another create takes the code during the CDP checks", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		e.fac.accounts = map[x402.Family]func() (x402.AccountLookup, error){x402.FamilyEVM: func() (x402.AccountLookup, error) {
			e.fac.accounts = nil
			if _, err := e.create(createInput()); err != nil {
				t.Errorf("concurrent create: %v", err)
			}
			return x402.AccountLookup{Outcome: x402.AccountFound, HTTPStatus: 200}, nil
		}}
		_, err := e.create(createInput())
		wantError(t, err, "code: value_already_exist")
	})
}

func TestVerifyConnection(t *testing.T) {
	t.Parallel()
	t.Log("source: spec/services/x402/connections/verify_service_spec.rb")
	for _, tc := range []struct {
		name      string
		supported func() (x402.SupportedResult, error)
		networks  []x402.Network
		accounts  map[x402.Family]func() (x402.AccountLookup, error)
		want      string
		calls     []string
	}{
		{name: "when CDP answers 401 to /supported", supported: refused(401), want: "cdp_api_key: invalid_credentials", calls: []string{"supported"}},
		{name: "when CDP answers 403 to /supported", supported: refused(403), want: "cdp_api_key: invalid_credentials", calls: []string{"supported"}},
		{name: "when the CDP account has no payment method", supported: refused(402), want: "cdp_api_key: payment_method_required", calls: []string{"supported"}},
		{name: "with an unusable secret", supported: func() (x402.SupportedResult, error) {
			return x402.SupportedResult{}, x402.ErrInvalidKey
		}, want: "cdp_api_key: invalid_credentials", calls: []string{"supported"}},
		{name: "when CDP is unavailable", supported: refused(500), want: "unavailable_error: supported: HTTP 500", calls: []string{"supported"}},
		{name: "when CDP rate limits /supported", supported: refused(429), want: "rate_limit_error: supported: HTTP 429", calls: []string{"supported"}},
		{name: "with a network CDP does not list", supported: func() (x402.SupportedResult, error) {
			return supportedWith(devnet, feePayer), nil
		}, want: "networks: unsupported_network", calls: []string{"supported"}},
		{
			name:     "when the payout address is not in the key's CDP project",
			accounts: map[x402.Family]func() (x402.AccountLookup, error){x402.FamilyEVM: lookup(x402.AccountNotFound, 404)},
			want:     "payout_addresses.evm: not_in_cdp_project", calls: []string{"supported", "lookup_account"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newConnEnv(t)
			if tc.supported != nil {
				e.fac.supported = []func() (x402.SupportedResult, error){tc.supported}
			}
			e.fac.accounts = tc.accounts
			_, err := e.create(createInput())
			wantError(t, err, tc.want)
			if !slices.Equal(e.fac.calls, tc.calls) {
				t.Errorf("calls: got = %v, want = %v", e.fac.calls, tc.calls)
			}
		})
	}
	t.Run("third-party error", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		e.fac.supported = []func() (x402.SupportedResult, error){refused(503)}
		_, err := e.create(createInput())
		tp, ok := errors.AsType[*x402pay.ThirdPartyError](err)
		if !ok || tp.ThirdParty != x402.FacilitatorCoinbaseCDP || tp.Code != "unavailable_error" {
			t.Errorf("got err = %#v, want a coinbase_cdp unavailable_error", err)
		}
	})
}

func TestVerifyPayoutAddresses(t *testing.T) {
	t.Parallel()
	t.Log("source: spec/services/x402/connections/verify_payout_address_service_spec.rb")
	both := []x402.Network{baseSepolia, devnet}
	for _, tc := range []struct {
		name     string
		networks []x402.Network
		accounts map[x402.Family]func() (x402.AccountLookup, error)
		want     string
		lookups  []string
	}{
		{
			name: "when every in-use address is a CDP account", networks: both,
			lookups: []string{"evm:" + otherPayTo, "svm:" + otherSVM},
		},
		{name: "with a family no network uses", networks: []x402.Network{baseSepolia}, lookups: []string{"evm:" + otherPayTo}},
		{
			name: "when an address is not in the key's CDP project", networks: both,
			accounts: map[x402.Family]func() (x402.AccountLookup, error){x402.FamilySVM: lookup(x402.AccountNotFound, 404)},
			want:     "payout_addresses.svm: not_in_cdp_project", lookups: []string{"evm:" + otherPayTo, "svm:" + otherSVM},
		},
		{
			name: "when no address is in the key's CDP project", networks: both,
			accounts: map[x402.Family]func() (x402.AccountLookup, error){
				x402.FamilyEVM: lookup(x402.AccountNotFound, 404), x402.FamilySVM: lookup(x402.AccountNotFound, 404),
			},
			want: "payout_addresses.evm: not_in_cdp_project, payout_addresses.svm: not_in_cdp_project", lookups: []string{"evm:" + otherPayTo, "svm:" + otherSVM},
		},
		{
			name: "when CDP rejects an address the local check accepted", networks: both,
			accounts: map[x402.Family]func() (x402.AccountLookup, error){x402.FamilyEVM: lookup(x402.AccountInvalid, 400)},
			want:     "payout_addresses.evm: rejected_by_cdp", lookups: []string{"evm:" + otherPayTo, "svm:" + otherSVM},
		},
		{
			name: "when CDP answers 403 to a lookup", networks: both,
			accounts: map[x402.Family]func() (x402.AccountLookup, error){x402.FamilyEVM: lookup(x402.AccountForbidden, 403)},
			want:     "cdp_api_key: missing_account_read_permission", lookups: []string{"evm:" + otherPayTo},
		},
		{
			name: "when CDP is unavailable", networks: both,
			accounts: map[x402.Family]func() (x402.AccountLookup, error){x402.FamilyEVM: lookup(x402.AccountUnavailable, 503)},
			want:     "unavailable_error: evm account lookup answered 503", lookups: []string{"evm:" + otherPayTo},
		},
		{
			name: "when CDP does not answer", networks: both,
			accounts: map[x402.Family]func() (x402.AccountLookup, error){x402.FamilyEVM: lookup(x402.AccountUnavailable, 0)},
			want:     "unavailable_error: evm account lookup answered nothing", lookups: []string{"evm:" + otherPayTo},
		},
		{
			name: "when CDP rate limits a lookup", networks: both,
			accounts: map[x402.Family]func() (x402.AccountLookup, error){x402.FamilySVM: lookup(x402.AccountRateLimited, 429)},
			want:     "rate_limit_error: svm account lookup answered 429", lookups: []string{"evm:" + otherPayTo, "svm:" + otherSVM},
		},
		{
			name: "when the EVM address is not in the project with the Solana lookup unavailable", networks: both,
			accounts: map[x402.Family]func() (x402.AccountLookup, error){
				x402.FamilyEVM: lookup(x402.AccountNotFound, 404), x402.FamilySVM: lookup(x402.AccountUnavailable, 503),
			},
			want: "unavailable_error: svm account lookup answered 503", lookups: []string{"evm:" + otherPayTo, "svm:" + otherSVM},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newConnEnv(t)
			e.fac.accounts = tc.accounts
			in := createInput()
			in.Networks = tc.networks
			in.PayoutAddresses = map[x402.Family]string{x402.FamilyEVM: otherPayTo, x402.FamilySVM: otherSVM}
			_, err := e.create(in)
			wantError(t, err, tc.want)
			if !slices.Equal(e.fac.lookups, tc.lookups) {
				t.Errorf("lookups: got = %v, want = %v", e.fac.lookups, tc.lookups)
			}
		})
	}
}

func TestUpdateConnection(t *testing.T) {
	t.Parallel()
	// source: spec/services/x402/connections/update_service_spec.rb:41-79
	t.Run("when only name is sent", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		c := e.stored()
		e.fac.supported = []func() (x402.SupportedResult, error){refused(503)}
		got, err := e.update(x402pay.ConnectionUpdate{Name: core.Some("Renamed")})
		if err != nil {
			t.Fatal(err)
		}
		if got.Name != "Renamed" || !slices.Equal(got.Networks, c.Networks) || got.Code != c.Code {
			t.Errorf("got = %+v", got)
		}
		if len(e.fac.calls) != 0 {
			t.Errorf("calls: got = %v, want none", e.fac.calls)
		}
		want := []loggedEvent{{"integration.updated", map[string]any{
			"integration_name": "Renamed", "integration_type": "x402",
			"name": map[string]any{"deleted": "Coinbase CDP", "added": "Renamed"},
		}}}
		if diff := cmp.Diff(want, e.seclog.events); diff != "" {
			t.Errorf("security log (-want +got):\n%s", diff)
		}
	})
	// source: spec/services/x402/connections/update_service_spec.rb:81-103
	t.Run("when only allowed_origins is sent", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		e.stored()
		got, err := e.update(x402pay.ConnectionUpdate{AllowedOrigins: core.Some([]string{"https://API.example.com/", "https://pay.example.com:8443"})})
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"https://api.example.com", "https://pay.example.com:8443"}; !slices.Equal(e.row(got.ID).AllowedOrigins, want) {
			t.Errorf("allowed origins: got = %v, want = %v", got.AllowedOrigins, want)
		}
		if len(e.fac.calls) != 0 {
			t.Errorf("calls: got = %v, want none", e.fac.calls)
		}
	})
	// source: spec/services/x402/connections/update_service_spec.rb:105-134
	t.Run("with a connection saved without allowed origins", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		c := e.stored()
		e.h.Do(func(ctx context.Context, r port.Repos) error {
			c.AllowedOrigins = []string{}
			return r.X402Connections.Update(ctx, c)
		})
		_, err := e.update(x402pay.ConnectionUpdate{Name: core.Some("Renamed")})
		wantError(t, err, "allowed_origins: value_is_mandatory")
		if e.row(c.ID).Name != "Coinbase CDP" {
			t.Errorf("name changed")
		}
		if _, err := e.update(x402pay.ConnectionUpdate{AllowedOrigins: core.Some([]string{"https://API.example.com/"})}); err != nil {
			t.Fatal(err)
		}
		if got := e.row(c.ID).AllowedOrigins; !slices.Equal(got, []string{"https://api.example.com"}) {
			t.Errorf("allowed origins: got = %v", got)
		}
	})
	// source: spec/services/x402/connections/update_service_spec.rb:136-179
	t.Run("when only cdp_api_key_secret is sent", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		c := e.stored()
		got, err := e.update(x402pay.ConnectionUpdate{APIKeySecret: core.Some("new-secret")})
		if err != nil {
			t.Fatal(err)
		}
		want := x402.Credentials{APIKeyID: keyID, APIKeySecret: "new-secret"}
		if string(got.Secrets) == string(c.Secrets) || len(e.fac.creds) != 1 || e.fac.creds[0] != want {
			t.Errorf("credentials: got = %v, want = %v", e.fac.creds, want)
		}
		if want := []string{"supported", "lookup_account", "lookup_account"}; !slices.Equal(e.fac.calls, want) {
			t.Errorf("calls: got = %v, want = %v", e.fac.calls, want)
		}
		wantLog := []loggedEvent{{"integration.updated", map[string]any{"integration_name": "Coinbase CDP", "integration_type": "x402"}}}
		if diff := cmp.Diff(wantLog, e.seclog.events); diff != "" {
			t.Errorf("security log (-want +got):\n%s", diff)
		}
	})
	t.Run("when the addresses are not in the new key's CDP project", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/services/x402/connections/update_service_spec.rb:167-179")
		e := newConnEnv(t)
		c := e.stored()
		e.fac.accounts = map[x402.Family]func() (x402.AccountLookup, error){x402.FamilyEVM: lookup(x402.AccountNotFound, 404)}
		_, err := e.update(x402pay.ConnectionUpdate{APIKeySecret: core.Some("new-secret")})
		wantError(t, err, "payout_addresses.evm: not_in_cdp_project")
		if string(e.row(c.ID).Secrets) != string(c.Secrets) {
			t.Errorf("secret changed")
		}
	})
	for _, tc := range []struct {
		name, lines string
		update      x402pay.ConnectionUpdate
	}{
		{"when the stored secret is sent again", "181-188", x402pay.ConnectionUpdate{APIKeySecret: core.Some(keySecret)}},
		{"when the stored EVM address is sent in lowercase", "190-197", x402pay.ConnectionUpdate{PayoutAddresses: core.Some(map[x402.Family]string{
			x402.FamilyEVM: strings.ToLower(otherPayTo), x402.FamilySVM: otherSVM,
		})}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			t.Log("source: spec/services/x402/connections/update_service_spec.rb:" + tc.lines)
			e := newConnEnv(t)
			e.stored()
			if _, err := e.update(tc.update); err != nil {
				t.Fatal(err)
			}
			if len(e.fac.calls) != 0 {
				t.Errorf("calls: got = %v, want none", e.fac.calls)
			}
		})
	}
	// source: spec/services/x402/connections/update_service_spec.rb:199-222
	t.Run("when a Solana network is added", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		c := e.stored(func(in *x402pay.ConnectionInput) { in.Networks = []x402.Network{baseSepolia} })
		e.fac.accounts = map[x402.Family]func() (x402.AccountLookup, error){x402.FamilySVM: lookup(x402.AccountNotFound, 404)}
		_, err := e.update(x402pay.ConnectionUpdate{Networks: core.Some([]x402.Network{baseSepolia, devnet})})
		wantError(t, err, "payout_addresses.svm: not_in_cdp_project")
		if got := e.row(c.ID).Networks; !slices.Equal(got, []x402.Network{baseSepolia}) {
			t.Errorf("networks: got = %v", got)
		}
		if want := []string{"evm:" + otherPayTo, "svm:" + otherSVM}; !slices.Equal(e.fac.lookups, want) {
			t.Errorf("lookups: got = %v, want = %v", e.fac.lookups, want)
		}
	})
	// source: spec/services/x402/connections/update_service_spec.rb:224-236
	t.Run("when payout_addresses is sent", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		c := e.stored(func(in *x402pay.ConnectionInput) { in.Networks = []x402.Network{baseSepolia} })
		if _, err := e.update(x402pay.ConnectionUpdate{PayoutAddresses: core.Some(map[x402.Family]string{x402.FamilyEVM: evmPayout})}); err != nil {
			t.Fatal(err)
		}
		if got := e.row(c.ID).PayoutAddresses; !cmp.Equal(got, map[x402.Family]string{x402.FamilyEVM: evmPayout}) {
			t.Errorf("payout addresses: got = %v", got)
		}
		if want := []string{"evm:" + evmPayout}; !slices.Equal(e.fac.lookups, want) {
			t.Errorf("lookups: got = %v, want = %v", e.fac.lookups, want)
		}
	})
	// source: spec/services/x402/connections/update_service_spec.rb:247-272
	t.Run("when the update is invalid", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		c := e.stored()
		_, err := e.update(x402pay.ConnectionUpdate{Name: core.Some(""), Networks: core.Some([]x402.Network{"eip155:1"})})
		wantError(t, err, "name: value_is_mandatory, networks: invalid_value")
		if len(e.fac.calls) != 0 {
			t.Errorf("calls: got = %v, want none", e.fac.calls)
		}
		if got := e.row(c.ID); got.Name != c.Name || !slices.Equal(got.Networks, c.Networks) {
			t.Errorf("changed: got = %+v", got)
		}
	})
	// source: spec/models/x402/connection_spec.rb:130-140
	t.Run("when a mainnet connection is moved to a testnet", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		e.mainnet()
		e.stored(func(in *x402pay.ConnectionInput) { in.Networks = []x402.Network{x402.NetworkBase} })
		e.h.Do(func(ctx context.Context, r port.Repos) error {
			o, err := r.Organizations.Get(ctx, e.h.OrgID())
			if err != nil {
				return err
			}
			o.X402Mainnet = false
			return r.Organizations.Update(ctx, o)
		})
		_, err := e.update(x402pay.ConnectionUpdate{Networks: core.Some([]x402.Network{baseSepolia})})
		wantError(t, err, "networks: mainnet_not_downgradable")
	})
	// source: spec/services/x402/connections/update_service_spec.rb:308-336
	t.Run("when another update saves during the CDP checks", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		c := e.stored(func(in *x402pay.ConnectionInput) { in.Networks = []x402.Network{baseSepolia} })
		e.fac.accounts = map[x402.Family]func() (x402.AccountLookup, error){x402.FamilySVM: func() (x402.AccountLookup, error) {
			e.fac.accounts = nil
			if _, err := e.update(x402pay.ConnectionUpdate{PayoutAddresses: core.Some(map[x402.Family]string{
				x402.FamilyEVM: evmPayout, x402.FamilySVM: otherSVM,
			})}); err != nil {
				t.Errorf("concurrent update: %v", err)
			}
			return x402.AccountLookup{Outcome: x402.AccountFound, HTTPStatus: 200}, nil
		}}
		_, err := e.update(x402pay.ConnectionUpdate{Networks: core.Some([]x402.Network{baseSepolia, devnet})})
		wantError(t, err, "base: changed_concurrently")
		got := e.row(c.ID)
		if !slices.Equal(got.Networks, []x402.Network{baseSepolia}) || got.PayoutAddresses[x402.FamilyEVM] != evmPayout {
			t.Errorf("got = %+v, want the other update kept", got)
		}
	})
	// source: spec/services/x402/connections/update_service_spec.rb:360-383
	t.Run("when the connection is deleted during the CDP checks", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		c := e.stored()
		e.fac.accounts = map[x402.Family]func() (x402.AccountLookup, error){x402.FamilyEVM: func() (x402.AccountLookup, error) {
			if _, err := e.svc.DeleteConnection(e.h.Ctx, e.h.OrgID(), "cdp_main"); err != nil {
				t.Errorf("concurrent delete: %v", err)
			}
			return x402.AccountLookup{Outcome: x402.AccountFound, HTTPStatus: 200}, nil
		}}
		_, err := e.update(x402pay.ConnectionUpdate{
			Networks: core.Some([]x402.Network{baseSepolia}), PayoutAddresses: core.Some(map[x402.Family]string{x402.FamilyEVM: evmPayout}),
		})
		if !errors.Is(err, core.ErrNotFound) {
			t.Errorf("got err = %v, want not found", err)
		}
		if got := e.row(c.ID); got.DeletedAt == nil || len(got.Networks) != 2 {
			t.Errorf("got = %+v, want deleted and unchanged", got)
		}
	})
	// source: spec/services/x402/connections/update_service_spec.rb:385-393
	t.Run("without a connection", func(t *testing.T) {
		t.Parallel()
		e := newConnEnv(t)
		_, err := e.update(x402pay.ConnectionUpdate{Name: core.Some("Renamed")})
		wantError(t, err, "x402_connection_not_found")
	})
}

func TestDeleteConnection(t *testing.T) {
	t.Parallel()
	t.Log("source: spec/services/x402/connections/destroy_service_spec.rb")
	e := newConnEnv(t)
	c := e.stored()
	got, err := e.svc.DeleteConnection(e.h.Ctx, e.h.OrgID(), "cdp_main")
	if err != nil {
		t.Fatal(err)
	}
	if got.DeletedAt == nil || e.row(c.ID).DeletedAt == nil {
		t.Errorf("not deleted")
	}
	if _, err := e.svc.GetConnection(e.h.Ctx, e.h.OrgID(), "cdp_main"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("get: got err = %v, want not found", err)
	}
	want := []loggedEvent{{"integration.deleted", map[string]any{"integration_name": "Coinbase CDP", "integration_type": "x402"}}}
	if diff := cmp.Diff(want, e.seclog.events); diff != "" {
		t.Errorf("security log (-want +got):\n%s", diff)
	}
	_, err = e.svc.DeleteConnection(e.h.Ctx, e.h.OrgID(), "cdp_main")
	wantError(t, err, "x402_connection_not_found")

	// A connection saved without allowed origins is deleted too.
	o := e.stored()
	e.h.Do(func(ctx context.Context, r port.Repos) error {
		o.AllowedOrigins = []string{}
		return r.X402Connections.Update(ctx, o)
	})
	if _, err := e.svc.DeleteConnection(e.h.Ctx, e.h.OrgID(), "cdp_main"); err != nil {
		t.Errorf("delete without origins: %v", err)
	}
}

func TestListConnections(t *testing.T) {
	t.Parallel()
	e := newConnEnv(t)
	first := e.stored()
	e.h.Clock.Advance(time.Second)
	second := e.stored(func(in *x402pay.ConnectionInput) { in.Code = "cdp_second" })
	page, err := e.svc.ListConnections(e.h.Ctx, e.h.OrgID(), core.PageRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range page.Items {
		got = append(got, c.Code)
	}
	if want := []string{second.Code, first.Code}; !slices.Equal(got, want) {
		t.Errorf("codes: got = %v, want = %v", got, want)
	}
}
