package rpc_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect/v2"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"github.com/tanvoxyz/tanvo/apps/server/internal/app"
	"github.com/tanvoxyz/tanvo/apps/server/internal/rpc"
	"github.com/tanvoxyz/tanvo/apps/server/internal/rpctest"
	"github.com/tanvoxyz/tanvo/libs/auth"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/permission"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/x402"
	logv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/log/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/log/v1/logv1connect"
	x402v1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/x402/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/x402/v1/x402v1connect"
	x402prov "github.com/tanvoxyz/tanvo/providers/x402"
)

// The connections setup.
//
// source: spec/requests/api/v1/x402/connections_controller_spec.rb:5-16
const (
	connEVM = "0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed"
	connSVM = "2wKupLR9q6wXYppw8Gr2NvWxKBUqm4PPJKkQfoxHDBg4"
)

// cdpFake answers the CDP API: /supported with every test network and
// the account lookups of connEVM and connSVM, unless answers change them.
type cdpFake struct {
	mu       sync.Mutex
	answers  map[string]cdpReply
	requests []string
}

type cdpReply struct {
	status int
	body   string
}

func newCDPFake(t *testing.T) (*cdpFake, *httptest.Server) {
	t.Helper()
	supported, err := os.ReadFile("../../../../providers/x402/testdata/supported.json")
	if err != nil {
		t.Fatal(err)
	}
	f := &cdpFake{answers: map[string]cdpReply{"/platform/v2/x402/supported": {200, string(supported)}}}
	f.account(x402.FamilyEVM, connEVM, 200)
	f.account(x402.FamilySVM, connSVM, 200)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.Method+" "+r.URL.Path)
		a, ok := f.answers[r.URL.Path]
		f.mu.Unlock()
		if !ok {
			a = cdpReply{404, `{"errorType":"not_found"}`}
		}
		w.WriteHeader(a.status)
		_, _ = w.Write([]byte(a.body))
	}))
	t.Cleanup(srv.Close)
	return f, srv
}

// account scripts the lookup of address; a 404 is CDP's not_found.
func (f *cdpFake) account(family x402.Family, address string, status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	kind := map[x402.Family]string{x402.FamilyEVM: "evm", x402.FamilySVM: "solana"}[family]
	body := `{"address":"` + address + `"}`
	if status == http.StatusNotFound {
		body = `{"errorType":"not_found","errorMessage":"account not found"}`
	}
	f.answers["/platform/v2/"+kind+"/accounts/"+address] = cdpReply{status, body}
}

func (f *cdpFake) answer(path string, status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[path] = cdpReply{status, body}
}

// calls returns the requests made so far and forgets them.
func (f *cdpFake) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.requests
	f.requests = nil
	return out
}

type connSetup struct {
	s      *rpctest.Server
	cdp    *cdpFake
	secret string
	writer *rpc.APILogWriter
}

func newConnSetup(t *testing.T) *connSetup {
	t.Helper()
	cdp, srv := newCDPFake(t)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &connSetup{cdp: cdp, secret: base64.StdEncoding.EncodeToString(key)}
	c.s = rpctest.New(t, func(o *app.APIOptions) {
		o.X402Facilitators = x402prov.NewFacilitators(x402prov.WithBaseURL(srv.URL+x402prov.CDPBasePath),
			x402prov.WithLogger(slog.New(slog.DiscardHandler)))
		if c.writer, err = rpc.NewAPILogWriter(o.Tx, o.Log, metricnoop.NewMeterProvider(), rpc.APILogWriterConfig{}); err != nil {
			t.Fatal(err)
		}
		o.APILogs = c.writer
	})
	return c
}

func (c *connSetup) client() x402v1connect.X402ServiceClient {
	return x402v1connect.NewX402ServiceClient(c.s.Connect(c.s.APIKey))
}

func (c *connSetup) params(mut ...func(*x402v1.X402Connection_builder)) *x402v1.X402Connection {
	b := x402v1.X402Connection_builder{
		Code: new("my_cdp"), Name: new("My CDP"), Networks: []string{"eip155:84532"},
		PayoutAddresses: map[string]string{"evm": connEVM}, AllowedOrigins: []string{"https://api.example.com"},
		CdpApiKeyId: new("organizations/o/apiKeys/k"), CdpApiKeySecret: new(c.secret),
	}
	for _, m := range mut {
		m(&b)
	}
	return b.Build()
}

