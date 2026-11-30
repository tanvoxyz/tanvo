// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package dest opens the destinations of the syncs: S3 (Parquet files),
// BigQuery, Snowflake and ClickHouse.
//
// Every destination keeps a change log per table: a row is written again
// each time it changes, and deletions are rows of the record_deletions
// table. A run that fails after writing rows writes them again on the next
// run, so readers keep the copy with the latest updated_at for each id.
package dest

import (
	"context"
	"errors"
	"net/http"

	"github.com/tanvoxyz/tanvo/ee/pipeline/config"
	"github.com/tanvoxyz/tanvo/ee/pipeline/dest/bigquery"
	"github.com/tanvoxyz/tanvo/ee/pipeline/dest/clickhouse"
	"github.com/tanvoxyz/tanvo/ee/pipeline/dest/s3"
	"github.com/tanvoxyz/tanvo/ee/pipeline/dest/snowflake"
	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

// Destination is where a sync writes its tables.
type Destination interface {
	// Prepare makes the destination ready for rows of t, creating its
	// table or adding the columns it lacks where the destination needs it.
	Prepare(ctx context.Context, t table.Table) error
	// Write appends rows of t.
	Write(ctx context.Context, t table.Table, rows []table.Row) error
}

// Open returns the destination of d, sending its requests with client
// (http.DefaultClient when nil).
func Open(ctx context.Context, d config.Destination, client *http.Client) (Destination, error) {
	switch {
	case d.S3 != nil:
		c := d.S3
		return s3.New(s3.Options{
			Bucket: c.Bucket, Prefix: c.Prefix, Region: c.Region, Endpoint: c.Endpoint,
			AccessKeyID: c.AccessKeyID, SecretAccessKey: c.SecretAccessKey, SessionToken: c.SessionToken,
			PathStyle: c.PathStyle, HTTPClient: client,
		})
	case d.BigQuery != nil:
		c := d.BigQuery
		ts, err := bigquery.TokenSource(ctx, c.CredentialsFile)
		if err != nil {
			return nil, err
		}
		return bigquery.New(bigquery.Options{
			Project: c.Project, Dataset: c.Dataset, Location: c.Location, Endpoint: c.Endpoint,
			TokenSource: ts, HTTPClient: client,
		})
	case d.Snowflake != nil:
		c := d.Snowflake
		key, err := snowflake.ReadPrivateKey(c.PrivateKeyFile)
		if err != nil {
			return nil, err
		}
		return snowflake.New(snowflake.Options{
			Account: c.Account, User: c.User, PrivateKey: key, Role: c.Role, Warehouse: c.Warehouse,
			Database: c.Database, Schema: c.Schema, Endpoint: c.Endpoint, HTTPClient: client,
		})
	case d.ClickHouse != nil:
		c := d.ClickHouse
		return clickhouse.New(clickhouse.Options{
			URL: c.URL, Database: c.Database, User: c.User, Password: c.Password, HTTPClient: client,
		})
	}
	return nil, errors.New("dest: no destination")
}
