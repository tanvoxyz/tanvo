// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package s3 writes tables to an S3 bucket, or an S3-compatible store, as
// Parquet files.
//
// Each write is one zstd-compressed file at
// <prefix>/<table>/date=<YYYY-MM-DD>/<time>-<random>.parquet, the date
// and time those of the write in UTC. The files of a table are a change
// log: a row is written again each time it changes, so a reader keeps the
// copy with the latest updated_at for each id, and leaves out the ids of
// the record_deletions table. Decimals are decimal(38, 15), timestamps
// microseconds in UTC, dates date32, and JSON and arrays strings.
package s3

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

// Options configure a [Destination].
type Options struct {
	Bucket string
	// Prefix is put before each object key.
	Prefix string
	Region string
	// Endpoint is the service URL, scheme and host only;
	// https://s3.<region>.amazonaws.com when empty.
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	// PathStyle addresses the bucket in the path rather than the host.
	PathStyle bool
	// HTTPClient sends the requests; http.DefaultClient when nil.
	HTTPClient *http.Client
	// Now is the clock of signatures and file names; time.Now when nil.
	Now func() time.Time
}

// Destination writes Parquet files to one bucket.
type Destination struct {
	o      Options
	scheme string
	host   string
	prefix string
	signer signer
}

// New returns the destination of o. It does not contact the service.
func New(o Options) (*Destination, error) {
	if o.Endpoint == "" {
		o.Endpoint = "https://s3." + o.Region + ".amazonaws.com"
	}
	u, err := url.Parse(o.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.Trim(u.Path, "/") != "" {
		return nil, fmt.Errorf("s3: endpoint %q: want a scheme and host only", o.Endpoint)
	}
	if o.Bucket == "" || o.Region == "" || o.AccessKeyID == "" || o.SecretAccessKey == "" {
		return nil, errors.New("s3: the bucket, region and credentials are required")
	}
	if o.HTTPClient == nil {
		o.HTTPClient = http.DefaultClient
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	d := &Destination{o: o, scheme: u.Scheme, host: u.Host, signer: signer{
		accessKeyID: o.AccessKeyID, secretAccessKey: o.SecretAccessKey, sessionToken: o.SessionToken,
		region: o.Region, service: "s3",
	}}
	if p := strings.Trim(o.Prefix, "/"); p != "" {
		d.prefix = p + "/"
	}
	return d, nil
}

// Prepare does nothing: each file carries its schema.
func (d *Destination) Prepare(context.Context, table.Table) error { return nil }

// Write writes rows of t as one Parquet file.
func (d *Destination) Write(ctx context.Context, t table.Table, rows []table.Row) error {
	if len(rows) == 0 {
		return nil
	}
	body, err := Parquet(t, rows)
	if err != nil {
		return fmt.Errorf("s3: %w", err)
	}
	now := d.o.Now().UTC()
	var suffix [4]byte
	_, _ = rand.Read(suffix[:])
	key := fmt.Sprintf("%s%s/date=%s/%s-%s.parquet", d.prefix, t.Name, now.Format(time.DateOnly),
		now.Format("20060102T150405.000000Z"), hex.EncodeToString(suffix[:]))
	if err := d.put(ctx, key, body); err != nil {
		return fmt.Errorf("s3: put %s: %w", key, err)
	}
	return nil
}

// objectURL is the URL of the object key.
func (d *Destination) objectURL(key string) *url.URL {
	u := &url.URL{Scheme: d.scheme, Host: d.host, Path: "/" + key}
	if d.o.PathStyle {
		u.Path = "/" + d.o.Bucket + "/" + key
	} else {
		u.Host = d.o.Bucket + "." + d.host
	}
	u.RawPath = awsEscape(u.Path, false)
	return u
}

// put stores body at key with PutObject.
func (d *Destination) put(ctx context.Context, key string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, d.objectURL(key).String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/vnd.apache.parquet")
	d.signer.sign(req, hexSHA256(body), d.o.Now())
	resp, err := d.o.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 == 2 {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	var e struct {
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if xml.Unmarshal(b, &e) == nil && e.Code != "" {
		return fmt.Errorf("%s: %s: %s", resp.Status, e.Code, e.Message)
	}
	return errors.New(resp.Status)
}
