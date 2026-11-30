// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package snowflake writes tables to Snowflake with its SQL API,
// authenticated by key pair.
//
// Tables and columns are quoted upper-case identifiers, which queries
// name unquoted. Each write inserts its rows with bound values, in
// statements of at most 16 384 rows. Tables are change logs: a row is
// inserted again each time it changes, so a query keeps the copy with the
// latest UPDATED_AT for each ID (QUALIFY ROW_NUMBER() OVER (PARTITION BY
// ID ORDER BY UPDATED_AT DESC) = 1), and leaves out the IDs of the
// RECORD_DELETIONS table. Decimals are NUMBER(38, 15), timestamps
// TIMESTAMP_TZ in UTC, and JSON and arrays VARIANT.
package snowflake

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

// The decimal type's precision and scale.
const (
	DecimalPrecision = 38
	DecimalScale     = 15
)

// maxBindings bounds the values bound in one statement; maxRows the rows
// of one VALUES clause.
const (
	maxBindings = 50_000
	maxRows     = 16_384
)

// Options configure a [Destination].
type Options struct {
	// Account is the account identifier, such as myorg-myaccount.
	Account string
	User    string
	// PrivateKey is the user's RSA key.
	PrivateKey *rsa.PrivateKey
	Role       string
	Warehouse  string
	Database   string
	Schema     string
	// Endpoint is https://<account>.snowflakecomputing.com when empty.
	Endpoint string
	// HTTPClient sends the requests; http.DefaultClient when nil.
	HTTPClient *http.Client
	// Now is the clock of the tokens; time.Now when nil.
	Now func() time.Time
	// PollInterval is the wait between two looks at a running statement;
	// one second when zero.
	PollInterval time.Duration
}

// ReadPrivateKey reads an unencrypted PKCS #8 (or PKCS #1) RSA key in PEM.
func ReadPrivateKey(file string) (*rsa.PrivateKey, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("snowflake: private key: %w", err)
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return nil, errors.New("snowflake: private key: no PEM block")
	}
	if block.Type == "ENCRYPTED PRIVATE KEY" {
		return nil, errors.New("snowflake: private key: encrypted keys are not supported; decrypt it with openssl pkcs8")
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("snowflake: private key: %w", err)
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("snowflake: private key: not an RSA key")
	}
	return rk, nil
}

// Destination writes to one schema.
type Destination struct {
	o           Options
	fingerprint string

	mu      sync.Mutex
	token   string
	expires time.Time
}

// New returns the destination of o.
func New(o Options) (*Destination, error) {
	if o.Account == "" || o.User == "" || o.PrivateKey == nil || o.Database == "" || o.Schema == "" || o.Warehouse == "" {
		return nil, errors.New("snowflake: the account, user, key, warehouse, database and schema are required")
	}
	if o.Endpoint == "" {
		o.Endpoint = "https://" + strings.ToLower(o.Account) + ".snowflakecomputing.com"
	}
	o.Endpoint = strings.TrimSuffix(o.Endpoint, "/")
	if o.HTTPClient == nil {
		o.HTTPClient = http.DefaultClient
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.PollInterval == 0 {
		o.PollInterval = time.Second
	}
	der, err := x509.MarshalPKIXPublicKey(&o.PrivateKey.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("snowflake: public key: %w", err)
	}
	sum := sha256.Sum256(der)
	return &Destination{o: o, fingerprint: "SHA256:" + base64.StdEncoding.EncodeToString(sum[:])}, nil
}

// quote quotes an identifier in upper case.
func quote(name string) string {
	return `"` + strings.ReplaceAll(strings.ToUpper(name), `"`, `""`) + `"`
}

func (d *Destination) tableName(t table.Table) string {
	return quote(d.o.Database) + "." + quote(d.o.Schema) + "." + quote(t.Name)
}

// columnType returns the Snowflake type of a logical type.
func columnType(t table.Type) string {
	switch t {
	case table.Int64:
		return "NUMBER(38, 0)"
	case table.Float64:
		return "FLOAT"
	case table.Bool:
		return "BOOLEAN"
	case table.Decimal:
		return fmt.Sprintf("NUMBER(%d, %d)", DecimalPrecision, DecimalScale)
	case table.Timestamp:
		return "TIMESTAMP_TZ(6)"
	case table.Date:
		return "DATE"
	case table.JSON:
		return "VARIANT"
	}
	return "VARCHAR"
}

// Prepare creates t's table when missing and adds the columns it lacks.
func (d *Destination) Prepare(ctx context.Context, t table.Table) error {
	cols := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		cols[i] = quote(c.Name) + " " + columnType(c.Type)
	}
	name := d.tableName(t)
	if err := d.exec(ctx, "CREATE TABLE IF NOT EXISTS "+name+" ("+strings.Join(cols, ", ")+")", nil); err != nil {
		return fmt.Errorf("snowflake: create %s: %w", t.Name, err)
	}
	if err := d.exec(ctx, "ALTER TABLE "+name+" ADD COLUMN IF NOT EXISTS "+strings.Join(cols, ", "), nil); err != nil {
		return fmt.Errorf("snowflake: add columns to %s: %w", t.Name, err)
	}
	return nil
}

// binding is a bound value.
type binding struct {
	Type  string  `json:"type"`
	Value *string `json:"value"`
}

// Write inserts rows into t's table.
func (d *Destination) Write(ctx context.Context, t table.Table, rows []table.Row) error {
	per := max(1, min(maxRows, maxBindings/len(t.Columns)))
	for start := 0; start < len(rows); start += per {
		chunk := rows[start:min(start+per, len(rows))]
		stmt, bindings, err := insert(d.tableName(t), t, chunk)
		if err != nil {
			return fmt.Errorf("snowflake: %w", err)
		}
		if err := d.exec(ctx, stmt, bindings); err != nil {
			return fmt.Errorf("snowflake: insert into %s: %w", t.Name, err)
		}
	}
	return nil
}

