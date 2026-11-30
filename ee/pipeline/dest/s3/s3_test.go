// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package s3_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/apache/arrow-go/v18/parquet/file"
	"github.com/apache/arrow-go/v18/parquet/pqarrow"

	"github.com/tanvoxyz/tanvo/ee/pipeline/dest/s3"
	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

var fees = table.Table{View: "exports_fees", Name: "fees", Columns: []table.Column{
	{Name: "id", Type: table.String},
	{Name: "amount", Type: table.Decimal},
	{Name: "units", Type: table.Int64},
	{Name: "rate", Type: table.Float64},
	{Name: "paid", Type: table.Bool},
	{Name: "on", Type: table.Date},
	{Name: "taxes", Type: table.JSON},
	{Name: "updated_at", Type: table.Timestamp},
}}

var at = time.Date(2026, 11, 30, 12, 34, 56, 789012000, time.UTC)

func TestParquet(t *testing.T) {
	b, err := s3.Parquet(fees, []table.Row{
		{"fee_1", "-12.345", int64(7), 0.5, true, "2026-11-30", `[{"rate": "20"}]`, at},
		{"fee_2", nil, nil, nil, nil, nil, nil, at},
	})
	if err != nil {
		t.Fatalf("Parquet() error = %v", err)
	}
	rec := read(t, b)
	if got, want := rec.NumRows(), int64(2); got != want {
		t.Fatalf("rows = %d, want %d", got, want)
	}
	cols := map[string]string{}
	for i, f := range rec.Schema().Fields() {
		cols[f.Name] = f.Type.String() + "=" + rec.Column(i).String()
	}
	want := map[string]string{
		"id":         `utf8=["fee_1" "fee_2"]`,
		"amount":     "decimal(38, 15)=[-12.345 (null)]",
		"units":      "int64=[7 (null)]",
		"rate":       "float64=[0.5 (null)]",
		"paid":       "bool=[true (null)]",
		"on":         "date32=[20787 (null)]", // 2026-11-30,
		"taxes":      `utf8=["[{\"rate\": \"20\"}]" (null)]`,
		"updated_at": "timestamp[us, tz=UTC]=[1796042096789012 1796042096789012]",
	}
	for k, w := range want {
		if got := cols[k]; got != w {
			t.Errorf("column %s = %s, want %s", k, got, w)
		}
	}
}

func read(t *testing.T, b []byte) arrow.RecordBatch {
	t.Helper()
	pf, err := file.NewParquetReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	r, err := pqarrow.NewFileReader(pf, pqarrow.ArrowReadProperties{}, memory.DefaultAllocator)
	if err != nil {
		t.Fatal(err)
	}
	tbl, err := r.ReadTable(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tbl.Release)
	tr := array.NewTableReader(tbl, -1)
	t.Cleanup(tr.Release)
	if !tr.Next() {
		t.Fatal("no record")
	}
	return tr.RecordBatch()
}

func TestParquetRejectsImpreciseDecimal(t *testing.T) {
	_, err := s3.Parquet(fees, []table.Row{{"fee_1", "0.1234567890123456", nil, nil, nil, nil, nil, at}})
	if err == nil || !strings.Contains(err.Error(), "fees.amount") {
		t.Errorf("Parquet() error = %v, want one naming fees.amount", err)
	}
}

func TestWrite(t *testing.T) {
	var gotPath, gotAuth, gotType string
	var gotBody []byte
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth, gotType = r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `<Error><Code>AccessDenied</Code><Message>Access Denied</Message></Error>`)
		}
	}))
	defer srv.Close()
	d, err := s3.New(s3.Options{
		Bucket: "warehouse", Prefix: "/tanvo/", Region: "eu-west-1", Endpoint: srv.URL,
		AccessKeyID: "AKID", SecretAccessKey: "secret", PathStyle: true, Now: func() time.Time { return at },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Write(t.Context(), fees, []table.Row{{"fee_1", "1", nil, nil, nil, nil, nil, at}}); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if !regexp.MustCompile(`^/warehouse/tanvo/fees/date=2026-11-30/20261130T123456\.789012Z-[0-9a-f]{8}\.parquet$`).MatchString(gotPath) {
		t.Errorf("path = %s, want /warehouse/tanvo/fees/date=2026-11-30/20261130T123456.789012Z-<hex>.parquet", gotPath)
	}
	if !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 Credential=AKID/20261130/eu-west-1/s3/aws4_request, ") {
		t.Errorf("Authorization = %s, want the AKID credential", gotAuth)
	}
	if gotType != "application/vnd.apache.parquet" {
		t.Errorf("Content-Type = %s, want application/vnd.apache.parquet", gotType)
	}
	if rec := read(t, gotBody); rec.NumRows() != 1 {
		t.Errorf("rows = %d, want 1", rec.NumRows())
	}
	status = http.StatusForbidden
	err = d.Write(t.Context(), fees, []table.Row{{"fee_1", "1", nil, nil, nil, nil, nil, at}})
	if err == nil || !strings.Contains(err.Error(), "AccessDenied: Access Denied") {
		t.Errorf("Write() error = %v, want AccessDenied", err)
	}
}

func TestNew(t *testing.T) {
	tests := []struct {
		name string
		o    s3.Options
	}{
		{"no credentials", s3.Options{Bucket: "b", Region: "r"}},
		{"endpoint with path", s3.Options{Bucket: "b", Region: "r", AccessKeyID: "k", SecretAccessKey: "s", Endpoint: "https://h/p"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s3.New(tt.o); err == nil {
				t.Error("New() error = nil, want one")
			}
		})
	}
}
