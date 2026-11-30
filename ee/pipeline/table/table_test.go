// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package table_test

import (
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

func TestFitsDecimal(t *testing.T) {
	tests := []struct {
		s    string
		ok   bool
		name string
	}{
		{"0", true, "zero"},
		{"-12.5", true, "negative"},
		{"123456789012345678901234567890123.12345", false, "too many whole digits"},
		{"12345678901234567890123.123456789012345", true, "38 digits at scale 15"},
		{"1.1234567890123456", false, "scale 16"},
		{"1.1234567890123450000", true, "trailing zeros"},
		{"000000000000000000000000001.5", true, "leading zeros"},
		{"", false, "empty"},
		{"1e5", false, "exponent"},
		{"NaN", false, "not a number"},
		{".5", true, "no whole part"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := table.FitsDecimal(tt.s, 38, 15)
			if got := err == nil; got != tt.ok {
				t.Errorf("FitsDecimal(%q) error = %v, want ok = %v", tt.s, err, tt.ok)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	tb := table.Table{Name: "invoices", Columns: []table.Column{
		{Name: "id", Type: table.String},
		{Name: "total", Type: table.Int64},
		{Name: "updated_at", Type: table.Timestamp},
	}}
	tests := []struct {
		name string
		row  table.Row
		ok   bool
	}{
		{"matching", table.Row{"a", int64(1), time.Now()}, true},
		{"nulls", table.Row{nil, nil, nil}, true},
		{"short", table.Row{"a"}, false},
		{"wrong type", table.Row{"a", 1, time.Now()}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tb.Check(tt.row)
			if got := err == nil; got != tt.ok {
				t.Errorf("Check() error = %v, want ok = %v", err, tt.ok)
			}
		})
	}
}

func TestName(t *testing.T) {
	if got, want := table.Name("tanvo_", "exports_invoices"), "tanvo_invoices"; got != want {
		t.Errorf("Name() = %q, want %q", got, want)
	}
}
