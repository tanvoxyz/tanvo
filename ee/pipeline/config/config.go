// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package config reads the pipeline's configuration: a JSON file listing
// the syncs, each copying one organization's export views to one
// destination. ${NAME} in the file is replaced by the environment
// variable NAME, so that secrets stay out of it.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Defaults and bounds.
const (
	DefaultInterval          = time.Hour
	MinInterval              = time.Minute
	DefaultBatchSize         = 10_000
	MaxBatchSize             = 100_000
	DefaultLag               = 5 * time.Minute
	DefaultReconcileInterval = 24 * time.Hour
)

// Config is the pipeline's configuration.
type Config struct {
	// Lag keeps the rows updated in the last Lag for the next run, so that
	// a transaction still open when a run starts, whose rows carry an
	// earlier updated_at, is not skipped. 5 minutes by default.
	Lag Duration `json:"lag"`
	// ReconcileInterval is how often each sync looks for rows that left a
	// view without a deletion record, such as deleted plans; 24 hours by
	// default.
	ReconcileInterval Duration `json:"reconcile_interval"`
	// Syncs are the syncs.
	Syncs []Sync `json:"syncs"`
}

// Sync copies one organization's views to one destination.
type Sync struct {
	// Name identifies the sync: its cursors are kept under it.
	Name string `json:"name"`
	// OrganizationID is the organization whose rows are copied.
	OrganizationID string `json:"organization_id"`
	// Interval is the time between the starts of two runs; 1 hour by
	// default.
	Interval Duration `json:"interval"`
	// Views are the tables to copy, by destination name without the
	// prefix (invoices, fees, …); all the views when empty. The deletion
	// records are always copied.
	Views []string `json:"views"`
	// TablePrefix is put before each destination table's name.
	TablePrefix string `json:"table_prefix"`
	// BatchSize is the number of rows read and written at once; 10 000 by
	// default.
	BatchSize int `json:"batch_size"`
	// Destination is where the rows go.
	Destination Destination `json:"destination"`
}

// Destination is one of the destinations; exactly one field is set.
type Destination struct {
	S3         *S3         `json:"s3,omitempty"`
	BigQuery   *BigQuery   `json:"bigquery,omitempty"`
	Snowflake  *Snowflake  `json:"snowflake,omitempty"`
	ClickHouse *ClickHouse `json:"clickhouse,omitempty"`
}

// Kind returns the destination's kind: s3, bigquery, snowflake or
// clickhouse, or "" when none or several are set.
func (d Destination) Kind() string {
	var kinds []string
	if d.S3 != nil {
		kinds = append(kinds, "s3")
	}
	if d.BigQuery != nil {
		kinds = append(kinds, "bigquery")
	}
	if d.Snowflake != nil {
		kinds = append(kinds, "snowflake")
	}
	if d.ClickHouse != nil {
		kinds = append(kinds, "clickhouse")
	}
	if len(kinds) != 1 {
		return ""
	}
	return kinds[0]
}

// Target names where the rows go, without secrets: a sync whose target
// changes starts over only when reset.
func (d Destination) Target() string {
	switch {
	case d.S3 != nil:
		return fmt.Sprintf("s3://%s/%s", d.S3.Bucket, strings.Trim(d.S3.Prefix, "/"))
	case d.BigQuery != nil:
		return fmt.Sprintf("bigquery:%s.%s", d.BigQuery.Project, d.BigQuery.Dataset)
	case d.Snowflake != nil:
		return fmt.Sprintf("snowflake:%s/%s.%s", strings.ToLower(d.Snowflake.Account), d.Snowflake.Database, d.Snowflake.Schema)
	case d.ClickHouse != nil:
		return fmt.Sprintf("clickhouse:%s/%s", d.ClickHouse.URL, d.ClickHouse.Database)
	}
	return ""
}

// S3 writes Parquet files to an S3 bucket or an S3-compatible store.
type S3 struct {
	Bucket string `json:"bucket"`
	// Prefix is put before each object key.
	Prefix string `json:"prefix"`
	Region string `json:"region"`
	// Endpoint is an S3-compatible endpoint, such as https://minio:9000;
	// AWS's regional endpoint when empty.
	Endpoint        string `json:"endpoint"`
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
	SessionToken    string `json:"session_token"`
	// PathStyle addresses the bucket in the path rather than the host.
	PathStyle bool `json:"path_style"`
}

// BigQuery loads the rows into a BigQuery dataset with load jobs.
type BigQuery struct {
	Project string `json:"project"`
	Dataset string `json:"dataset"`
	// Location is the dataset's location, such as EU or us-central1.
	Location string `json:"location"`
	// CredentialsFile is a service account key file; the application
	// default credentials when empty.
	CredentialsFile string `json:"credentials_file"`
	// Endpoint overrides https://bigquery.googleapis.com, for tests.
	Endpoint string `json:"endpoint"`
}

// Snowflake inserts the rows with the Snowflake SQL API, authenticated by
// key pair.
type Snowflake struct {
	// Account is the account identifier, such as myorg-myaccount.
	Account string `json:"account"`
	User    string `json:"user"`
	// PrivateKeyFile is the user's unencrypted PKCS #8 RSA key, in PEM.
	PrivateKeyFile string `json:"private_key_file"`
	Role           string `json:"role"`
	Warehouse      string `json:"warehouse"`
	Database       string `json:"database"`
	Schema         string `json:"schema"`
	// Endpoint overrides https://<account>.snowflakecomputing.com, for
	// tests.
	Endpoint string `json:"endpoint"`
}

