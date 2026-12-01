// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package router_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/valkey-io/valkey-go"

	"github.com/tanvoxyz/tanvo/ee/cloud/router"
)

// valkeyImage is the image of the Valkey test server, as libs/cache's.
const valkeyImage = "valkey/valkey:8.1.10"

// valkeyAddr returns the address of TANVO_TEST_VALKEY_ADDR, or of a
// container it starts; it skips t without either.
func valkeyAddr(t *testing.T) string {
	t.Helper()
	if addr := os.Getenv("TANVO_TEST_VALKEY_ADDR"); addr != "" {
		return addr
	}
	if testing.Short() {
		t.Skip("-short")
	}
	docker := func(args ...string) (string, error) {
		var out bytes.Buffer
		cmd := exec.CommandContext(t.Context(), "docker", args...)
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run()
		return strings.TrimSpace(out.String()), err
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("no Docker engine: docker is not on PATH")
	}
	if out, err := docker("version", "--format", "{{.Server.Version}}"); err != nil {
		t.Skipf("no Docker engine: %v: %s", err, out)
	}
	id, err := docker("run", "-d", "--rm", "-P", "--label", "xyz.tanvo.test=cloud-router", valkeyImage, "valkey-server", "--save", "", "--appendonly", "no")
	if err != nil {
		t.Fatalf("docker run: %v: %s", err, id)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	port, err := docker("port", id, "6379/tcp")
	if err != nil {
		t.Fatalf("docker port: %v: %s", err, port)
	}
	port, _, _ = strings.Cut(port, "\n")
	_, p, _ := strings.Cut(port, ":")
	return "127.0.0.1:" + p
}

func TestValkeyLimiter(t *testing.T) {
	addr := valkeyAddr(t)
	var client valkey.Client
	deadline := time.Now().Add(time.Minute)
	for {
		c, err := valkey.NewClient(valkey.ClientOption{InitAddress: []string{addr}, DisableCache: true})
		if err == nil {
			client = c
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Cleanup(client.Close)
	ctx := t.Context()
	// Two replicas share the buckets.
	a, b := router.NewValkeyLimiter(client, "test:"), router.NewValkeyLimiter(client, "test:")
	var got []bool
	var wait time.Duration
	for i := range 4 {
		l := a
		if i%2 == 1 {
			l = b
		}
		ok, w, err := l.Allow(ctx, "org", 2, 3)
		if err != nil {
			t.Fatal(err)
		}
		got, wait = append(got, ok), w
	}
	if !got[0] || !got[1] || !got[2] || got[3] || wait <= 0 || wait > 500*time.Millisecond {
		t.Errorf("Allow() got = %v, last wait %v, want = three of a burst of 3, then a wait of at most 500ms", got, wait)
	}
	time.Sleep(wait + 50*time.Millisecond)
	if ok, _, err := a.Allow(context.Background(), "org", 2, 3); err != nil || !ok {
		t.Errorf("Allow() after the wait got = %v (%v), want = true", ok, err)
	}
	if ok, _, err := a.Allow(ctx, "other", 2, 3); err != nil || !ok {
		t.Errorf("Allow() of another key got = %v (%v), want = true", ok, err)
	}
}
