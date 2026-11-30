// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package bigquery_test

import (
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/tanvoxyz/tanvo/ee/pipeline/dest/bigquery"
	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

// fake is a BigQuery API that takes load jobs and reports them done after
// polls looks, failed with fail when set.
type fake struct {
	mu    sync.Mutex
	polls int
	fail  string
	spec  map[string]any
	data  string
	seen  int
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer tok" {
		http.Error(w, `{"error": {"message": "unauthenticated"}}`, http.StatusUnauthorized)
		return
	}
	done := func(id string) {
		st := map[string]any{"state": "RUNNING"}
		if f.seen >= f.polls {
			st["state"] = "DONE"
			if f.fail != "" {
				st["errorResult"] = map[string]string{"message": f.fail}
				st["errors"] = []map[string]string{{"message": f.fail}, {"message": "row 2: bad"}}
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jobReference": map[string]string{"projectId": "p", "jobId": id}, "status": st})
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/upload/bigquery/v2/projects/p/jobs" && r.URL.Query().Get("uploadType") == "multipart":
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		mr := multipart.NewReader(r.Body, params["boundary"])
		meta, _ := mr.NextPart()
		_ = json.NewDecoder(meta).Decode(&f.spec)
		media, _ := mr.NextPart()
		b, _ := io.ReadAll(media)
		f.data = string(b)
		done(f.spec["jobReference"].(map[string]any)["jobId"].(string))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/bigquery/v2/projects/p/jobs/"):
		if r.URL.Query().Get("location") != "EU" {
			http.Error(w, `{"error": {"message": "not found"}}`, http.StatusNotFound)
			return
		}
		f.seen++
		done(strings.TrimPrefix(r.URL.Path, "/bigquery/v2/projects/p/jobs/"))
	default:
		http.NotFound(w, r)
	}
}

var invoices = table.Table{View: "exports_invoices", Name: "invoices", Columns: []table.Column{
	{Name: "organization_id", Type: table.String},
	{Name: "id", Type: table.String},
	{Name: "total", Type: table.Decimal},
	{Name: "count", Type: table.Int64},
	{Name: "metadata", Type: table.JSON},
	{Name: "issued_on", Type: table.Date},
	{Name: "updated_at", Type: table.Timestamp},
}}

func newDest(t *testing.T, f *fake) *bigquery.Destination {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	d, err := bigquery.New(bigquery.Options{
		Project: "p", Dataset: "billing", Location: "EU", Endpoint: srv.URL,
		TokenSource: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "tok"}), PollInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestWrite(t *testing.T) {
	f := &fake{polls: 2}
	at := time.Date(2026, 11, 30, 12, 0, 0, 5000, time.UTC)
	err := newDest(t, f).Write(t.Context(), invoices, []table.Row{
		{"org", "inv_1", "12.5", int64(9007199254740993), `{"a": [1]}`, "2026-11-30", at},
		{"org", "inv_2", nil, nil, nil, nil, at},
	})
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if f.seen != 2 {
		t.Errorf("polls = %d, want 2", f.seen)
	}
	want := `{"count":"9007199254740993","id":"inv_1","issued_on":"2026-11-30","metadata":{"a":[1]},"organization_id":"org","total":"12.5","updated_at":"2026-11-30T12:00:00.000005Z"}` + "\n" +
		`{"id":"inv_2","organization_id":"org","updated_at":"2026-11-30T12:00:00.000005Z"}` + "\n"
	if f.data != want {
		t.Errorf("data = %s, want %s", f.data, want)
	}
	load := f.spec["configuration"].(map[string]any)["load"].(map[string]any)
	got, _ := json.Marshal(map[string]any{
		"table": load["destinationTable"], "schema": load["schema"], "write": load["writeDisposition"],
		"update": load["schemaUpdateOptions"], "partition": load["timePartitioning"],
	})
	wantSpec := `{"partition":{"field":"updated_at","type":"DAY"},"schema":{"fields":[` +
		`{"mode":"NULLABLE","name":"organization_id","type":"STRING"},{"mode":"NULLABLE","name":"id","type":"STRING"},` +
		`{"mode":"NULLABLE","name":"total","type":"BIGNUMERIC"},{"mode":"NULLABLE","name":"count","type":"INT64"},` +
		`{"mode":"NULLABLE","name":"metadata","type":"JSON"},{"mode":"NULLABLE","name":"issued_on","type":"DATE"},` +
		`{"mode":"NULLABLE","name":"updated_at","type":"TIMESTAMP"}]},` +
		`"table":{"datasetId":"billing","projectId":"p","tableId":"invoices"},"update":["ALLOW_FIELD_ADDITION"],"write":"WRITE_APPEND"}`
	if string(got) != wantSpec {
		t.Errorf("load = %s, want %s", got, wantSpec)
	}
}

func TestWriteErrors(t *testing.T) {
	at := time.Now()
	tests := []struct {
		name, fail, want string
		row              table.Row
	}{
		{"job failed", "Provided Schema does not match", "Provided Schema does not match; row 2: bad", table.Row{"o", "i", nil, nil, nil, nil, at}},
		{"bad JSON", "", "invoices.metadata: invalid JSON", table.Row{"o", "i", nil, nil, "{", nil, at}},
		{"decimal too precise", "", "digits after the point", table.Row{"o", "i", "0." + strings.Repeat("1", 39), nil, nil, nil, at}},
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
