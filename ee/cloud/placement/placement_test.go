// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package placement_test

import (
	"errors"
	"testing"
	"testing/fstest"
	"time"

	"github.com/tanvoxyz/tanvo/ee/cloud/placement"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
)

// load builds a registry from YAML files.
func load(t *testing.T, files map[string]string) *registry.Registry {
	t.Helper()
	fsys := fstest.MapFS{}
	for k, v := range files {
		fsys[k] = &fstest.MapFile{Data: []byte(v)}
	}
	reg, err := registry.Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

const fra = "region: fra\ncity: Frankfurt\nendpoint: https://fra.tanvo.cloud\nhome: true\ncapacity: { organizations: 1000 }\n"

// cell writes a cell of region fra with extra YAML.
func cell(id, extra string) string {
	return "cell: " + id + "\nregion: fra\napi: http://" + id + "\n" + extra
}

// TestChoose places organizations over cells of different capacities and
// loads.
func TestChoose(t *testing.T) {
	// fra-small declares 1,000 organizations (the region's default),
	// fra-big 10,000; fra-db is bounded by its database size only.
	reg := load(t, map[string]string{
		"regions/fra.yaml":     fra,
		"regions/nyc.yaml":     "region: nyc\ncity: New York\nendpoint: https://nyc.tanvo.cloud\n",
		"cells/fra-small.yaml": cell("fra-small", "state: open\n"),
		"cells/fra-big.yaml":   cell("fra-big", "state: open\ncapacity: { organizations: 10000 }\n"),
		"cells/fra-db.yaml":    cell("fra-db", "state: open\ncapacity: { organizations: 0, postgres_data_bytes: 1TiB }\n"),
		"cells/fra-new.yaml":   cell("fra-new", "state: provisioning\n"),
		"cells/fra-old.yaml":   cell("fra-old", "state: closed\n"),
		"cells/fra-acme.yaml":  cell("fra-acme", "state: open\ndedicated: true\n"),
		"cells/fra-heavy.yaml": cell("fra-heavy", "state: open\nplacement: { weight: 3 }\ncapacity: { organizations: 10000 }\n"),
	})
	tests := []struct {
		name    string
		loads   map[string]placement.Load
		req     placement.Request
		want    string
		wantErr error
	}{
		{
			name: "weight decides between empty cells",
			req:  placement.Request{Region: "fra"},
			want: "fra-heavy",
		},
		{
			name: "relative headroom, not absolute: 900 of 10,000 beats 100 of 1,000 and 0.5 of the database",
			loads: map[string]placement.Load{
				"fra-small": {Organizations: 100},
				"fra-big":   {Organizations: 900},
				"fra-db":    {PostgresDataBytes: 1 << 39},
				"fra-heavy": {Organizations: 7900},
			},
			req:  placement.Request{Region: "fra"},
			want: "fra-big",
		},
		{
			name: "a cell past 1 − headroom takes none",
			loads: map[string]placement.Load{
				"fra-small": {Organizations: 799},
				"fra-big":   {Organizations: 8000},
				"fra-db":    {PostgresDataBytes: 900 << 30},
				"fra-heavy": {Organizations: 8000},
			},
			req:  placement.Request{Region: "fra"},
			want: "fra-small",
		},
		{
			name: "no open cell has headroom",
			loads: map[string]placement.Load{
				"fra-small": {Organizations: 800},
				"fra-big":   {Organizations: 8000},
				"fra-db":    {PostgresDataBytes: 900 << 30},
				"fra-heavy": {Organizations: 9000},
			},
			req:     placement.Request{Region: "fra"},
			wantErr: placement.ErrNoCapacity,
		},
		{
			name: "a dedicated cell by name, whatever its load",
			loads: map[string]placement.Load{
				"fra-acme": {Organizations: 999},
			},
			req:  placement.Request{Region: "fra", Cell: "fra-acme"},
			want: "fra-acme",
		},
		{
			name:    "a provisioning cell by name",
			req:     placement.Request{Region: "fra", Cell: "fra-new"},
			wantErr: errAny,
		},
		{
			name:    "a cell of another region",
			req:     placement.Request{Region: "nyc", Cell: "fra-big"},
			wantErr: errAny,
		},
		{
			name:    "a region without cells",
			req:     placement.Request{Region: "nyc"},
			wantErr: placement.ErrNoCapacity,
		},
		{
			name:    "an unknown region",
			req:     placement.Request{Region: "sgp"},
			wantErr: errAny,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := placement.Choose(reg, tt.loads, tt.req)
			switch {
			case errors.Is(tt.wantErr, errAny) && err == nil:
				t.Errorf("Choose() got = %s, want = error", got.ID)
			case tt.wantErr != nil && !errors.Is(tt.wantErr, errAny) && !errors.Is(err, tt.wantErr):
				t.Errorf("Choose() error got = %v, want = %v", err, tt.wantErr)
			case tt.wantErr == nil && (err != nil || got.ID != tt.want):
				t.Errorf("Choose() got = %s, %v, want = %s", got.ID, err, tt.want)
			}
		})
	}
}

