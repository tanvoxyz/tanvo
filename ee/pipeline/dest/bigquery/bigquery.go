// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package bigquery writes tables to a BigQuery dataset with load jobs.
//
// Each write is one load job of newline-delimited JSON that appends to
// the table, creating it when missing and adding the columns it lacks.
// Tables are partitioned by the day of updated_at and clustered by
// organization_id and id. They are change logs: a row is appended again
// each time it changes, so a query keeps the copy with the latest
// updated_at for each id (QUALIFY ROW_NUMBER() OVER (PARTITION BY id
// ORDER BY updated_at DESC) = 1), and leaves out the ids of the
// record_deletions table. Decimals are BIGNUMERIC, JSON is JSON, and
// arrays are JSON arrays.
package bigquery

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

// The BIGNUMERIC type's precision and scale.
const (
	DecimalPrecision = 76
	DecimalScale     = 38
)

// scope is the OAuth scope of the BigQuery API.
const scope = "https://www.googleapis.com/auth/bigquery"

// Options configure a [Destination].
type Options struct {
	Project string
	Dataset string
	// Location is the dataset's location, such as EU.
	Location string
	// Endpoint is https://bigquery.googleapis.com when empty.
	Endpoint string
	// TokenSource authenticates the requests.
	TokenSource oauth2.TokenSource
	// HTTPClient sends the requests, with TokenSource's tokens;
	// http.DefaultClient's transport when nil.
	HTTPClient *http.Client
	// PollInterval is the first wait between two looks at a job; one
	// second when zero. Each wait doubles, up to 10 seconds.
	PollInterval time.Duration
}

// TokenSource returns the token source of a service account key file, or
// of the application default credentials when file is empty.
func TokenSource(ctx context.Context, file string) (oauth2.TokenSource, error) {
	if file == "" {
		creds, err := google.FindDefaultCredentials(ctx, scope)
		if err != nil {
			return nil, fmt.Errorf("bigquery: credentials: %w", err)
		}
		return creds.TokenSource, nil
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("bigquery: credentials: %w", err)
	}
	creds, err := google.CredentialsFromJSONWithType(ctx, b, google.ServiceAccount, scope)
	if err != nil {
		return nil, fmt.Errorf("bigquery: credentials: %w", err)
	}
	return creds.TokenSource, nil
}

// Destination writes to one dataset.
type Destination struct {
	o      Options
	client *http.Client
}

// New returns the destination of o.
func New(o Options) (*Destination, error) {
	if o.Project == "" || o.Dataset == "" || o.TokenSource == nil {
		return nil, errors.New("bigquery: the project, dataset and credentials are required")
	}
	if o.Endpoint == "" {
		o.Endpoint = "https://bigquery.googleapis.com"
	}
	o.Endpoint = strings.TrimSuffix(o.Endpoint, "/")
	if o.PollInterval == 0 {
		o.PollInterval = time.Second
	}
	base := http.DefaultTransport
	timeout := time.Duration(0)
	if o.HTTPClient != nil {
		if o.HTTPClient.Transport != nil {
			base = o.HTTPClient.Transport
		}
		timeout = o.HTTPClient.Timeout
	}
	client := &http.Client{Timeout: timeout, Transport: &oauth2.Transport{Source: oauth2.ReuseTokenSource(nil, o.TokenSource), Base: base}}
	return &Destination{o: o, client: client}, nil
}

// Prepare does nothing: each load job creates the table or adds its
// missing columns.
func (d *Destination) Prepare(context.Context, table.Table) error { return nil }

// field is a field of a table schema.
type field struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Mode string `json:"mode"`
}

// fieldType returns the BigQuery type of a logical type.
func fieldType(t table.Type) string {
	switch t {
	case table.Int64:
		return "INT64"
	case table.Float64:
		return "FLOAT64"
	case table.Bool:
		return "BOOL"
	case table.Decimal:
		return "BIGNUMERIC"
	case table.Timestamp:
		return "TIMESTAMP"
	case table.Date:
		return "DATE"
	case table.JSON:
		return "JSON"
	}
	return "STRING"
}

// job is the part of a job resource the destination reads and writes.
type job struct {
	JobReference  jobReference   `json:"jobReference"`
	Configuration map[string]any `json:"configuration,omitempty"`
	Status        *jobStatus     `json:"status,omitempty"`
}

type jobReference struct {
	ProjectID string `json:"projectId"`
	JobID     string `json:"jobId"`
	Location  string `json:"location,omitempty"`
}

type jobStatus struct {
	State       string     `json:"state"`
	ErrorResult *jobError  `json:"errorResult"`
	Errors      []jobError `json:"errors"`
}

type jobError struct {
	Reason   string `json:"reason"`
	Location string `json:"location"`
	Message  string `json:"message"`
}