func (c *connSetup) create(t *testing.T, conn *x402v1.X402Connection) (*x402v1.X402Connection, error) {
	t.Helper()
	resp, err := c.client().CreateX402Connection(t.Context(), x402v1.CreateX402ConnectionRequest_builder{X402Connection: conn}.Build())
	return resp.GetX402Connection(), err
}

// mustCreate creates the default connection, changed by mut, and forgets
// the CDP calls.
func (c *connSetup) mustCreate(t *testing.T, mut ...func(*x402v1.X402Connection_builder)) *x402v1.X402Connection {
	t.Helper()
	got, err := c.create(t, c.params(mut...))
	if err != nil {
		t.Fatalf("CreateX402Connection: %v", err)
	}
	c.cdp.calls()
	return got
}

// mainnet sets the organization's environment.
func (c *connSetup) mainnet(t *testing.T, on bool) {
	t.Helper()
	if err := c.s.Store.InTx(t.Context(), func(ctx context.Context, r port.Repos) error {
		o, err := r.Organizations.Get(ctx, c.s.Org.ID)
		if err != nil {
			return err
		}
		o.X402Mainnet = on
		return r.Organizations.Update(ctx, o)
	}); err != nil {
		t.Fatal(err)
	}
}

// update stores raw changes to the connection, as lago's factory traits
// do, bypassing the service's checks.
func (c *connSetup) update(t *testing.T, id string, fn func(*x402.Connection)) {
	t.Helper()
	cid, err := core.ParseID[core.X402ConnectionID](id)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.s.Store.InTx(t.Context(), func(ctx context.Context, r port.Repos) error {
		conn, err := r.X402Connections.Get(ctx, c.s.Org.ID, cid)
		if err != nil {
			return err
		}
		fn(conn)
		return r.X402Connections.Update(ctx, conn)
	}); err != nil {
		t.Fatal(err)
	}
}

func wantViolations(t *testing.T, err error, want ...rpc.FieldViolation) {
	t.Helper()
	wantCode(t, err, connect.CodeInvalidArgument, rpc.ReasonValidationErrors)
	got := rpc.ErrorViolations(err)
	for i := range got {
		got[i].Description = ""
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got violations = %v, want = %v", got, want)
	}
}

func violation(field, code string) rpc.FieldViolation {
	return rpc.FieldViolation{Field: "x402_connection." + field, Reason: code}
}

