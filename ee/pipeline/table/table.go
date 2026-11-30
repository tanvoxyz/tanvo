// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package table describes what the pipeline copies: a table of logical
// columns, read from one export view, and its rows. Each destination maps
// the logical types onto its own.
package table

import (
	"fmt"
	"strings"
	"time"
)

// Type is the logical type of a column. Its values in a [Row] are:
//
//	String, Decimal, Date, JSON  string (a decimal's exact text, a date's YYYY-MM-DD, compact JSON)
//	Int64                        int64
//	Float64                      float64
//	Bool                         bool
//	Timestamp                    time.Time in UTC, to the microsecond
//
// and nil for NULL, whatever the type.
type Type int

// The logical types.
const (
	String Type = iota
	Int64
	Float64
	Bool
	Decimal
	Timestamp
	Date
	JSON
)

var typeNames = [...]string{"string", "int64", "float64", "bool", "decimal", "timestamp", "date", "json"}

// String returns the type's name.
func (t Type) String() string {
	if int(t) < len(typeNames) {
		return typeNames[t]
	}
	return fmt.Sprintf("Type(%d)", int(t))
}

// Column is a column of a table.
type Column struct {
	// Name is the view's column name.
	Name string
	// Type is the column's logical type.
	Type Type
	// SourceType is the view column's PostgreSQL type, as format_type
	// names it.
	SourceType string
}

// The columns every synced view has.
const (
	ColumnOrganization = "organization_id"
	ColumnID           = "id"
	ColumnUpdatedAt    = "updated_at"
)

// ViewPrefix is the prefix of the export views' names, which the
// destination tables' names leave out.
const ViewPrefix = "exports_"

// DeletionsView is the view of the deletion records.
const DeletionsView = "exports_record_deletions"

// Table is the schema of one view as the destinations store it.
type Table struct {
	// View is the export view, such as exports_invoices.
	View string
	// Name is the destination table's name: the view's without its
	// prefix, such as invoices, after the sync's table prefix.
	Name string
	// Columns are the view's columns, in order.
	Columns []Column
}

// Name returns the destination table name of view with prefix.
func Name(prefix, view string) string {
	return prefix + strings.TrimPrefix(view, ViewPrefix)
}

// Index returns the position of the column named name, or -1.
func (t Table) Index(name string) int {
	for i, c := range t.Columns {
		if c.Name == name {
			return i
		}
	}
	return -1
}

// Row is a row of a table, its values in the order of the columns.
type Row []any

// Check reports a value of r whose Go type does not match its column.
func (t Table) Check(r Row) error {
	if len(r) != len(t.Columns) {
		return fmt.Errorf("table %s: row of %d values, want %d", t.Name, len(r), len(t.Columns))
	}
	for i, v := range r {
		if v == nil {
			continue
		}
		c := t.Columns[i]
		ok := false
		switch c.Type {
		case String, Decimal, Date, JSON:
			_, ok = v.(string)
		case Int64:
			_, ok = v.(int64)
		case Float64:
			_, ok = v.(float64)
		case Bool:
			_, ok = v.(bool)
		case Timestamp:
			_, ok = v.(time.Time)
		}
		if !ok {
			return fmt.Errorf("table %s: column %s: %T is not a %s value", t.Name, c.Name, v, c.Type)
		}
	}
	return nil
}

// FitsDecimal reports whether the decimal text s has at most precision
// digits, of which at most scale after the point, so that a destination's
// fixed decimal holds it exactly. Trailing zeros after the point and
// leading zeros do not count.
func FitsDecimal(s string, precision, scale int) error {
	digits := strings.TrimPrefix(strings.TrimPrefix(s, "-"), "+")
	whole, frac, _ := strings.Cut(digits, ".")
	if whole == "" && frac == "" || strings.Trim(whole+frac, "0123456789") != "" {
		return fmt.Errorf("%q is not a decimal number", s)
	}
	whole = strings.TrimLeft(whole, "0")
	frac = strings.TrimRight(frac, "0")
	if len(frac) > scale {
		return fmt.Errorf("%s has %d digits after the point, more than the %d the destination keeps", s, len(frac), scale)
	}
	if len(whole) > precision-scale {
		return fmt.Errorf("%s has %d digits before the point, more than the %d the destination keeps", s, len(whole), precision-scale)
	}
	return nil
}

// TimestampText returns t in UTC as RFC 3339 with microseconds, the form
// the text-based destinations read.
func TimestampText(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000000Z")
}
