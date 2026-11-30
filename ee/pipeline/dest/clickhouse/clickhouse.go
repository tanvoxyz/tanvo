// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package clickhouse writes tables to ClickHouse over its HTTP interface.
//
// Each table is a ReplacingMergeTree ordered by (organization_id, id)
// with updated_at as its version, so that a merge, or a FINAL query,
// keeps each row's latest copy. Decimals are Decimal(38, 15), timestamps
// DateTime64(6, 'UTC'), dates Date32, and JSON and arrays String.
package clickhouse

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

// The decimal type's precision and scale.
const (
	DecimalPrecision = 38
	DecimalScale     = 15
)

// Options configure a [Destination].
type Options struct {
	// URL is the HTTP interface, such as https://clickhouse:8443.
	URL      string
	Database string
	User     string
	Password string
	// HTTPClient sends the queries; http.DefaultClient when nil.
	HTTPClient *http.Client
}

// Destination writes to one ClickHouse database.
type Destination struct {
	o Options
}

// New returns the destination of o.
func New(o Options) (*Destination, error) {
	u, err := url.Parse(o.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("clickhouse: url %q: want http or https", o.URL)
	}
	if o.HTTPClient == nil {
		o.HTTPClient = http.DefaultClient
	}
	o.URL = strings.TrimSuffix(o.URL, "/")
	return &Destination{o: o}, nil
}

// quote quotes an identifier.
func quote(name string) string {
	return "`" + strings.ReplaceAll(strings.ReplaceAll(name, `\`, `\\`), "`", "\\`") + "`"
}

// columnType returns the ClickHouse type of c.
func columnType(c table.Column) string {
	switch c.Name {
	case table.ColumnOrganization, table.ColumnID:
		return "String"
	case table.ColumnUpdatedAt:
		return "DateTime64(6, 'UTC')"
	}
	var t string
	switch c.Type {
	case table.Int64:
		t = "Int64"
	case table.Float64:
		t = "Float64"
	case table.Bool:
		t = "Bool"
	case table.Decimal:
		t = fmt.Sprintf("Decimal(%d, %d)", DecimalPrecision, DecimalScale)
	case table.Timestamp:
		t = "DateTime64(6, 'UTC')"
	case table.Date:
		t = "Date32"
	default:
		t = "String"
	}
	return "Nullable(" + t + ")"
}

// Prepare creates t's table when missing and adds the columns it lacks.
func (d *Destination) Prepare(ctx context.Context, t table.Table) error {
	name := quote(d.o.Database) + "." + quote(t.Name)
	cols := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		cols[i] = quote(c.Name) + " " + columnType(c)
	}
	create := fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (%s) ENGINE = ReplacingMergeTree(%s) ORDER BY (%s, %s)",
		name, strings.Join(cols, ", "), quote(table.ColumnUpdatedAt), quote(table.ColumnOrganization), quote(table.ColumnID))
	if _, err := d.query(ctx, create, nil, nil); err != nil {
		return fmt.Errorf("clickhouse: create %s: %w", t.Name, err)
	}
	body, err := d.query(ctx, "SELECT name FROM system.columns WHERE database = {db:String} AND table = {t:String} FORMAT JSONEachRow",
		url.Values{"param_db": {d.o.Database}, "param_t": {t.Name}}, nil)
	if err != nil {
		return fmt.Errorf("clickhouse: columns of %s: %w", t.Name, err)
	}
	have := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(body))
	for sc.Scan() {
		var c struct{ Name string }
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			return fmt.Errorf("clickhouse: columns of %s: %w", t.Name, err)
		}
		have[c.Name] = true
	}
	var add []string
	for _, c := range t.Columns {
		if !have[c.Name] {
			add = append(add, "ADD COLUMN IF NOT EXISTS "+quote(c.Name)+" "+columnType(c))
		}
	}
	if len(add) > 0 {
		if _, err := d.query(ctx, "ALTER TABLE "+name+" "+strings.Join(add, ", "), nil, nil); err != nil {
			return fmt.Errorf("clickhouse: add columns to %s: %w", t.Name, err)
		}
	}
	return nil
}

// Write appends rows to t's table in one insert.
func (d *Destination) Write(ctx context.Context, t table.Table, rows []table.Row) error {
	if len(rows) == 0 {
		return nil
	}
	var body bytes.Buffer
	enc := json.NewEncoder(&body)
	obj := make(map[string]any, len(t.Columns))
	for _, r := range rows {
		for i, c := range t.Columns {
			v, err := value(c, r[i])
			if err != nil {
				return fmt.Errorf("clickhouse: %s.%s: %w", t.Name, c.Name, err)
			}
			obj[c.Name] = v
		}
		if err := enc.Encode(obj); err != nil {
			return fmt.Errorf("clickhouse: %s: %w", t.Name, err)
		}
	}
	cols := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		cols[i] = quote(c.Name)
	}
	insert := fmt.Sprintf("INSERT INTO %s.%s (%s) FORMAT JSONEachRow", quote(d.o.Database), quote(t.Name), strings.Join(cols, ", "))
	if _, err := d.query(ctx, insert, nil, &body); err != nil {
		return fmt.Errorf("clickhouse: insert into %s: %w", t.Name, err)
	}
	return nil
}

// value returns v as JSONEachRow reads it into c's column.
func value(c table.Column, v any) (any, error) {
	switch v := v.(type) {
	case nil:
		return nil, nil
	case time.Time:
		return v.UTC().Format("2006-01-02 15:04:05.000000"), nil
	case string:
		if c.Type == table.Decimal {
			if err := table.FitsDecimal(v, DecimalPrecision, DecimalScale); err != nil {
				return nil, err
			}
		}
		return v, nil
	}
	return v, nil
}

// query runs a statement: the query in the URL, body as its data.
func (d *Destination) query(ctx context.Context, q string, params url.Values, body io.Reader) ([]byte, error) {
	if params == nil {
		params = url.Values{}
	}
	params.Set("database", d.o.Database)
	method := http.MethodPost
	var req *http.Request
	var err error
	if body == nil {
		req, err = http.NewRequestWithContext(ctx, method, d.o.URL+"/?"+params.Encode(), strings.NewReader(q))
	} else {
		params.Set("query", q)
		req, err = http.NewRequestWithContext(ctx, method, d.o.URL+"/?"+params.Encode(), body)
	}
	if err != nil {
		return nil, err
	}
	if d.o.User != "" {
		req.Header.Set("X-ClickHouse-User", d.o.User)
	}
	if d.o.Password != "" {
		req.Header.Set("X-ClickHouse-Key", d.o.Password)
	}
	resp, err := d.o.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(b))
		if msg == "" {
			msg = resp.Status
		}
		return nil, errors.New(msg)
	}
	return b, nil
}
