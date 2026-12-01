package cli_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tanvoxyz/tanvo/apps/server/internal/app"
	"github.com/tanvoxyz/tanvo/apps/server/internal/cli"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/jobs"
	"github.com/tanvoxyz/tanvo/libs/store"
)

// TestMoveOrganization moves an organization between two installations,
// each on its own PostgreSQL server, while a client ingests events into
// it: every event the client saw accepted is in the target exactly once,
// the client is asked to retry during the cut-over and told the
// organization moved afterwards, and its API key works in the target. The
// period is then billed once, by the target; the purge deletes what the
// source kept.
func TestMoveOrganization(t *testing.T) {
	t.Parallel()
	args := []string{"-c", "wal_level=logical"}
	start := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	src := newScenario(t, start, scenarioOptions{postgresArgs: args})
	dst := newScenario(t, start, scenarioOptions{postgresArgs: args, email: "admin@target.test", organization: "Target"})
	if src.pg.IP == "" {
		t.Skip("the Docker engine reports no container address")
	}
	ctx := t.Context()

	src.api(http.MethodPost, "/v1/customers", map[string]any{"external_id": "customer-1", "name": "Customer 1"})
	src.api(http.MethodPost, "/v1/billable_metrics", map[string]any{"name": "Calls", "code": "calls", "aggregation_type": "AGGREGATION_TYPE_COUNT"})
	src.api(http.MethodPost, "/v1/plans", map[string]any{
		"name": "P1", "code": "p1", "interval": "INTERVAL_MONTHLY", "amount": map[string]any{"currency": "EUR", "amount": "100"},
		"charges": []map[string]any{{
			"code": "calls", "billable_metric_id": "code:calls", "charge_model": "CHARGE_MODEL_STANDARD",
			"properties": map[string]any{"standard": map[string]any{"amount": "1"}},
		}},
	})
	src.api(http.MethodPost, "/v1/subscriptions", map[string]any{"external_id": "sub-1", "customer_id": "external_id:customer-1", "plan_id": "code:p1"})
	mid := time.Date(2023, 1, 15, 0, 0, 0, 0, time.UTC)
	src.at(mid)
	dst.at(mid)

	// The client ingests events until stopped, following the
	// organization from the source to the target.
	var (
		mu       sync.Mutex
		accepted int
		retried  int
		moved    bool
	)
	stopClient, clientDone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(clientDone)
		base := src.base
		for i := 0; ; i++ {
			select {
			case <-stopClient:
				return
			default:
			}
			body := fmt.Sprintf(`{"transaction_id":"tx-%d","external_subscription_id":"sub-1","code":"calls","timestamp":%q}`, i, mid.Format(time.RFC3339))
			for {
				status, resp := postCtx(ctx, base+"/v1/events", src.key, body)
				mu.Lock()
				switch {
				case status == http.StatusOK:
					accepted++
				case status == http.StatusServiceUnavailable:
					retried++
				case status == http.StatusBadRequest && bytes.Contains(resp, []byte("organization_moved")):
					moved, base = true, dst.base
				case ctx.Err() != nil:
					mu.Unlock()
					return
				default:
					t.Errorf("POST tx-%d got = %d %s, want = 200, 503 or organization_moved", i, status, resp)
					mu.Unlock()
					return
				}
				mu.Unlock()
				if status == http.StatusOK {
					break
				}
				time.Sleep(50 * time.Millisecond)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	time.Sleep(time.Second)

	// The target's PostgreSQL server reaches the source's on the
	// container network.
	target := filepath.Join(t.TempDir(), "target.toml")
	if err := os.WriteFile(target, fmt.Appendf(nil, "database_url = %q\n", envValue(dst.environ, "TANVO_DATABASE_URL")), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := cli.Run(ctx, []string{
		"admin", "org", "move", src.org, "--target-config", target,
		"--source-conninfo", fmt.Sprintf("host=%s port=5432 user=tanvo password=tanvo dbname=tanvo", src.pg.IP),
	}, cli.Env{Environ: src.environ, Stdout: &out})
	if err != nil {
		t.Fatalf("org move error = %v; output %s", err, out.String())
	}
	if !strings.Contains(out.String(), "epoch: 2") {
		t.Errorf("org move output got = %s, want = epoch: 2", out.String())
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		mu.Lock()
		done := moved
		mu.Unlock()
		if done || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(time.Second)
	close(stopClient)
	<-clientDone
	if !moved {
		t.Fatal("client got = never told the organization moved, want = told")
	}
	t.Logf("events accepted: %d, retries during the cut-over: %d", accepted, retried)

	// The target serves the organization with its API key.
	in := *dst
	in.key, in.org = src.key, src.org
	var stored, distinct int
	if err := dst.pool.QueryRow(ctx, "SELECT count(*), count(DISTINCT transaction_id) FROM eventstore.events WHERE organization_id = $1", src.org).Scan(&stored, &distinct); err != nil {
		t.Fatal(err)
	}
	if stored != accepted || distinct != accepted {
		t.Errorf("target events got = %d (%d distinct), want = %d accepted", stored, distinct, accepted)
	}

	// The period is billed once, by the target.
	end := time.Date(2023, 2, 1, 0, 0, 0, 0, time.UTC)
	for _, s := range []*scenario{src, dst} {
		s.at(end)
		s.trigger(jobs.KindBillSubscriptions)
		s.idle()
	}
	invs := in.waitInvoices("customer-1", 1)
	if len(invs) != 1 {
		t.Fatalf("target invoices got = %d, want = 1", len(invs))
	}
	inv := in.api(http.MethodGet, "/v1/invoices/"+invs[0].str("id"), nil).at("invoice")
	if got, want := inv.cents("total_amount"), int64(100+accepted)*100; got != want {
		t.Errorf("invoice total got = %d, want = %d (100 EUR and %d calls)", got, want, accepted)
	}
	var billed int
	if err := src.pool.QueryRow(ctx, "SELECT count(*) FROM invoices WHERE organization_id = $1", src.org).Scan(&billed); err != nil {
		t.Fatal(err)
	}
	if billed != 0 {
		t.Errorf("source invoices got = %d, want = 0", billed)
	}
	in.noFailedJobs()

	// The source refuses the organization; the purge deletes its copy
	// there, and refuses an organization not moved.
	if status, resp := postCtx(ctx, src.base+"/v1/events", src.key, `{"transaction_id":"tx-after","external_subscription_id":"sub-1","code":"calls"}`); status != http.StatusBadRequest || !bytes.Contains(resp, []byte("organization_moved")) {
		t.Errorf("source POST got = %d %s, want = 400 organization_moved", status, resp)
	}
	if err := cli.Run(ctx, []string{"admin", "org", "purge", src.org}, cli.Env{Environ: src.environ, Stdout: &out}); err != nil {
		t.Fatalf("org purge error = %v", err)
	}
	var left int
	if err := src.pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM organizations WHERE id = $1::uuid) + (SELECT count(*) FROM eventstore.events WHERE organization_id = $2)", src.org, src.org).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("source rows after the purge got = %d, want = 0", left)
	}
	if err := cli.Run(ctx, []string{"admin", "org", "purge", src.org}, cli.Env{Environ: dst.environ, Stdout: &out}); err == nil {
		t.Error("purge of an active organization error got = nil, want = refused")
	}
}

// envValue returns the value of key in environ.
func envValue(environ []string, key string) string {
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}
	return ""
}

// postCtx posts body with key, returning 0 when the request fails.
func postCtx(ctx context.Context, url, key, body string) (int, []byte) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return 0, nil
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil
	}
	defer resp.Body.Close()
	var b bytes.Buffer
	_, _ = b.ReadFrom(resp.Body)
	return resp.StatusCode, b.Bytes()
}

