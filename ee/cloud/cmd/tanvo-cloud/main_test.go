// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package main

import (
	"strings"
	"testing"
)

func TestLoadServeConfig(t *testing.T) {
	valid := map[string]string{
		"TANVO_CLOUD_REGISTRY":                 "../../registry/testdata/valid",
		"TANVO_CLOUD_CALLERS":                  "router:fra:" + strings.Repeat("r", 32),
		"TANVO_CLOUD_ACCESS_TOKEN_PUBLIC_KEYS": "k1:11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo",
		"TANVO_CLOUD_IDENTITY_URL":             "http://identity.svc",
		"TANVO_CLOUD_CELL_ADMIN_KEY":           "c1:nWGxne_9WmC6hEr0kuwsxERJxWl7MmkZcDusAxyuf2A",
	}
	for _, tt := range []struct {
		name  string
		unset string
		want  string
	}{
		{name: "valid"},
		{name: "no registry", unset: "TANVO_CLOUD_REGISTRY", want: "TANVO_CLOUD_REGISTRY is required"},
		{name: "no members", unset: "TANVO_CLOUD_ACCESS_TOKEN_PUBLIC_KEYS", want: "TANVO_CLOUD_ACCESS_TOKEN_PUBLIC_KEYS is required"},
		{name: "no identity", unset: "TANVO_CLOUD_IDENTITY_URL", want: "TANVO_CLOUD_IDENTITY_URL is required"},
		{name: "no cell admin key", unset: "TANVO_CLOUD_CELL_ADMIN_KEY", want: "TANVO_CLOUD_CELL_ADMIN_KEY"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := loadServeConfig(func(k string) string {
				if k == tt.unset {
					return ""
				}
				return valid[k]
			})
			if tt.want == "" {
				if err != nil || cfg.listen != ":8094" || len(cfg.registry.Cells) == 0 {
					t.Errorf("loadServeConfig() got = %+v, %v, want = valid on :8094", cfg, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("loadServeConfig() error got = %v, want = %q", err, tt.want)
			}
		})
	}
}

func TestRegistryValidate(t *testing.T) {
	for _, tt := range []struct {
		args    []string
		wantErr bool
	}{
		{args: []string{"registry", "validate", "../../registry/testdata/valid"}},
		{args: []string{"registry", "validate", "../../registry/testdata/missing"}, wantErr: true},
		{args: []string{"registry"}, wantErr: true},
	} {
		err := run(t.Context(), tt.args, func(string) string { return "" })
		if (err != nil) != tt.wantErr {
			t.Errorf("run(%q) got = %v, want error %v", tt.args, err, tt.wantErr)
		}
	}
}

func TestLoadRouterConfig(t *testing.T) {
	valid := map[string]string{
		"TANVO_ROUTER_REGION": "fra", "TANVO_ROUTER_CLOUD_URL": "http://cloud.svc", "TANVO_ROUTER_CLOUD_TOKEN": "token",
		"TANVO_ROUTER_IDENTITY_URL": "http://identity.svc",
	}
	for _, tt := range []struct {
		name string
		set  map[string]string
		want string
	}{
		{name: "valid"},
		{name: "bad region", set: map[string]string{"TANVO_ROUTER_REGION": "Frankfurt"}, want: "TANVO_ROUTER_REGION"},
		{name: "no identity", set: map[string]string{"TANVO_ROUTER_IDENTITY_URL": ""}, want: "TANVO_ROUTER_IDENTITY_URL"},
		{name: "bad burst", set: map[string]string{"TANVO_ROUTER_BURST": "-1"}, want: "TANVO_ROUTER_BURST"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := loadRouterConfig(func(k string) string {
				if v, ok := tt.set[k]; ok {
					return v
				}
				return valid[k]
			})
			if tt.want == "" {
				if err != nil || cfg.listen != ":8095" || cfg.defaults.RequestsPerSecond != 100 {
					t.Errorf("loadRouterConfig() got = %+v, %v, want = valid with the defaults", cfg, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("loadRouterConfig() error got = %v, want = %q", err, tt.want)
			}
		})
	}
}
