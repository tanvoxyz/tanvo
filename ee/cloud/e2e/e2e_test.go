// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package e2e_test runs Tanvo Cloud end to end: the control plane in
// process, and Tanvo Cloud's identity, two cells and the billing
// organization's cell as `tanvo` processes, each with its own database on
// one PostgreSQL server; it bills an organization's usage and moves an
// organization between the cells.
package e2e_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tanvoxyz/tanvo/ee/cloud/billing"
	"github.com/tanvoxyz/tanvo/ee/cloud/controlplane"
	"github.com/tanvoxyz/tanvo/ee/cloud/directory"
	"github.com/tanvoxyz/tanvo/ee/cloud/internal/pgtest"
	"github.com/tanvoxyz/tanvo/ee/cloud/moves"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
	"github.com/tanvoxyz/tanvo/ee/cloud/router"
	"github.com/tanvoxyz/tanvo/ee/cloud/tokens"
	accessv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/access/v1/accessv1connect"
	cloudv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1/cloudv1connect"
	organizationv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/organization/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/organization/v1/organizationv1connect"
)

// key returns a new Ed25519 key as "<id>:<seed>" and "<id>:<public key>".
func key(id string) (private, public string) {
	seed := make([]byte, ed25519.SeedSize)
	_, _ = rand.Read(seed)
	pub, _ := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	enc := base64.RawURLEncoding
	return id + ":" + enc.EncodeToString(seed), id + ":" + enc.EncodeToString(pub)
}

// secret returns a random static token.
func secret() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// freeAddr returns a free loopback address.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// buildTanvo builds the tanvo binary of apps/server.
func buildTanvo(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "tanvo")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "./cmd/tanvo")
	cmd.Dir = filepath.Join("..", "..", "..", "apps", "server")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build tanvo: %v\n%s", err, out)
	}
	return bin
}

// syncBuffer is a buffer safe for a process's output and the test.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// startTanvo runs `tanvo serve` with env on addr until the test ends, and
// waits for it to be ready.
func startTanvo(t *testing.T, bin, name, addr string, env map[string]string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, bin, "serve")
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 10 * time.Second
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "TANVO_") && !strings.HasPrefix(kv, "OTEL_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	env["TANVO_HTTP_ADDR"] = addr
	if env["TANVO_ROLE"] == "" {
		env["TANVO_ROLE"] = "api"
	}
	env["TANVO_MIGRATE_ON_START"] = "true"
	env["TANVO_LOG_LEVEL"] = "warn"
	env["OTEL_SDK_DISABLED"] = "true"
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	out := &syncBuffer{}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() {
		cancel()
		<-exited
		if t.Failed() {
			t.Logf("%s output:\n%s", name, out.String())
		}
	})
	deadline := time.Now().Add(time.Minute)
	for {
		select {
		case err := <-exited:
			t.Fatalf("%s exited: %v\n%s", name, err, out.String())
		case <-time.After(100 * time.Millisecond):
		}
		res, err := http.Get("http://" + addr + "/readyz")
		if err == nil {
			_ = res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s not ready: %v\n%s", name, err, out.String())
		}
	}
}

// headers is a transport setting request headers.
type headers map[string]string

func (h headers) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for k, v := range h {
		r.Header.Set(k, v)
	}
	return http.DefaultTransport.RoundTrip(r)
}

func client(url string, h headers) *connect.Client {
	return connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: h}, url))
}

