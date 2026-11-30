// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package clickhouse_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/ee/pipeline/dest/clickhouse"
	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

// fake records the statements it receives and answers the column query
// with columns.
type fake struct {
	mu         sync.Mutex
	statements []string
	bodies     []string
	columns    string
	fail       string
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("X-ClickHouse-User") != "u" || r.Header.Get("X-ClickHouse-Key") != "p" || r.URL.Query().Get("database") != "billing" {
		http.Error(w, "auth", http.StatusUnauthorized)
		return
	}
	b, _ := io.ReadAll(r.Body)
	q := r.URL.Query().Get("query")
	if q == "" {
		q, b = string(b), nil
	}
	f.statements = append(f.statements, q)
	f.bodies = append(f.bodies, string(b))
	switch {
	case f.fail != "" && strings.HasPrefix(q, f.fail):
		http.Error(w, "Code: 27. DB::Exception: Cannot parse input", http.StatusBadRequest)
	case strings.HasPrefix(q, "SELECT name FROM system.columns"):
		_, _ = io.WriteString(w, f.columns)
	}
}

var invoices = table.Table{View: "exports_invoices", Name: "invoices", Columns: []table.Column{
	{Name: "organization_id", Type: table.String},
	{Name: "id", Type: table.String},
	{Name: "total", Type: table.Decimal},
	{Name: "count", Type: table.Int64},
	{Name: "paid", Type: table.Bool},
	{Name: "issued_on", Type: table.Date},
	{Name: "metadata", Type: table.JSON},
	{Name: "updated_at", Type: table.Timestamp},
}}

func newDest(t *testing.T, f *fake) *clickhouse.Destination {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	d, err := clickhouse.New(clickhouse.Options{URL: srv.URL + "/", Database: "billing", User: "u", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestPrepare(t *testing.T) {
	tests := []struct {
		name, columns, want string
	}{
		{
			name: "new table",
			want: "CREATE TABLE IF NOT EXISTS `billing`.`invoices` (`organization_id` String, `id` String, " +
				"`total` Nullable(Decimal(38, 15)), `count` Nullable(Int64), `paid` Nullable(Bool), `issued_on` Nullable(Date32), " +
				"`metadata` Nullable(String), `updated_at` DateTime64(6, 'UTC')) ENGINE = ReplacingMergeTree(`updated_at`) " +
				"ORDER BY (`organization_id`, `id`)|SELECT name FROM system.columns WHERE database = {db:String} AND table = {t:String} FORMAT JSONEachRow|" +
				"ALTER TABLE `billing`.`invoices` ADD COLUMN IF NOT EXISTS `organization_id` String, ADD COLUMN IF NOT EXISTS `id` String, " +
				"ADD COLUMN IF NOT EXISTS `total` Nullable(Decimal(38, 15)), ADD COLUMN IF NOT EXISTS `count` Nullable(Int64), " +
				"ADD COLUMN IF NOT EXISTS `paid` Nullable(Bool), ADD COLUMN IF NOT EXISTS `issued_on` Nullable(Date32), " +
				"ADD COLUMN IF NOT EXISTS `metadata` Nullable(String), ADD COLUMN IF NOT EXISTS `updated_at` DateTime64(6, 'UTC')",
		},
		{
			name: "one column missing",
			columns: `{"name":"organization_id"}` + "\n" + `{"name":"id"}` + "\n" + `{"name":"total"}` + "\n" + `{"name":"count"}` + "\n" +
				`{"name":"paid"}` + "\n" + `{"name":"issued_on"}` + "\n" + `{"name":"updated_at"}` + "\n",
			want: "ALTER TABLE `billing`.`invoices` ADD COLUMN IF NOT EXISTS `metadata` Nullable(String)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fake{columns: tt.columns}
			if err := newDest(t, f).Prepare(t.Context(), invoices); err != nil {
				t.Fatalf("Prepare() error = %v", err)
			}
			got := strings.Join(f.statements, "|")
			if !strings.HasSuffix(got, tt.want) {
				t.Errorf("statements = %s, want ending with %s", got, tt.want)
			}
		})
	}
}

func TestWrite(t *testing.T) {
	f := &fake{}
	d := newDest(t, f)
	at := time.Date(2026, 11, 30, 12, 0, 0, 123456000, time.UTC)
	err := d.Write(t.Context(), invoices, []table.Row{
		{"org", "inv_1", "12.50", int64(3), true, "2026-11-30", `{"a": 1}`, at},
		{"org", "inv_2", nil, nil, nil, nil, nil, at},
	})
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if got, want := f.statements[0], "INSERT INTO `billing`.`invoices` (`organization_id`, `id`, `total`, `count`, `paid`, `issued_on`, `metadata`, `updated_at`) FORMAT JSONEachRow"; got != want {
		t.Errorf("statement = %s, want %s", got, want)
	}
	want := `{"count":3,"id":"inv_1","issued_on":"2026-11-30","metadata":"{\"a\": 1}","organization_id":"org","paid":true,"total":"12.50","updated_at":"2026-11-30 12:00:00.123456"}` + "\n" +
		`{"count":null,"id":"inv_2","issued_on":null,"metadata":null,"organization_id":"org","paid":null,"total":null,"updated_at":"2026-11-30 12:00:00.123456"}` + "\n"
	if got := f.bodies[0]; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestWriteErrors(t *testing.T) {
	at := time.Now()
	tests := []struct {
		name, fail, want string
		row              table.Row
	}{
		{"decimal too precise", "", "digits after the point", table.Row{"org", "i", "0.1234567890123456", nil, nil, nil, nil, at}},
		{"server error", "INSERT", "Cannot parse input", table.Row{"org", "i", "1", nil, nil, nil, nil, at}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := newDest(t, &fake{fail: tt.fail}).Write(t.Context(), invoices, []table.Row{tt.row})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Write() error = %v, want one containing %q", err, tt.want)
			}
		})
	}
}

func TestNew(t *testing.T) {
	if _, err := clickhouse.New(clickhouse.Options{URL: "ftp://x", Database: "d"}); err == nil {
		t.Error("New(ftp) error = nil, want one")
	}
}