// insert returns the statement inserting rows and its bindings.
func insert(name string, t table.Table, rows []table.Row) (string, map[string]binding, error) {
	cols := make([]string, len(t.Columns))
	exprs := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		cols[i] = quote(c.Name)
		col := "column" + strconv.Itoa(i+1)
		switch c.Type {
		case table.JSON:
			exprs[i] = "PARSE_JSON(" + col + ")"
		case table.Timestamp:
			exprs[i] = "TO_TIMESTAMP_TZ(" + col + ", 'YYYY-MM-DD HH24:MI:SS.FF6 TZH:TZM')"
		default:
			exprs[i] = col
		}
	}
	placeholders := "(" + strings.TrimSuffix(strings.Repeat("?, ", len(t.Columns)), ", ") + ")"
	values := make([]string, len(rows))
	bindings := make(map[string]binding, len(rows)*len(t.Columns))
	n := 0
	for r, row := range rows {
		values[r] = placeholders
		for i, c := range t.Columns {
			n++
			b := binding{Type: "TEXT"}
			if v := row[i]; v != nil {
				var s string
				switch v := v.(type) {
				case string:
					s = v
					if c.Type == table.Decimal {
						if err := table.FitsDecimal(s, DecimalPrecision, DecimalScale); err != nil {
							return "", nil, fmt.Errorf("%s.%s: %w", t.Name, c.Name, err)
						}
					}
				case int64:
					s = strconv.FormatInt(v, 10)
				case float64:
					s = strconv.FormatFloat(v, 'g', -1, 64)
				case bool:
					s = strconv.FormatBool(v)
				case time.Time:
					s = v.UTC().Format("2006-01-02 15:04:05.000000") + " +00:00"
				}
				b.Value = &s
			}
			bindings[strconv.Itoa(n)] = b
		}
	}
	stmt := fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM VALUES %s", name, strings.Join(cols, ", "),
		strings.Join(exprs, ", "), strings.Join(values, ", "))
	return stmt, bindings, nil
}

// statusResponse is the part of a statement's response the destination
// reads.
type statusResponse struct {
	Code               string `json:"code"`
	Message            string `json:"message"`
	SQLState           string `json:"sqlState"`
	StatementHandle    string `json:"statementHandle"`
	StatementStatusURL string `json:"statementStatusUrl"`
}

// exec runs one statement and waits for it.
func (d *Destination) exec(ctx context.Context, stmt string, bindings map[string]binding) error {
	body := map[string]any{
		"statement": stmt,
		"timeout":   3600,
		"database":  strings.ToUpper(d.o.Database),
		"schema":    strings.ToUpper(d.o.Schema),
		"warehouse": strings.ToUpper(d.o.Warehouse),
		"parameters": map[string]string{
			"TIMEZONE": "UTC",
		},
	}
	if d.o.Role != "" {
		body["role"] = strings.ToUpper(d.o.Role)
	}
	if len(bindings) > 0 {
		body["bindings"] = bindings
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	u := d.o.Endpoint + "/api/v2/statements?requestId=" + url.QueryEscape(uuid.NewString())
	status, res, err := d.do(ctx, http.MethodPost, u, b)
	for err == nil && status == http.StatusAccepted {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d.o.PollInterval):
		}
		path := res.StatementStatusURL
		if path == "" {
			path = "/api/v2/statements/" + url.PathEscape(res.StatementHandle)
		}
		status, res, err = d.do(ctx, http.MethodGet, d.o.Endpoint+path, nil)
	}
	return err
}

// do sends a request and decodes its response; an error response is the
// error.
func (d *Destination) do(ctx context.Context, method, u string, body []byte) (int, statusResponse, error) {
	var res statusResponse
	token, err := d.jwt()
	if err != nil {
		return 0, res, err
	}
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, r)
	if err != nil {
		return 0, res, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Snowflake-Authorization-Token-Type", "KEYPAIR_JWT")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "tanvo-pipeline/1.0")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := d.o.HTTPClient.Do(req)
	if err != nil {
		return 0, res, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return resp.StatusCode, res, err
	}
	_ = json.Unmarshal(b, &res)
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusAccepted {
		return resp.StatusCode, res, nil
	}
	if res.Message != "" {
		return resp.StatusCode, res, fmt.Errorf("%s (code %s, SQL state %s)", res.Message, res.Code, res.SQLState)
	}
	return resp.StatusCode, res, errors.New(resp.Status)
}

// accountName returns the account part of the JWT's issuer: the account
// identifier in upper case, without a region or cloud suffix.
func (d *Destination) accountName() string {
	a, _, _ := strings.Cut(d.o.Account, ".")
	return strings.ToUpper(a)
}

// jwt returns a key-pair token, renewed 10 minutes before it expires.
func (d *Destination) jwt() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.o.Now()
	if d.token != "" && now.Before(d.expires.Add(-10*time.Minute)) {
		return d.token, nil
	}
	user := d.accountName() + "." + strings.ToUpper(d.o.User)
	exp := now.Add(time.Hour)
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims, err := json.Marshal(map[string]any{"iss": user + "." + d.fingerprint, "sub": user, "iat": now.Unix(), "exp": exp.Unix()})
	if err != nil {
		return "", err
	}
	signing := header + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, d.o.PrivateKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("snowflake: sign token: %w", err)
	}
	d.token, d.expires = signing+"."+base64.RawURLEncoding.EncodeToString(sig), exp
	return d.token, nil
}