func TestCreateX402Connection(t *testing.T) {
	t.Parallel()

	t.Run("creates and renders the connection without secrets", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:42-56")
		c := newConnSetup(t)
		status, body := c.s.REST(t, c.s.APIKey, http.MethodPost, "/v1/x402_connections", map[string]any{
			"code": "my_cdp", "name": "My CDP", "networks": []string{"eip155:84532"},
			"payout_addresses": map[string]string{"evm": connEVM}, "allowed_origins": []string{"https://api.example.com"},
			"cdp_api_key_id": "organizations/o/apiKeys/k", "cdp_api_key_secret": c.secret,
		})
		if status != http.StatusOK {
			t.Fatalf("got status = %d (%s), want = 200", status, body)
		}
		var resp struct {
			Connection map[string]any `json:"x402_connection"`
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			t.Fatal(err)
		}
		got := resp.Connection
		// Unpopulated fields render, so the input-only credentials render as
		// null (lago leaves the keys out).
		for k, v := range got {
			if (strings.Contains(k, "secret") || strings.Contains(k, "cdp_api_key")) && v != nil && v != "" {
				t.Errorf("got %s = %v, want no secret", k, v)
			}
		}
		want := map[string]any{
			"organization_id": c.s.Org.ID.String(), "code": "my_cdp", "name": "My CDP", "facilitator": "X402_FACILITATOR_COINBASE_CDP",
			"asset": "X402_ASSET_USDC", "networks": []any{"eip155:84532"}, "payout_addresses": map[string]any{"evm": connEVM},
			"auto_create_customers": true, "allowed_origins": []any{"https://api.example.com"},
		}
		for k, v := range want {
			if !reflect.DeepEqual(got[k], v) {
				t.Errorf("got %s = %v, want = %v", k, got[k], v)
			}
		}
	})

	t.Run("normalises the origins", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:58-67")
		c := newConnSetup(t)
		got := c.mustCreate(t, func(b *x402v1.X402Connection_builder) { b.AllowedOrigins = []string{"HTTPS://API.example.com:443/"} })
		if o := got.GetAllowedOrigins(); !slices.Equal(o, []string{"https://api.example.com"}) {
			t.Errorf("got allowed_origins = %v, want = [https://api.example.com]", o)
		}
	})

	t.Run("masks the CDP credentials in the API log", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:69-77")
		c := newConnSetup(t)
		c.mustCreate(t)
		c.writer.Flush(t.Context())
		logs, err := logv1connect.NewLogServiceClient(c.s.Connect(c.s.APIKey)).ListApiLogs(t.Context(), logv1.ListApiLogsRequest_builder{}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if n := len(logs.GetApiLogs()); n != 1 {
			t.Fatalf("got api logs = %d, want = 1", n)
		}
		conn := logs.GetApiLogs()[0].GetRequestBody().AsMap()["x402_connection"].(map[string]any)
		if conn["cdp_api_key_id"] != "[FILTERED]" || conn["cdp_api_key_secret"] != "[FILTERED]" || conn["code"] != "my_cdp" {
			t.Errorf("got logged connection = %v, want masked credentials", conn)
		}
	})

	t.Run("checksums a lowercase EVM address", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:79-92")
		c := newConnSetup(t)
		got, err := c.create(t, c.params(func(b *x402v1.X402Connection_builder) {
			b.PayoutAddresses = map[string]string{"evm": strings.ToLower(connEVM)}
		}))
		if err != nil {
			t.Fatal(err)
		}
		if a := got.GetPayoutAddresses()["evm"]; a != connEVM {
			t.Errorf("got evm payout = %s, want = %s", a, connEVM)
		}
		if n := slices.Index(c.cdp.calls(), "GET /platform/v2/evm/accounts/"+connEVM); n < 0 {
			t.Errorf("got no lookup of the checksummed address")
		}
	})

	refusals := []struct {
		name, source string
		mainnet      bool
		mut          func(*x402v1.X402Connection_builder)
		want         []rpc.FieldViolation
		noCDP        bool
	}{
		{
			name: "a Solana network without an SVM payout address", source: ":94-105",
			mut: func(b *x402v1.X402Connection_builder) {
				b.Networks = []string{"eip155:84532", "solana:EtWTRABZaYq6iMfeYKouRu166VU2xqa1"}
			},
			want: []rpc.FieldViolation{violation("payout_addresses.svm", core.CodeRequired)},
		},
		{
			name: "mixed environments", source: ":107-117",
			mut:  func(b *x402v1.X402Connection_builder) { b.Networks = []string{"eip155:84532", "eip155:8453"} },
			want: []rpc.FieldViolation{violation("networks", x402.CodeMixedEnvironments)},
		},
		{
			name: "a mainnet network", source: ":119-133",
			mut:  func(b *x402v1.X402Connection_builder) { b.Networks = []string{"eip155:8453"} },
			want: []rpc.FieldViolation{violation("networks", x402.CodeEnvironmentNotEnabled)}, noCDP: true,
		},
		{
			name: "a testnet network on mainnet", source: ":146-155", mainnet: true,
			want: []rpc.FieldViolation{violation("networks", x402.CodeEnvironmentNotEnabled)},
		},
		{
			name: "a wrong checksum EVM address", source: ":157-171",
			mut: func(b *x402v1.X402Connection_builder) {
				b.PayoutAddresses = map[string]string{"evm": "0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAeD"}
			},
			want: []rpc.FieldViolation{violation("payout_addresses.evm", x402.CodeInvalidChecksum)}, noCDP: true,
		},
		{
			name: "no allowed origins", source: ":184-193",
			mut:  func(b *x402v1.X402Connection_builder) { b.AllowedOrigins = nil },
			want: []rpc.FieldViolation{violation("allowed_origins", core.CodeRequired)},
		},
	}
	for _, tc := range refusals {
		t.Run("refuses "+tc.name, func(t *testing.T) {
			t.Parallel()
			t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb" + tc.source)
			c := newConnSetup(t)
			c.mainnet(t, tc.mainnet)
			var mut []func(*x402v1.X402Connection_builder)
			if tc.mut != nil {
				mut = append(mut, tc.mut)
			}
			_, err := c.create(t, c.params(mut...))
			wantViolations(t, err, tc.want...)
			if calls := c.cdp.calls(); tc.noCDP && len(calls) != 0 {
				t.Errorf("got CDP calls = %v, want none", calls)
			}
			list, err := c.client().ListX402Connections(t.Context(), x402v1.ListX402ConnectionsRequest_builder{}.Build())
			if err != nil || len(list.GetX402Connections()) != 0 {
				t.Errorf("got connections = %v (%v), want none", list.GetX402Connections(), err)
			}
		})
	}

	t.Run("creates mainnet connections on a mainnet organization", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:135-143")
		c := newConnSetup(t)
		c.mainnet(t, true)
		got := c.mustCreate(t, func(b *x402v1.X402Connection_builder) { b.Networks = []string{"eip155:8453"} })
		if n := got.GetNetworks(); !slices.Equal(n, []string{"eip155:8453"}) {
			t.Errorf("got networks = %v, want = [eip155:8453]", n)
		}
	})

	t.Run("refuses an existing code", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:217-225")
		c := newConnSetup(t)
		c.mustCreate(t)
		_, err := c.create(t, c.params())
		wantViolations(t, err, violation("code", core.CodeAlreadyExists))
	})

	t.Run("refuses credentials CDP rejects", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:227-235")
		c := newConnSetup(t)
		c.cdp.answer("/platform/v2/x402/supported", 401, "Unauthorized")
		_, err := c.create(t, c.params())
		wantViolations(t, err, violation("cdp_api_key", x402.CodeInvalidCredentials))
	})

	t.Run("refuses a payout address outside the CDP project", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:237-249")
		c := newConnSetup(t)
		c.cdp.account(x402.FamilyEVM, connEVM, http.StatusNotFound)
		_, err := c.create(t, c.params())
		wantViolations(t, err, violation("payout_addresses.evm", x402.CodeNotInCDPProject))
	})

	t.Run("when CDP is unavailable", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:251-259")
		c := newConnSetup(t)
		c.cdp.answer("/platform/v2/x402/supported", 503, "")
		_, err := c.create(t, c.params())
		wantCode(t, err, connect.CodeUnavailable, rpc.ReasonThirdPartyError)
	})

	t.Run("requires the x402_connection write permission", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:39 (requires API permission x402_connection write)")
		c := newConnSetup(t)
		d := auth.Deps{Tx: c.s.Store, Clock: c.s.Clock, IDs: core.UUIDv7Generator{}, Rand: rand.Reader}
		k, err := auth.NewAPIKeys(d, nil).Create(t.Context(), c.s.Org.ID, nil,
			map[permission.APIResource]permission.Level{permission.APIResourceX402Connection: permission.LevelRead})
		if err != nil {
			t.Fatal(err)
		}
		_, err = x402v1connect.NewX402ServiceClient(c.s.Connect(rpctest.Credential{Token: k.Secret})).CreateX402Connection(t.Context(),
			x402v1.CreateX402ConnectionRequest_builder{X402Connection: c.params()}.Build())
		wantCode(t, err, connect.CodePermissionDenied, "write_action_not_allowed_for_x402_connection")
	})
}