func TestCloud(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	ctx := t.Context()
	pg, err := pgtest.Start(ctx)
	if errors.Is(err, pgtest.ErrUnavailable) {
		t.Skipf("no PostgreSQL server: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.Close(context.WithoutCancel(ctx)) })
	dbs := map[string]string{}
	dsn := func() string {
		db, err := pg.CreateDatabase(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		return pg.DSN(db, "", "")
	}
	cellDSN := func(cell string) string {
		db, err := pg.CreateDatabase(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		dbs[cell] = db
		return pg.DSN(db, "", "")
	}
	bin := buildTanvo(t)

	accessKey, accessPublic := key("access-1")
	cellAdminKey, cellAdminPublic := key("celladmin-1")
	identityToken, fra1Token, fra2Token, routerToken := secret(), secret(), secret(), secret()
	identityAddr, fra1Addr, fra2Addr := freeAddr(t), freeAddr(t), freeAddr(t)

	// The control plane, its registry naming the cells' addresses.
	reg, err := registry.Load(fstest.MapFS{
		"regions/fra.yaml": {Data: []byte("region: fra\ncity: Frankfurt\nendpoint: https://fra.tanvo.test\nhome: true\ncapacity: {organizations: 100}\n")},
		"cells/fra-1.yaml": {Data: []byte("cell: fra-1\nregion: fra\nstate: open\napi: http://" + fra1Addr + "\n")},
		"cells/fra-2.yaml": {Data: []byte("cell: fra-2\nregion: fra\nstate: open\napi: http://" + fra2Addr + "\n")},
		"plans/cloud.yaml": {Data: []byte("plan: cloud\nlimits: {requests_per_second: 50, burst: 100}\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := directory.Migrate(ctx, pool, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	callers, err := tokens.ParseStatic(strings.Join([]string{
		"cell:identity:" + identityToken, "cell:fra-1:" + fra1Token, "cell:fra-2:" + fra2Token, "router:fra:" + routerToken,
	}, ","))
	if err != nil {
		t.Fatal(err)
	}
	members, err := tokens.ParsePublicKeys(accessPublic)
	if err != nil {
		t.Fatal(err)
	}
	signingKey, err := tokens.ParsePrivateKey(cellAdminKey)
	if err != nil {
		t.Fatal(err)
	}
	cells := controlplane.NewCellClients(tokens.NewSigner(signingKey, "tanvo-cloud", time.Now), http.DefaultClient)
	loads := controlplane.NewLoads(reg, cells, slog.New(slog.DiscardHandler))
	h, err := controlplane.New(controlplane.Config{
		Registry: reg, Store: directory.New(pool, time.Now), Callers: callers,
		Members: tokens.NewAccessVerifier(members, time.Now), Cells: cells, Loads: loads,
		Profiles: controlplane.NewIdentityProfiles("http://"+identityAddr, http.DefaultClient),
	}).Handler()
	if err != nil {
		t.Fatal(err)
	}
	cloud := httptest.NewServer(h)
	t.Cleanup(cloud.Close)

	// Identity signs the access tokens; the cells verify them.
	startTanvo(t, bin, "identity", identityAddr, map[string]string{
		"TANVO_DATABASE_URL": dsn(), "TANVO_IDENTITY_ONLY": "true", "TANVO_ACCESS_TOKEN_KEYS": accessKey,
		"TANVO_CLOUD_URL": cloud.URL, "TANVO_CLOUD_TOKEN": identityToken,
	})
	for _, c := range []struct{ id, addr, token string }{{"fra-1", fra1Addr, fra1Token}, {"fra-2", fra2Addr, fra2Token}} {
		startTanvo(t, bin, c.id, c.addr, map[string]string{
			"TANVO_DATABASE_URL": cellDSN(c.id), "TANVO_CELL_ID": c.id, "TANVO_REGION": "fra",
			"TANVO_ACCESS_TOKEN_PUBLIC_KEYS": accessPublic, "TANVO_CELL_ADMIN_PUBLIC_KEYS": cellAdminPublic,
			"TANVO_CLOUD_URL": cloud.URL, "TANVO_CLOUD_TOKEN": c.token,
		})
	}
	loads.Refresh(ctx)

	// A sign-up at identity creates the user alone.
	up, err := accessv1connect.NewAuthServiceClient(client("http://"+identityAddr, nil)).SignUp(ctx, accessv1.SignUpRequest_builder{
		Email: new("ada@example.com"), Password: new("correct horse battery"), OrganizationName: new("Unused"),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if up.HasOrganization() {
		t.Errorf("SignUp() organization got = %v, want = none", up.GetOrganization())
	}
	token := up.GetSession().GetAccessToken()
	account := cloudv1connect.NewAccountServiceClient(client(cloud.URL, headers{"Authorization": "Bearer " + token}))

	// Two organizations of the same name: the slugs are unique across the
	// cells, and placement spreads them.
	var orgs []*cloudv1.AccountOrganization
	for i := range 2 {
		res, err := account.CreateOrganization(ctx, cloudv1.CreateOrganizationRequest_builder{
			Name: new("Acme"), Region: new("fra"), RequestId: new("request-" + strconv.Itoa(i)),
		}.Build())
		if err != nil {
			t.Fatalf("CreateOrganization() %d: %v", i, err)
		}
		orgs = append(orgs, res.GetOrganization())
	}
	if orgs[0].GetSlug() != "acme" || orgs[1].GetSlug() != "acme-2" {
		t.Errorf("slugs got = %s, %s, want = acme, acme-2", orgs[0].GetSlug(), orgs[1].GetSlug())
	}

	dir := cloudv1connect.NewDirectoryServiceClient(client(cloud.URL, headers{"Authorization": "Bearer " + routerToken}))

	// The region's router, following the directory.
	identityURL, _ := url.Parse("http://" + identityAddr)
	routes := router.NewDirectory(dir, "fra", nil)
	followCtx, stopFollowing := context.WithCancel(context.Background())
	following := make(chan struct{})
	go func() {
		routes.Follow(followCtx)
		close(following)
	}()
	t.Cleanup(func() {
		stopFollowing()
		<-following
	})
	edge := httptest.NewServer(router.New(router.Config{
		Region: "fra", Directory: routes, Identity: identityURL, Limiter: router.NewLocalLimiter(),
		Defaults: router.Limits{RequestsPerSecond: 100, MaxBodyBytes: 1 << 20},
	}))
	t.Cleanup(edge.Close)
	for !routes.Loaded() {
		time.Sleep(10 * time.Millisecond)
	}
	// A request naming no organization reaches identity.
	me, err := accessv1connect.NewAuthServiceClient(client(edge.URL, headers{"Authorization": "Bearer " + token})).GetCurrentUser(ctx, &accessv1.GetCurrentUserRequest{})
	if err != nil || me.GetUser().GetEmail() != "ada@example.com" {
		t.Errorf("GetCurrentUser() through the router got = %v (%v), want = ada@example.com", me, err)
	}

	seen := map[string]bool{}
	for _, o := range orgs {
		look, err := dir.LookupOrganization(ctx, cloudv1.LookupOrganizationRequest_builder{OrganizationId: new(o.GetId())}.Build())
		if err != nil {
			t.Fatal(err)
		}
		e := look.GetEntry()
		seen[e.GetCellId()] = true
		// The member reaches the organization in its cell through the
		// router, with the cell's copy of their membership.
		org, err := organizationv1connect.NewOrganizationServiceClient(client(edge.URL, headers{
			"Authorization": "Bearer " + token, "X-Tanvo-Organization": o.GetId(),
		})).GetOrganization(ctx, &organizationv1.GetOrganizationRequest{})
		if err != nil {
			t.Errorf("GetOrganization() in %s: %v", e.GetCellId(), err)
			continue
		}
		if org.GetOrganization().GetName() != "Acme" {
			t.Errorf("GetOrganization() in %s got = %v, want = Acme", e.GetCellId(), org.GetOrganization())
		}
	}
	if !seen["fra-1"] || !seen["fra-2"] {
		t.Errorf("cells got = %v, want = fra-1 and fra-2", seen)
	}

	// The cells claimed the memberships at the control plane, which lists
	// them for the member.
	list, err := account.ListOrganizations(ctx, &cloudv1.ListOrganizationsRequest{})
	if err != nil || len(list.GetOrganizations()) != 2 {
		t.Errorf("ListOrganizations() got = %v (%v), want = both", list, err)
	}
	snap, err := dir.GetSnapshot(ctx, cloudv1.GetSnapshotRequest_builder{Region: new("fra")}.Build())
	if err != nil || len(snap.GetEntries()) != 2 {
		t.Errorf("GetSnapshot() got = %v (%v), want = two entries", snap, err)
	}

	// Tanvo Cloud bills itself: the control plane subscribes each
	// organization in the billing organization, applies its plan's
	// limits, and meters the cells' usage into it.
	billingURL, billingKey := startBilling(t, bin, dsn())
	biller := billing.New(billing.Config{
		Directory: directory.New(pool, time.Now), Registry: reg, Cells: cells,
		Account: billing.NewAPIAccount(billingURL, billingKey, http.DefaultClient), DefaultPlan: "cloud",
		Window: 2 * time.Second, Lag: -1, MaxWindows: 1000,
	})
	if err := biller.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	billed := orgs[1].GetId()
	if e, err := directory.New(pool, time.Now).Get(ctx, billed); err != nil || e.Limits.RequestsPerSecond != 50 || e.Limits.Burst != 100 {
		t.Errorf("limits after the sync got = %+v (%v), want = the cloud plan's", e.Limits, err)
	}
	// The member uses the organization through the router: a customer
	// and three events.
	use := headers{"Authorization": "Bearer " + token, "X-Tanvo-Organization": billed}
	rest(t, http.MethodPost, edge.URL+"/v1/customers", use, `{"external_id":"cus-1","name":"Ann"}`, nil)
	rest(t, http.MethodPost, edge.URL+"/v1/events:batch", use, `{"events":[
		{"transaction_id":"tx-1","external_subscription_id":"sub-1","code":"calls"},
		{"transaction_id":"tx-2","external_subscription_id":"sub-1","code":"calls"},
		{"transaction_id":"tx-3","external_subscription_id":"sub-1","code":"calls"}]}`, nil)
	used := time.Now()
	time.Sleep(time.Until(used.Truncate(2 * time.Second).Add(2*time.Second + 100*time.Millisecond)))
	if err := biller.Meter(ctx); err != nil {
		t.Fatal(err)
	}
	// Its subscription ends: the final invoice carries the usage.
	operator := headers{"Authorization": "Bearer " + billingKey}
	rest(t, http.MethodPost, billingURL+"/v1/subscriptions/external_id%3A"+billed+":terminate", operator,
		`{"on_termination_invoice":"TERMINATION_INVOICE_GENERATE"}`, nil)
	inv := awaitInvoice(t, billingURL, operator, billed)
	units := map[string]string{}
	for _, f := range inv.Fees {
		units[f.Code] = f.Units
	}
	if units[billing.MetricEvents] != "3" || units[billing.MetricCustomers] != "1" {
		t.Errorf("invoice fees got = %v, want = 3 events and 1 customer", units)
	}

	// The first organization moves to the other cell: the control plane
	// runs `tanvo admin org move`, and settles the move from the cells.
	var level string
	if err := pool.QueryRow(ctx, "SHOW wal_level").Scan(&level); err != nil || level != "logical" {
		t.Logf("no move: wal_level got = %q (%v), want = logical", level, err)
		return
	}
	moving := orgs[0].GetId()
	before, err := dir.LookupOrganization(ctx, cloudv1.LookupOrganizationRequest_builder{OrganizationId: new(moving)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	from, to := before.GetEntry().GetCellId(), "fra-2"
	if from == "fra-2" {
		to = "fra-1"
	}
	configs := t.TempDir()
	for cell, db := range dbs {
		if err := os.WriteFile(filepath.Join(configs, cell+".toml"), []byte("database_url = \""+pg.DSN(db, "", "")+"\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(configs, cell+".args"), []byte("--source-conninfo\n"+pg.LocalConninfo(db)+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mover := moves.New(moves.Config{
		Directory: directory.New(pool, time.Now), Registry: reg, Cells: cells,
		Mover: moves.CommandMover{Binary: bin, Configs: configs, Environ: os.Environ()},
	})
	m, err := mover.Move(ctx, moving, to)
	if err != nil || m.State != directory.MoveCompleted || m.Epoch != 2 {
		t.Fatalf("Move() got = %+v (%v), want = completed at epoch 2", m, err)
	}
	after, err := dir.LookupOrganization(ctx, cloudv1.LookupOrganizationRequest_builder{OrganizationId: new(moving)}.Build())
	if err != nil || after.GetEntry().GetCellId() != to || after.GetEntry().GetEpoch() != 2 {
		t.Errorf("LookupOrganization() after the move got = %v (%v), want = %s at epoch 2", after, err, to)
	}
	// The router follows the organization to its new cell, and the old
	// cell refuses it.
	member := headers{"Authorization": "Bearer " + token, "X-Tanvo-Organization": moving}
	org, err := organizationv1connect.NewOrganizationServiceClient(client(edge.URL, member)).GetOrganization(ctx, &organizationv1.GetOrganizationRequest{})
	if err != nil || org.GetOrganization().GetName() != "Acme" {
		t.Errorf("GetOrganization() through the router after the move got = %v (%v), want = Acme", org, err)
	}
	old := map[string]string{"fra-1": fra1Addr, "fra-2": fra2Addr}[from]
	if _, err := organizationv1connect.NewOrganizationServiceClient(client("http://"+old, member)).GetOrganization(ctx, &organizationv1.GetOrganizationRequest{}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("GetOrganization() in the old cell error got = %v, want = failed_precondition (organization_moved)", err)
	}
	if running, err := directory.New(pool, time.Now).RunningMoves(ctx); err != nil || len(running) != 0 {
		t.Errorf("RunningMoves() got = %v (%v), want = none", running, err)
	}
}