// ClickHouse inserts the rows over ClickHouse's HTTP interface.
type ClickHouse struct {
	// URL is the HTTP interface, such as https://clickhouse:8443.
	URL      string `json:"url"`
	Database string `json:"database"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// Duration is a time.Duration written as in Go, such as "1h30m".
type Duration time.Duration

// UnmarshalJSON reads a duration string.
func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("a duration is a string such as \"1h\": %w", err)
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return err
	}
	*d = Duration(v)
	return nil
}

// MarshalJSON writes the duration string.
func (d Duration) MarshalJSON() ([]byte, error) { return json.Marshal(time.Duration(d).String()) }

// Load reads the configuration file at path.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	return Parse(b, os.LookupEnv)
}

var envRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// Parse reads a configuration, replacing ${NAME} with lookup(NAME), and
// checks it.
func Parse(b []byte, lookup func(string) (string, bool)) (*Config, error) {
	var missing []string
	b = envRef.ReplaceAllFunc(b, func(ref []byte) []byte {
		name := string(envRef.FindSubmatch(ref)[1])
		v, ok := lookup(name)
		if !ok {
			missing = append(missing, name)
			return nil
		}
		// The value goes inside a JSON string.
		quoted, _ := json.Marshal(v)
		return quoted[1 : len(quoted)-1]
	})
	if len(missing) > 0 {
		return nil, fmt.Errorf("config: environment variables not set: %s", strings.Join(missing, ", "))
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var c Config
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	if err := c.check(); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	return &c, nil
}

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// identifier matches the names the warehouses take unquoted.
var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// check fills in the defaults and checks c.
func (c *Config) check() error {
	if c.Lag == 0 {
		c.Lag = Duration(DefaultLag)
	}
	if c.Lag < 0 {
		return errors.New("lag: must not be negative")
	}
	if c.ReconcileInterval == 0 {
		c.ReconcileInterval = Duration(DefaultReconcileInterval)
	}
	if time.Duration(c.ReconcileInterval) < MinInterval {
		return fmt.Errorf("reconcile_interval: want at least %s", MinInterval)
	}
	if len(c.Syncs) == 0 {
		return errors.New("no syncs")
	}
	seen := map[string]bool{}
	var errs []error
	for i := range c.Syncs {
		s := &c.Syncs[i]
		if err := s.check(); err != nil {
			errs = append(errs, fmt.Errorf("syncs[%d] (%s): %w", i, s.Name, err))
			continue
		}
		if seen[s.Name] {
			errs = append(errs, fmt.Errorf("syncs[%d]: duplicate name %q", i, s.Name))
		}
		seen[s.Name] = true
	}
	return errors.Join(errs...)
}

func (s *Sync) check() error {
	if !namePattern.MatchString(s.Name) {
		return errors.New("name: want 1 to 63 lowercase letters, digits, - or _")
	}
	if _, err := uuid.Parse(s.OrganizationID); err != nil {
		return fmt.Errorf("organization_id: %w", err)
	}
	if s.Interval == 0 {
		s.Interval = Duration(DefaultInterval)
	}
	if time.Duration(s.Interval) < MinInterval {
		return fmt.Errorf("interval: want at least %s", MinInterval)
	}
	if s.BatchSize == 0 {
		s.BatchSize = DefaultBatchSize
	}
	if s.BatchSize < 1 || s.BatchSize > MaxBatchSize {
		return fmt.Errorf("batch_size: want 1 to %d", MaxBatchSize)
	}
	if s.TablePrefix != "" && !identifier.MatchString(s.TablePrefix) {
		return errors.New("table_prefix: want letters, digits and _")
	}
	for _, v := range s.Views {
		if !identifier.MatchString(v) {
			return fmt.Errorf("views: %q is not a table name", v)
		}
	}
	if slices.ContainsFunc(s.Views, func(v string) bool { return strings.HasPrefix(v, "exports_") }) {
		return errors.New("views: name the tables without the exports_ prefix")
	}
	return s.Destination.check()
}

func (d Destination) check() error {
	var missing []string
	need := func(field, v string) {
		if v == "" {
			missing = append(missing, field)
		}
	}
	switch d.Kind() {
	case "s3":
		need("bucket", d.S3.Bucket)
		need("region", d.S3.Region)
		need("access_key_id", d.S3.AccessKeyID)
		need("secret_access_key", d.S3.SecretAccessKey)
	case "bigquery":
		need("project", d.BigQuery.Project)
		need("dataset", d.BigQuery.Dataset)
		if d.BigQuery.Dataset != "" && !identifier.MatchString(d.BigQuery.Dataset) {
			return errors.New("destination.bigquery.dataset: want letters, digits and _")
		}
	case "snowflake":
		need("account", d.Snowflake.Account)
		need("user", d.Snowflake.User)
		need("private_key_file", d.Snowflake.PrivateKeyFile)
		need("warehouse", d.Snowflake.Warehouse)
		need("database", d.Snowflake.Database)
		need("schema", d.Snowflake.Schema)
		for _, id := range []string{d.Snowflake.Database, d.Snowflake.Schema, d.Snowflake.Warehouse, d.Snowflake.Role} {
			if id != "" && !identifier.MatchString(id) {
				return fmt.Errorf("destination.snowflake: %q is not an identifier", id)
			}
		}
	case "clickhouse":
		need("url", d.ClickHouse.URL)
		need("database", d.ClickHouse.Database)
		if d.ClickHouse.Database != "" && !identifier.MatchString(d.ClickHouse.Database) {
			return errors.New("destination.clickhouse.database: want letters, digits and _")
		}
	default:
		return errors.New("destination: set exactly one of s3, bigquery, snowflake and clickhouse")
	}
	if len(missing) > 0 {
		return fmt.Errorf("destination.%s: missing %s", d.Kind(), strings.Join(missing, ", "))
	}
	return nil
}
