// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package testenv gives the pipeline's tests a core database: the core
// migrations, a reader role granted like the pipeline's, which owns the
// pipeline schema, and seeds.
package testenv

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tanvoxyz/tanvo/ee/pipeline/internal/pgtest"
	"github.com/tanvoxyz/tanvo/ee/pipeline/store"
)

// Reader is the login role the pipeline connects as, subject to
// row-level security.
const Reader = "tanvo_pipeline_reader"

// Server is a PostgreSQL server with a template database of the core
// migrations.
type Server struct {
	pg       *pgtest.Server
	template string
	skip     string
}

// Start starts the server and builds the template. When no server is
// available, the returned server skips the tests that need it.
func Start(ctx context.Context) (*Server, error) {
	if testing.Short() {
		return &Server{skip: "-short"}, nil
	}
	pg, err := pgtest.Start(ctx)
	if errors.Is(err, pgtest.ErrUnavailable) {
		return &Server{skip: err.Error()}, nil
	}
	if err != nil {
		return nil, err
	}
	s := &Server{pg: pg}
	if err := s.setup(ctx); err != nil {
		_ = pg.Close(context.WithoutCancel(ctx))
		return nil, err
	}
	return s, nil
}

func (s *Server) setup(ctx context.Context) error {
	conn, err := s.pg.Connect(ctx, "")
	if err != nil {
		return err
	}
	_, err = conn.Exec(ctx, fmt.Sprintf(`DO $$ BEGIN
		IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '%[1]s') THEN
			CREATE ROLE %[1]s LOGIN PASSWORD '%[1]s' NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
		END IF;
	END $$`, Reader))
	_ = conn.Close(ctx)
	if err != nil {
		return fmt.Errorf("create role: %w", err)
	}
	if s.template, err = s.pg.CreateDatabase(ctx, ""); err != nil {
		return err
	}
	tconn, err := s.pg.Connect(ctx, s.template)
	if err != nil {
		return err
	}
	defer func() { _ = tconn.Close(ctx) }()
	if err := pgtest.ApplyCoreMigrations(ctx, tconn); err != nil {
		return err
	}
	// The core's grant-analytics grants the views and the columns they
	// read; the tests grant every table.
	if _, err := tconn.Exec(ctx, fmt.Sprintf(`GRANT USAGE ON SCHEMA public TO %[1]s;
		GRANT SELECT ON ALL TABLES IN SCHEMA public TO %[1]s;
		CREATE SCHEMA pipeline AUTHORIZATION %[1]s`, Reader)); err != nil {
		return fmt.Errorf("grant: %w", err)
	}
	return tconn.Close(ctx)
}

// Close stops the server.
func (s *Server) Close(ctx context.Context) error {
	if s.pg == nil {
		return nil
	}
	return s.pg.Close(ctx)
}

// Env is one test's database.
type Env struct {
	t   *testing.T
	ctx context.Context
	// Admin is a superuser pool; Reader the reader's, on which the
	// pipeline schema is migrated.
	Admin, Reader *pgxpool.Pool
}

// New creates t's database from the template and migrates the pipeline
// schema, or skips t when there is no server.
func (s *Server) New(t *testing.T) *Env {
	t.Helper()
	if s.pg == nil {
		t.Skipf("no PostgreSQL server: %s (set %s or start a Docker engine)", s.skip, pgtest.DSNEnv)
	}
	ctx := t.Context()
	db, err := s.pg.CreateDatabase(ctx, s.template)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.pg.DropDatabase(ctx, db); err != nil {
			t.Error(err)
		}
	})
	e := &Env{t: t, ctx: ctx}
	e.Admin = e.open(s.pg.DSN(db, "", ""))
	e.Reader = e.open(s.pg.DSN(db, Reader, Reader))
	if err := store.Migrate(ctx, e.Reader, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	return e
}

func (e *Env) open(dsn string) *pgxpool.Pool {
	e.t.Helper()
	pool, err := pgxpool.New(e.ctx, dsn)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(pool.Close)
	return pool
}

// Exec runs a statement as the superuser.
func (e *Env) Exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.Admin.Exec(e.ctx, sql, args...); err != nil {
		e.t.Fatalf("exec %.60q…: %v", sql, err)
	}
}

// Insert runs an INSERT … RETURNING id as the superuser and returns the id.
func (e *Env) Insert(sql string, args ...any) string {
	e.t.Helper()
	var id string
	if err := e.Admin.QueryRow(e.ctx, sql, args...).Scan(&id); err != nil {
		e.t.Fatalf("insert %.60q…: %v", sql, err)
	}
	return id
}

// Org adds an organization and returns its ID.
func (e *Env) Org() string {
	e.t.Helper()
	slug := pgtest.RandomName("org_")
	return e.Insert(`INSERT INTO organizations (id, name, slug, authentication_methods, audit_logs_retention_days,
		max_wallets_per_customer, document_number_prefix, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $1, '{}', 30, 5, 'ORG', now(), now()) RETURNING id::text`, slug)
}

// Plan adds an active plan of org updated at updated and returns its ID.
func (e *Env) Plan(org, code string, updated time.Time) string {
	e.t.Helper()
	return e.Insert(`INSERT INTO plans (organization_id, id, code, name, billing_interval, amount, currency, status,
		metadata, created_at, updated_at)
		VALUES ($1, gen_random_uuid(), $2, 'Plan ' || $2, 'monthly', 1999, 'USD', 'active', '[{"key": "tier", "value": "gold"}]', $3, $3)
		RETURNING id::text`, org, code, updated)
}

// Deletion adds the core's deletion record of the fee id of org, updated
// at updated, and returns its ID.
func (e *Env) Deletion(org, id string, updated time.Time) string {
	e.t.Helper()
	return e.Insert(`INSERT INTO record_deletions (organization_id, id, record_table, record_id, deleted_at, created_at, updated_at)
		VALUES ($1, gen_random_uuid(), 'fees', $2, $3, $3, $3) RETURNING id::text`, org, id, updated)
}