func TestReadX402Connections(t *testing.T) {
	t.Parallel()

	t.Run("lists only the live connections", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:262-282")
		c := newConnSetup(t)
		kept := c.mustCreate(t)
		gone := c.mustCreate(t, func(b *x402v1.X402Connection_builder) { b.Code = new("gone") })
		if _, err := c.client().DeleteX402Connection(t.Context(), x402v1.DeleteX402ConnectionRequest_builder{X402ConnectionId: new(gone.GetId())}.Build()); err != nil {
			t.Fatal(err)
		}
		list, err := c.client().ListX402Connections(t.Context(), x402v1.ListX402ConnectionsRequest_builder{}.Build())
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, x := range list.GetX402Connections() {
			ids = append(ids, x.GetId())
		}
		if !slices.Equal(ids, []string{kept.GetId()}) {
			t.Errorf("got ids = %v, want = [%s]", ids, kept.GetId())
		}
	})

	t.Run("gets a connection by ID or code, across an environment switch", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:284-310")
		c := newConnSetup(t)
		conn := c.mustCreate(t)
		c.mainnet(t, true)
		for _, ref := range []string{conn.GetId(), "code:my_cdp"} {
			got, err := c.client().GetX402Connection(t.Context(), x402v1.GetX402ConnectionRequest_builder{X402ConnectionId: new(ref)}.Build())
			if err != nil {
				t.Fatalf("%s: %v", ref, err)
			}
			if got.GetX402Connection().GetId() != conn.GetId() || got.GetX402Connection().HasCdpApiKeySecret() {
				t.Errorf("%s: got = %v, want the connection without secrets", ref, got.GetX402Connection())
			}
		}
	})

	t.Run("does not find unknown or deleted connections", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:312-337")
		c := newConnSetup(t)
		conn := c.mustCreate(t)
		if _, err := c.client().DeleteX402Connection(t.Context(), x402v1.DeleteX402ConnectionRequest_builder{X402ConnectionId: new(conn.GetId())}.Build()); err != nil {
			t.Fatal(err)
		}
		for _, ref := range []string{"code:unknown", conn.GetId(), "code:my_cdp"} {
			_, err := c.client().GetX402Connection(t.Context(), x402v1.GetX402ConnectionRequest_builder{X402ConnectionId: new(ref)}.Build())
			wantCode(t, err, connect.CodeNotFound, "x402_connection_not_found")
		}
	})
}