var errAny = errors.New("any error")

// TestUtilization takes the worst declared limit and skips missing ones.
func TestUtilization(t *testing.T) {
	c := registry.Capacity{Organizations: 100, EventsPerDay: 1e6, RestoreTimeObjective: registry.Duration(time.Hour)}
	tests := []struct {
		name  string
		load  placement.Load
		want  float64
		limit string
	}{
		{"organizations", placement.Load{Organizations: 50, EventsPerDay: 1e5}, 0.5, "organizations"},
		{"events", placement.Load{Organizations: 10, EventsPerDay: 9e5}, 0.9, "events_per_day"},
		{"restore time", placement.Load{RestoreTime: 2 * time.Hour}, 2, "restore_time_objective"},
		{"an undeclared limit is not checked", placement.Load{PostgresDataBytes: 1 << 50}, 0, "organizations"},
	}
	for _, tt := range tests {
		if got, on := placement.Utilization(c, tt.load); got != tt.want || on != tt.limit {
			t.Errorf("%s: Utilization() got = %v on %s, want = %v on %s", tt.name, got, on, tt.want, tt.limit)
		}
	}
}

// TestCheck reports full open cells and the region's open headroom.
func TestCheck(t *testing.T) {
	reg := load(t, map[string]string{
		"regions/fra.yaml":   fra,
		"cells/fra-1.yaml":   cell("fra-1", "state: open\n"),
		"cells/fra-2.yaml":   cell("fra-2", "state: open\n"),
		"cells/fra-old.yaml": cell("fra-old", "state: closed\n"),
	})
	tests := []struct {
		name  string
		loads map[string]placement.Load
		full  []string
		room  float64
		alert bool
	}{
		{"empty", nil, nil, 2, false},
		{"one full, half a cell left", map[string]placement.Load{"fra-1": {Organizations: 850}, "fra-2": {Organizations: 400}}, []string{"fra-1"}, 0.5, true},
		{"a cell and a half left", map[string]placement.Load{"fra-1": {Organizations: 400}, "fra-2": {Organizations: 0}}, nil, 1.5, false},
	}
	for _, tt := range tests {
		reps := placement.Check(reg, tt.loads)
		if len(reps) != 1 {
			t.Fatalf("%s: reports got = %d, want = 1", tt.name, len(reps))
		}
		r := reps[0]
		var full []string
		for _, f := range r.Full {
			full = append(full, f.Cell)
		}
		if len(full) != len(tt.full) || (len(full) > 0 && full[0] != tt.full[0]) || r.OpenHeadroom != tt.room || r.Alert != tt.alert {
			t.Errorf("%s: Check() got = full %v, room %v, alert %v, want = full %v, room %v, alert %v", tt.name, full, r.OpenHeadroom, r.Alert, tt.full, tt.room, tt.alert)
		}
	}
}
