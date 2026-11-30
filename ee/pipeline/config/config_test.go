// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/ee/pipeline/config"
)

const org = "0193b6d4-7c1e-7e0a-9b9e-6a1f2c3d4e5f"

func env(vars map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := vars[k]
		return v, ok
	}
}

func TestParse(t *testing.T) {
	c, err := config.Parse([]byte(`{
		"lag": "2m",
		"syncs": [{
			"name": "acme-ch",
			"organization_id": "`+org+`",
			"views": ["invoices", "fees"],
			"destination": {"clickhouse": {"url": "http://ch:8123", "database": "billing", "password": "${CH_PASSWORD}"}}
		}, {
			"name": "acme-s3",
			"organization_id": "`+org+`",
			"interval": "15m",
			"batch_size": 500,
			"destination": {"s3": {"bucket": "b", "region": "eu-west-1", "access_key_id": "k", "secret_access_key": "${SECRET}"}}
		}]
	}`), env(map[string]string{"CH_PASSWORD": `p"w\d`, "SECRET": "s"}))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got, want := time.Duration(c.Lag), 2*time.Minute; got != want {
		t.Errorf("Lag = %v, want %v", got, want)
	}
	if got, want := time.Duration(c.ReconcileInterval), config.DefaultReconcileInterval; got != want {
		t.Errorf("ReconcileInterval = %v, want %v", got, want)
	}
	ch := c.Syncs[0]
	if got, want := ch.Destination.ClickHouse.Password, `p"w\d`; got != want {
		t.Errorf("password = %q, want %q", got, want)
	}
	if got, want := time.Duration(ch.Interval), config.DefaultInterval; got != want {
		t.Errorf("Interval = %v, want %v", got, want)
	}
	if got, want := ch.BatchSize, config.DefaultBatchSize; got != want {
		t.Errorf("BatchSize = %d, want %d", got, want)
	}
	if got, want := ch.Destination.Target(), "clickhouse:http://ch:8123/billing"; got != want {
		t.Errorf("Target() = %q, want %q", got, want)
	}
	if got, want := c.Syncs[1].Destination.Kind(), "s3"; got != want {
		t.Errorf("Kind() = %q, want %q", got, want)
	}
}

func TestParseRejects(t *testing.T) {
	sync := func(fields string) string {
		return `{"syncs": [{"name": "s", "organization_id": "` + org + `", ` + fields + `}]}`
	}
	ch := `"destination": {"clickhouse": {"url": "http://ch", "database": "d"}}`
	tests := []struct {
		name, config, want string
	}{
		{"no syncs", `{"syncs": []}`, "no syncs"},
		{"unknown field", `{"syncs": [], "extra": 1}`, "unknown field"},
		{"missing variable", sync(`"destination": {"clickhouse": {"url": "${NOPE}", "database": "d"}}`), "NOPE"},
		{"bad name", `{"syncs": [{"name": "Bad Name", "organization_id": "` + org + `", ` + ch + `}]}`, "name"},
		{"bad organization", `{"syncs": [{"name": "s", "organization_id": "x", ` + ch + `}]}`, "organization_id"},
		{"short interval", sync(`"interval": "10s", ` + ch), "interval"},
		{"big batch", sync(`"batch_size": 1000000, ` + ch), "batch_size"},
		{"prefixed view", sync(`"views": ["exports_fees"], ` + ch), "without the exports_ prefix"},
		{"no destination", sync(`"destination": {}`), "exactly one"},
		{"two destinations", sync(`"destination": {"s3": {"bucket": "b", "region": "r"}, "clickhouse": {"url": "u", "database": "d"}}`), "exactly one"},
		{"missing fields", sync(`"destination": {"snowflake": {"account": "a"}}`), "missing user, private_key_file, warehouse, database, schema"},
		{"half credentials", sync(`"destination": {"s3": {"bucket": "b", "region": "r", "access_key_id": "k"}}`), "missing secret_access_key"},
		{"duplicate", `{"syncs": [{"name": "s", "organization_id": "` + org + `", ` + ch + `}, {"name": "s", "organization_id": "` + org + `", ` + ch + `}]}`, "duplicate"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.Parse([]byte(tt.config), env(nil))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Parse() error = %v, want one containing %q", err, tt.want)
			}
		})
	}
}
