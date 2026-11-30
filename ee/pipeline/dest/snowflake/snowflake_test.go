// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package snowflake_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/ee/pipeline/dest/snowflake"
	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

type request struct {
	Statement string                        `json:"statement"`
	Bindings  map[string]map[string]*string `json:"bindings"`
	Warehouse string                        `json:"warehouse"`
	Role      string                        `json:"role"`
}

// fake is a SQL API that answers each statement after one poll, failing
// statements containing fail.
type fake struct {
	t    *testing.T
	key  *rsa.PublicKey
	fail string

	mu    sync.Mutex
	stmts []request
	polls int
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.verify(r); err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": "390144", "message": err.Error()})
		return
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/v2/statements":
		var req request
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.stmts = append(f.stmts, req)
		if f.fail != "" && strings.Contains(req.Statement, f.fail) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": "002003", "sqlState": "42S02", "message": "SQL compilation error"})
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]string{"statementHandle": "h1", "statementStatusUrl": "/api/v2/statements/h1"})
	case r.Method == http.MethodGet && r.URL.Path == "/api/v2/statements/h1":
		f.polls++
		_ = json.NewEncoder(w).Encode(map[string]string{"code": "090001", "statementHandle": "h1"})
	default:
		http.NotFound(w, r)
	}
}

// verify checks the request's key-pair token.
func (f *fake) verify(r *http.Request) error {
	if r.Header.Get("X-Snowflake-Authorization-Token-Type") != "KEYPAIR_JWT" {
		return errNotAuthorized
	}
	parts := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
	if len(parts) != 3 {
		return errNotAuthorized
	}
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(f.key, crypto.SHA256, digest[:], sig); err != nil {
		return err
	}
	b, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var claims struct{ Iss, Sub string }
	_ = json.Unmarshal(b, &claims)
	der, _ := x509.MarshalPKIXPublicKey(f.key)
	sum := sha256.Sum256(der)
	if want := "MYORG-ACCT.LOADER.SHA256:" + base64.StdEncoding.EncodeToString(sum[:]); claims.Iss != want {
		f.t.Errorf("iss = %s, want %s", claims.Iss, want)
	}
	if claims.Sub != "MYORG-ACCT.LOADER" {
		f.t.Errorf("sub = %s, want MYORG-ACCT.LOADER", claims.Sub)
	}
	return nil
}

type authError string

func (e authError) Error() string { return string(e) }

const errNotAuthorized = authError("not authorized")

var fees = table.Table{View: "exports_fees", Name: "fees", Columns: []table.Column{
	{Name: "id", Type: table.String},
	{Name: "amount", Type: table.Decimal},
	{Name: "taxes", Type: table.JSON},
	{Name: "updated_at", Type: table.Timestamp},
}}

func newDest(t *testing.T, fail string) (*snowflake.Destination, *fake) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{t: t, key: &key.PublicKey, fail: fail}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	d, err := snowflake.New(snowflake.Options{
		Account: "myorg-acct", User: "loader", PrivateKey: key, Role: "loader_role", Warehouse: "wh",
		Database: "analytics", Schema: "billing", Endpoint: srv.URL, PollInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	return d, f
}

func TestPrepare(t *testing.T) {
	d, f := newDest(t, "")
	if err := d.Prepare(t.Context(), fees); err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	cols := `"ID" VARCHAR, "AMOUNT" NUMBER(38, 15), "TAXES" VARIANT, "UPDATED_AT" TIMESTAMP_TZ(6)`
	want := []string{
		`CREATE TABLE IF NOT EXISTS "ANALYTICS"."BILLING"."FEES" (` + cols + `)`,
		`ALTER TABLE "ANALYTICS"."BILLING"."FEES" ADD COLUMN IF NOT EXISTS ` + cols,
	}
	if len(f.stmts) != len(want) {
		t.Fatalf("statements = %d, want %d", len(f.stmts), len(want))
	}
	for i, w := range want {
		if got := f.stmts[i].Statement; got != w {
			t.Errorf("statement %d = %s, want %s", i, got, w)
		}
	}
	if f.polls != 2 {
		t.Errorf("polls = %d, want 2", f.polls)
	}
	if f.stmts[0].Warehouse != "WH" || f.stmts[0].Role != "LOADER_ROLE" {
		t.Errorf("warehouse, role = %s, %s, want WH, LOADER_ROLE", f.stmts[0].Warehouse, f.stmts[0].Role)
	}
}

func TestWrite(t *testing.T) {
	d, f := newDest(t, "")
	at := time.Date(2026, 11, 30, 12, 0, 0, 5000, time.UTC)
	err := d.Write(t.Context(), fees, []table.Row{
		{"fee_1", "12.5", `{"a": 1}`, at},
		{"fee_2", nil, nil, at},
	})
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if len(f.stmts) != 1 {
		t.Fatalf("statements = %d, want 1", len(f.stmts))
	}
	want := `INSERT INTO "ANALYTICS"."BILLING"."FEES" ("ID", "AMOUNT", "TAXES", "UPDATED_AT") ` +
		`SELECT column1, column2, PARSE_JSON(column3), TO_TIMESTAMP_TZ(column4, 'YYYY-MM-DD HH24:MI:SS.FF6 TZH:TZM') ` +
		`FROM VALUES (?, ?, ?, ?), (?, ?, ?, ?)`
	if got := f.stmts[0].Statement; got != want {
		t.Errorf("statement = %s, want %s", got, want)
	}
	got := map[string]string{}
	for k, b := range f.stmts[0].Bindings {
		if v := b["value"]; v != nil {
			got[k] = *v
		} else {
			got[k] = "NULL"
		}
	}
	wantB := map[string]string{
		"1": "fee_1", "2": "12.5", "3": `{"a": 1}`, "4": "2026-11-30 12:00:00.000005 +00:00",
		"5": "fee_2", "6": "NULL", "7": "NULL", "8": "2026-11-30 12:00:00.000005 +00:00",
	}
	for k, w := range wantB {
		if got[k] != w {
			t.Errorf("binding %s = %s, want %s", k, got[k], w)
		}
	}
}

func TestWriteErrors(t *testing.T) {
	tests := []struct {
		name, fail, want string
		row              table.Row
	}{
		{"statement failed", "INSERT", "SQL compilation error (code 002003, SQL state 42S02)", table.Row{"f", nil, nil, time.Now()}},
		{"decimal too precise", "", "fees.amount", table.Row{"f", "0.1234567890123456", nil, time.Now()}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, _ := newDest(t, tt.fail)
			err := d.Write(t.Context(), fees, []table.Row{tt.row})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Write() error = %v, want one containing %q", err, tt.want)
			}
		})
	}
}

func TestReadPrivateKey(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	dir := t.TempDir()
	tests := []struct {
		name, pem string
		ok        bool
	}{
		{"pkcs8", string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), true},
		{"pkcs1", string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})), true},
		{"encrypted", string(pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: der})), false},
		{"not PEM", "hello", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := filepath.Join(dir, tt.name+".pem")
			if err := os.WriteFile(file, []byte(tt.pem), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := snowflake.ReadPrivateKey(file)
			if (err == nil) != tt.ok {
				t.Fatalf("ReadPrivateKey() error = %v, want ok = %v", err, tt.ok)
			}
			if tt.ok && !got.Equal(key) {
				t.Error("ReadPrivateKey() = another key")
			}
		})
	}
}