// Write appends rows to t's table with one load job and waits for it.
func (d *Destination) Write(ctx context.Context, t table.Table, rows []table.Row) error {
	if len(rows) == 0 {
		return nil
	}
	data, err := ndjson(t, rows)
	if err != nil {
		return fmt.Errorf("bigquery: %w", err)
	}
	fields := make([]field, len(t.Columns))
	for i, c := range t.Columns {
		fields[i] = field{Name: c.Name, Type: fieldType(c.Type), Mode: "NULLABLE"}
	}
	var suffix [8]byte
	_, _ = rand.Read(suffix[:])
	ref := jobReference{ProjectID: d.o.Project, JobID: "tanvo_" + t.Name + "_" + hex.EncodeToString(suffix[:]), Location: d.o.Location}
	spec := job{JobReference: ref, Configuration: map[string]any{"load": map[string]any{
		"destinationTable":    map[string]string{"projectId": d.o.Project, "datasetId": d.o.Dataset, "tableId": t.Name},
		"sourceFormat":        "NEWLINE_DELIMITED_JSON",
		"schema":              map[string]any{"fields": fields},
		"writeDisposition":    "WRITE_APPEND",
		"createDisposition":   "CREATE_IF_NEEDED",
		"schemaUpdateOptions": []string{"ALLOW_FIELD_ADDITION"},
		"timePartitioning":    map[string]string{"type": "DAY", "field": table.ColumnUpdatedAt},
		"clustering":          map[string]any{"fields": []string{table.ColumnOrganization, table.ColumnID}},
	}}}
	j, err := d.insert(ctx, spec, data)
	if err != nil {
		return fmt.Errorf("bigquery: load %s: %w", t.Name, err)
	}
	if err := d.wait(ctx, j); err != nil {
		return fmt.Errorf("bigquery: load %s (job %s): %w", t.Name, ref.JobID, err)
	}
	return nil
}

// ndjson returns rows as newline-delimited JSON objects.
func ndjson(t table.Table, rows []table.Row) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	obj := make(map[string]any, len(t.Columns))
	for _, r := range rows {
		clear(obj)
		for i, c := range t.Columns {
			v := r[i]
			if v == nil {
				continue
			}
			switch c.Type {
			case table.Int64:
				// Quoted, so that no reader rounds it.
				v = strconv.FormatInt(v.(int64), 10)
			case table.Decimal:
				if err := table.FitsDecimal(v.(string), DecimalPrecision, DecimalScale); err != nil {
					return nil, fmt.Errorf("%s.%s: %w", t.Name, c.Name, err)
				}
			case table.Timestamp:
				v = table.TimestampText(v.(time.Time))
			case table.JSON:
				// A JSON column loads a JSON value, not a string holding one.
				if !json.Valid([]byte(v.(string))) {
					return nil, fmt.Errorf("%s.%s: invalid JSON", t.Name, c.Name)
				}
				v = json.RawMessage(v.(string))
			}
			obj[c.Name] = v
		}
		if err := enc.Encode(obj); err != nil {
			return nil, fmt.Errorf("%s: %w", t.Name, err)
		}
	}
	return buf.Bytes(), nil
}

// insert starts a load job with a multipart upload. A job that exists
// already, from a retried request, is returned.
func (d *Destination) insert(ctx context.Context, spec job, data []byte) (job, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	meta, err := w.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/json; charset=UTF-8"}})
	if err != nil {
		return job{}, err
	}
	if err := json.NewEncoder(meta).Encode(spec); err != nil {
		return job{}, err
	}
	media, err := w.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/octet-stream"}})
	if err != nil {
		return job{}, err
	}
	if _, err := media.Write(data); err != nil {
		return job{}, err
	}
	if err := w.Close(); err != nil {
		return job{}, err
	}
	u := fmt.Sprintf("%s/upload/bigquery/v2/projects/%s/jobs?uploadType=multipart", d.o.Endpoint, url.PathEscape(d.o.Project))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, &body)
	if err != nil {
		return job{}, err
	}
	req.Header.Set("Content-Type", "multipart/related; boundary="+w.Boundary())
	var j job
	status, err := d.do(req, &j)
	if status == http.StatusConflict {
		return spec, nil
	}
	return j, err
}

// wait polls j until it is done.
func (d *Destination) wait(ctx context.Context, j job) error {
	pause := d.o.PollInterval
	for {
		if j.Status != nil && j.Status.State == "DONE" {
			if e := j.Status.ErrorResult; e != nil {
				msg := e.Message
				for i, more := range j.Status.Errors {
					if i == 3 {
						break
					}
					if more.Message != e.Message {
						msg += "; " + more.Message
					}
				}
				return errors.New(msg)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
		pause = min(2*pause, 10*time.Second)
		u := fmt.Sprintf("%s/bigquery/v2/projects/%s/jobs/%s", d.o.Endpoint, url.PathEscape(d.o.Project), url.PathEscape(j.JobReference.JobID))
		if d.o.Location != "" {
			u += "?location=" + url.QueryEscape(d.o.Location)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		if _, err := d.do(req, &j); err != nil {
			return err
		}
	}
}

// do sends req and decodes a successful response into out.
func (d *Destination) do(req *http.Request, out any) (int, error) {
	resp, err := d.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode/100 != 2 {
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(b, &e) == nil && e.Error.Message != "" {
			return resp.StatusCode, fmt.Errorf("%s: %s", resp.Status, e.Error.Message)
		}
		return resp.StatusCode, errors.New(resp.Status)
	}
	if err := json.Unmarshal(b, out); err != nil {
		return resp.StatusCode, fmt.Errorf("decode response: %w", err)
	}
	return resp.StatusCode, nil
}
