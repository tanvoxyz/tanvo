// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package registry_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
)

// TestLoad reads a registry and resolves each cell's capacity and
// placement from its region's defaults.
func TestLoad(t *testing.T) {
	reg, err := registry.Load(os.DirFS("testdata/valid"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got := len(reg.Regions); got != 2 {
		t.Fatalf("regions got = %d, want = 2", got)
	}
	fra1, _ := reg.Cell("fra-1")
	fra2, _ := reg.Cell("fra-2")
	ams, _ := reg.Region("ams")
	tests := []struct {
		name string
		got  any
		want any
	}{
		{"fra-1 inherits the database size", fra1.Capacity.PostgresDataBytes, registry.Bytes(3 << 40)},
		{"fra-1 inherits the organizations", fra1.Capacity.Organizations, int64(3000)},
		{"fra-1 inherits the headroom", fra1.Placement.HeadroomOrDefault(), 0.25},
		{"fra-1 weight defaults", fra1.Placement.WeightOrDefault(), 1.0},
		{"fra-1 admin is its api", fra1.AdminURL(), "http://tanvo-api.fra-1.svc"},
		{"fra-1 infrastructure", fra1.Kafka, "regional"},
		{"fra-2 overrides the organizations", fra2.Capacity.Organizations, int64(5000)},
		{"fra-2 events", fra2.Capacity.EventsPerDay, 2e9},
		{"fra-2 restore objective", time.Duration(fra2.Capacity.RestoreTimeObjective), time.Hour},
		{"fra-2 weight", fra2.Placement.WeightOrDefault(), 2.0},
		{"fra-2 admin", fra2.AdminURL(), "http://tanvo-admin.fra-2.svc"},
		{"ams retention", time.Duration(ams.RetentionPeriod), 14 * 24 * time.Hour},
		{"fra retention defaults", time.Duration(reg.Regions[1].RetentionPeriod), registry.DefaultRetentionPeriod},
		{"fra cells", len(reg.RegionCells("fra")), 2},
		{"plans", len(reg.Plans), 2},
		{"pro rate", plan(reg, "pro").Limits.RequestsPerSecond, 500.0},
		{"pro burst", plan(reg, "pro").Limits.Burst, int32(1000)},
		{"pro body", plan(reg, "pro").Limits.MaxBodyBytes, registry.Bytes(32 << 20)},
		{"free body defaults", plan(reg, "free").Limits.MaxBodyBytes, registry.Bytes(0)},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s: got = %v, want = %v", tt.name, tt.got, tt.want)
		}
	}
}

func plan(reg *registry.Registry, code string) registry.Plan {
	p, _ := reg.Plan(code)
	return p
}

// TestLoadInvalid refuses each kind of mistake, naming the file.
func TestLoadInvalid(t *testing.T) {
	region := "region: fra\ncity: Frankfurt\nendpoint: https://fra.tanvo.cloud\nhome: true\n"
	cell := "cell: fra-1\nregion: fra\nstate: open\napi: http://api\n"
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"region code", map[string]string{"regions/fr.yaml": strings.Replace(region, "fra", "fr", 1)}, "three-letter"},
		{"file name", map[string]string{"regions/nyc.yaml": region}, "does not match the file name"},
		{"no home", map[string]string{"regions/fra.yaml": strings.Replace(region, "home: true", "home: false", 1)}, "want exactly 1"},
		{"endpoint", map[string]string{"regions/fra.yaml": strings.Replace(region, "https://fra.tanvo.cloud", "fra.tanvo.cloud", 1)}, "endpoint"},
		{"unknown key", map[string]string{"regions/fra.yaml": region + "jurisdiction: eu\n"}, "jurisdiction"},
		{"backup region", map[string]string{"regions/fra.yaml": region + "backup_region: nyc\n"}, "is not a region"},
		{"headroom", map[string]string{"regions/fra.yaml": region + "placement: { headroom: 1 }\n"}, "headroom"},
		{"size", map[string]string{"regions/fra.yaml": region + "capacity: { postgres_data_bytes: lots }\n"}, "is not a size"},
		{"cell region", map[string]string{"regions/fra.yaml": region, "cells/fra-1.yaml": strings.Replace(cell, "region: fra", "region: nyc", 1)}, "is not a region"},
		{"cell state", map[string]string{"regions/fra.yaml": region, "cells/fra-1.yaml": strings.Replace(cell, "open", "full", 1)}, "state"},
		{"cell api", map[string]string{"regions/fra.yaml": region, "cells/fra-1.yaml": strings.Replace(cell, "api: http://api\n", "", 1)}, "api"},
		{"cell id", map[string]string{"regions/fra.yaml": region, "cells/Fra_1.yaml": strings.Replace(cell, "fra-1", "Fra_1", 1)}, "lower-case"},
		{"write load", map[string]string{"regions/fra.yaml": region, "cells/fra-1.yaml": cell + "capacity: { write_load_ratio: 1.5 }\n"}, "write_load_ratio"},
		{"plan file name", map[string]string{"regions/fra.yaml": region, "plans/pro.yaml": "plan: free\n"}, "does not match the file name"},
		{"plan code", map[string]string{"regions/fra.yaml": region, "plans/Pro.yaml": "plan: Pro\n"}, "lower-case code"},
		{"plan limits", map[string]string{"regions/fra.yaml": region, "plans/pro.yaml": "plan: pro\nlimits: { burst: -1 }\n"}, "not negative"},
		{"cell unknown key", map[string]string{"regions/fra.yaml": region, "cells/fra-1.yaml": cell + "capcity: {}\n"}, "capcity"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys := fstest.MapFS{}
			for k, v := range tt.files {
				fsys[k] = &fstest.MapFile{Data: []byte(v)}
			}
			_, err := registry.Load(fsys)
			if !errors.Is(err, registry.ErrInvalid) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Load() error got = %v, want = invalid naming %q", err, tt.want)
			}
		})
	}
}

// TestParseBytes reads binary and decimal units.
func TestParseBytes(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want registry.Bytes
	}{{"512", 512}, {"1KiB", 1024}, {"3TiB", 3 << 40}, {"2GB", 2e9}, {"1.5 GiB", 3 << 29}} {
		if got, err := registry.ParseBytes(tt.in); err != nil || got != tt.want {
			t.Errorf("ParseBytes(%q) got = %d, %v, want = %d", tt.in, got, err, tt.want)
		}
	}
}