// TestRecoverMove recovers the moves a killed process leaves: a copy
// started and the source read-only is rolled back, and a target that took
// the organization over has the source marked moved. A recovery refuses
// while another process holds the organization's move lock.
func TestRecoverMove(t *testing.T) {
	t.Parallel()
	args := []string{"-c", "wal_level=logical"}
	start := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	src := newScenario(t, start, scenarioOptions{postgresArgs: args})
	dst := newScenario(t, start, scenarioOptions{postgresArgs: args, email: "admin@target.test", organization: "Target"})
	if src.pg.IP == "" {
		t.Skip("the Docker engine reports no container address")
	}
	ctx := t.Context()
	src.api(http.MethodPost, "/v1/customers", map[string]any{"external_id": "customer-1", "name": "Customer 1"})
	target := filepath.Join(t.TempDir(), "target.toml")
	if err := os.WriteFile(target, fmt.Appendf(nil, "database_url = %q\n", envValue(dst.environ, "TANVO_DATABASE_URL")), 0o600); err != nil {
		t.Fatal(err)
	}
	conninfo := fmt.Sprintf("host=%s port=5432 user=tanvo password=tanvo dbname=tanvo", src.pg.IP)
	run := func(extra ...string) (string, error) {
		var out bytes.Buffer
		err := cli.Run(ctx, append([]string{"admin", "org", "move", src.org, "--target-config", target, "--source-conninfo", conninfo}, extra...),
			cli.Env{Environ: src.environ, Stdout: &out})
		return out.String(), err
	}
	placement := func(s *scenario) string {
		var state string
		var epoch int64
		err := s.pool.QueryRow(ctx, "SELECT lifecycle_state, epoch FROM organizations WHERE id = $1::uuid", src.org).Scan(&state, &epoch)
		if errors.Is(err, pgx.ErrNoRows) {
			return "none"
		}
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%s@%d", state, epoch)
	}
	org, err := core.ParseID[core.OrganizationID](src.org)
	if err != nil {
		t.Fatal(err)
	}
	m := store.Move{Org: org, Schemas: []string{"eventstore"}}

	// A process killed during the copy left the replication running and
	// the organization read-only.
	if err := m.PrepareExport(ctx, src.pool); err != nil {
		t.Fatal(err)
	}
	if err := m.StartImport(ctx, dst.pool, conninfo); err != nil {
		t.Fatal(err)
	}
	if err := m.WaitSynced(ctx, src.pool, dst.pool, 100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if _, err := src.pool.Exec(ctx, "UPDATE organizations SET lifecycle_state = 'read_only' WHERE id = $1::uuid", src.org); err != nil {
		t.Fatal(err)
	}

	// Another process holds the move lock.
	conn, err := src.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(hashtextextended($1, 0))", "tanvo_move:"+src.org); err != nil {
		t.Fatal(err)
	}
	if _, err := run("--recover"); !errors.Is(err, app.ErrMoveInProgress) {
		t.Errorf("recover beside a running move error got = %v, want = %v", err, app.ErrMoveInProgress)
	}
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_unlock_all()"); err != nil {
		t.Fatal(err)
	}
	conn.Release()

	out, err := run("--recover")
	if err != nil || !strings.Contains(out, "outcome: rolled_back") {
		t.Fatalf("recover got = %q, %v, want = outcome: rolled_back", out, err)
	}
	if got := placement(src) + " " + placement(dst); got != "active@1 none" {
		t.Errorf("placements after the rollback got = %s, want = active@1 none", got)
	}
	var subs, slots int
	if err := dst.pool.QueryRow(ctx, "SELECT count(*) FROM pg_subscription").Scan(&subs); err != nil {
		t.Fatal(err)
	}
	if err := src.pool.QueryRow(ctx, "SELECT count(*) FROM pg_replication_slots").Scan(&slots); err != nil {
		t.Fatal(err)
	}
	if subs != 0 || slots != 0 {
		t.Errorf("subscriptions and slots after the rollback got = %d, %d, want = 0, 0", subs, slots)
	}

	// The move runs again, and a process killed after the switch left the
	// source read-only at the old epoch.
	if out, err := run(); err != nil {
		t.Fatalf("org move error = %v; output %s", err, out)
	}
	if _, err := src.pool.Exec(ctx, "UPDATE organizations SET lifecycle_state = 'read_only', epoch = 1 WHERE id = $1::uuid", src.org); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		out, err = run("--recover")
		if err != nil || !strings.Contains(out, "outcome: completed") || !strings.Contains(out, "epoch: 2") {
			t.Fatalf("recover got = %q, %v, want = outcome: completed at epoch 2", out, err)
		}
	}
	if got := placement(src) + " " + placement(dst); got != "moved@2 active@2" {
		t.Errorf("placements after the recovery got = %s, want = moved@2 active@2", got)
	}
}