func TestUpdateX402Connection(t *testing.T) {
	t.Parallel()

	update := func(t *testing.T, c *connSetup, ref string, conn func(*x402v1.X402Connection_builder), paths ...string) (*x402v1.X402Connection, error) {
		t.Helper()
		b := x402v1.X402Connection_builder{Id: new(ref)}
		conn(&b)
		req := x402v1.UpdateX402ConnectionRequest_builder{X402Connection: b.Build()}
		if len(paths) > 0 {
			req.UpdateMask = &fieldmaskpb.FieldMask{Paths: paths}
		}
		resp, err := c.client().UpdateX402Connection(t.Context(), req.Build())
		return resp.GetX402Connection(), err
	}

	t.Run("renames without calling CDP", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:350-360")
		c := newConnSetup(t)
		conn := c.mustCreate(t)
		got, err := update(t, c, "code:my_cdp", func(b *x402v1.X402Connection_builder) { b.Name = new("Renamed") })
		if err != nil {
			t.Fatal(err)
		}
		if got.GetName() != "Renamed" || got.GetId() != conn.GetId() {
			t.Errorf("got = %v, want the renamed connection", got)
		}
		if calls := c.cdp.calls(); len(calls) != 0 {
			t.Errorf("got CDP calls = %v, want none", calls)
		}
	})

	t.Run("refuses a new payout address outside the CDP project", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:362-374")
		c := newConnSetup(t)
		conn := c.mustCreate(t)
		other := "0xfB6916095ca1df60bB79Ce92cE3Ea74c37c5d359"
		c.cdp.account(x402.FamilyEVM, other, http.StatusNotFound)
		_, err := update(t, c, conn.GetId(), func(b *x402v1.X402Connection_builder) { b.PayoutAddresses = map[string]string{"evm": other} })
		wantViolations(t, err, violation("payout_addresses.evm", x402.CodeNotInCDPProject))
	})

	t.Run("refuses an unknown network", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:376-384")
		c := newConnSetup(t)
		conn := c.mustCreate(t)
		_, err := update(t, c, conn.GetId(), func(b *x402v1.X402Connection_builder) { b.Networks = []string{"unknown:1"} })
		wantViolations(t, err, violation("networks", core.CodeInvalid))
	})

	t.Run("asks for origins of a connection saved without any", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:386-398")
		c := newConnSetup(t)
		conn := c.mustCreate(t)
		c.update(t, conn.GetId(), func(x *x402.Connection) { x.AllowedOrigins = []string{} })
		_, err := update(t, c, conn.GetId(), func(b *x402v1.X402Connection_builder) { b.Name = new("Renamed") })
		wantViolations(t, err, violation("allowed_origins", core.CodeRequired))
	})

	t.Run("after a switch to mainnet", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:400-426")
		c := newConnSetup(t)
		conn := c.mustCreate(t)
		c.mainnet(t, true)
		_, err := update(t, c, conn.GetId(), func(b *x402v1.X402Connection_builder) { b.Name = new("Renamed") })
		wantViolations(t, err, violation("networks", x402.CodeEnvironmentNotEnabled))
		if calls := c.cdp.calls(); len(calls) != 0 {
			t.Errorf("got CDP calls = %v, want none", calls)
		}
		got, err := update(t, c, conn.GetId(), func(b *x402v1.X402Connection_builder) { b.Networks = []string{"eip155:8453"} })
		if err != nil {
			t.Fatal(err)
		}
		if n := got.GetNetworks(); !slices.Equal(n, []string{"eip155:8453"}) {
			t.Errorf("got networks = %v, want = [eip155:8453]", n)
		}
	})

	t.Run("refuses to move back to testnet", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:428-440")
		c := newConnSetup(t)
		c.mainnet(t, true)
		conn := c.mustCreate(t, func(b *x402v1.X402Connection_builder) { b.Networks = []string{"eip155:8453"} })
		c.mainnet(t, false)
		_, err := update(t, c, conn.GetId(), func(b *x402v1.X402Connection_builder) { b.Networks = []string{"eip155:84532"} })
		wantViolations(t, err, violation("networks", x402.CodeMainnetNotDowngradable))
	})

	t.Run("refuses an origin that is not https", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:476-485")
		c := newConnSetup(t)
		conn := c.mustCreate(t)
		_, err := update(t, c, conn.GetId(), func(b *x402v1.X402Connection_builder) { b.AllowedOrigins = []string{"http://api.example.com"} })
		wantViolations(t, err, violation("allowed_origins", core.CodeInvalidFormat))
	})

	t.Run("does not find unknown or deleted connections", func(t *testing.T) {
		t.Parallel()
		t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:499-515")
		c := newConnSetup(t)
		conn := c.mustCreate(t)
		_, err := update(t, c, "code:unknown", func(b *x402v1.X402Connection_builder) { b.Name = new("x") })
		wantCode(t, err, connect.CodeNotFound, "x402_connection_not_found")
		if _, err := c.client().DeleteX402Connection(t.Context(), x402v1.DeleteX402ConnectionRequest_builder{X402ConnectionId: new(conn.GetId())}.Build()); err != nil {
			t.Fatal(err)
		}
		_, err = update(t, c, conn.GetId(), func(b *x402v1.X402Connection_builder) { b.Name = new("x") })
		wantCode(t, err, connect.CodeNotFound, "x402_connection_not_found")
	})
}

func TestDeleteX402Connection(t *testing.T) {
	t.Parallel()
	t.Log("source: spec/requests/api/v1/x402/connections_controller_spec.rb:518-550")
	c := newConnSetup(t)
	conn := c.mustCreate(t)
	c.mainnet(t, true)
	got, err := c.client().DeleteX402Connection(t.Context(), x402v1.DeleteX402ConnectionRequest_builder{X402ConnectionId: new("code:my_cdp")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if got.GetX402Connection().GetId() != conn.GetId() {
		t.Errorf("got id = %s, want = %s", got.GetX402Connection().GetId(), conn.GetId())
	}
	_, err = c.client().DeleteX402Connection(t.Context(), x402v1.DeleteX402ConnectionRequest_builder{X402ConnectionId: new("code:my_cdp")}.Build())
	wantCode(t, err, connect.CodeNotFound, "x402_connection_not_found")
}
