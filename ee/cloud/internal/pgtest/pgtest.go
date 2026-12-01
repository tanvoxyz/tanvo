// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package pgtest gives the integration tests of the cloud layer a
// throw-away PostgreSQL 18 server: the server named by TANVO_TEST_POSTGRES_DSN
// (a superuser DSN), or else a postgres:18 container started through the
// docker CLI and removed by [Server.Close].
//
// A test package runs its tests with [Env.Run] from TestMain, which builds
// a template database once, and clones a database from it for each test
// with [Env.Pool].
package pgtest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DSNEnv names the environment variable holding the superuser DSN of an
// existing server to use instead of a container.
const DSNEnv = "TANVO_TEST_POSTGRES_DSN"

// Image is the container image started when [DSNEnv] is unset; the same
// as the core store's tests.
const Image = "postgres:18"

// ErrUnavailable reports that no server can be started: [DSNEnv] is unset
// and the docker CLI is missing or its engine unreachable.
var ErrUnavailable = errors.New("pgtest: no PostgreSQL server available")

// Server is a PostgreSQL server for tests.
type Server struct {
	adminDSN  string
	container string
	databases []string
}

// Start returns the server of [DSNEnv], or starts a container.
func Start(ctx context.Context) (*Server, error) {
	s := &Server{}
	if dsn := os.Getenv(DSNEnv); dsn != "" {
		s.adminDSN = dsn
	} else {
		if err := s.startContainer(ctx); err != nil {
			return nil, err
		}
	}
	if err := s.waitReady(ctx); err != nil {
		_ = s.Close(context.WithoutCancel(ctx))
		return nil, err
	}
	return s, nil
}

// startContainer starts a postgres container with durability turned off,
// its data on a tmpfs, and logical replication, which moves need.
func (s *Server) startContainer(ctx context.Context) error {
	if _, err := exec.LookPath("docker"); err != nil {
		return fmt.Errorf("%w: docker is not on PATH", ErrUnavailable)
	}
	if out, err := docker(ctx, "version", "--format", "{{.Server.Version}}"); err != nil {
		return fmt.Errorf("%w: docker engine unreachable: %w: %s", ErrUnavailable, err, out)
	}
	const password = "postgres"
	out, err := docker(ctx, "run", "-d", "--rm", "-P",
		"--label", "xyz.tanvo.test=cloud-pgtest",
		"--tmpfs", "/var/lib/postgresql:rw",
		"-e", "POSTGRES_PASSWORD="+password, "-e", "POSTGRES_INITDB_ARGS=--no-sync",
		Image, "postgres",
		"-c", "fsync=off", "-c", "synchronous_commit=off", "-c", "full_page_writes=off",
		"-c", "max_connections=300", "-c", "wal_level=logical")
	if err != nil {
		return fmt.Errorf("pgtest: docker run %s: %w: %s", Image, err, out)
	}
	s.container = strings.TrimSpace(out)
	out, err = docker(ctx, "port", s.container, "5432/tcp")
	if err != nil {
		return fmt.Errorf("pgtest: docker port: %w: %s", err, out)
	}
	addr, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	host, port, ok := strings.Cut(strings.TrimSpace(addr), ":")
	if !ok {
		return fmt.Errorf("pgtest: docker port: unexpected output %q", out)
	}
	if host == "0.0.0.0" || host == "" {
		host = "127.0.0.1"
	}
	s.adminDSN = fmt.Sprintf("postgres://postgres:%s@%s:%s/postgres?sslmode=disable", password, host, port)
	return nil
}

func docker(ctx context.Context, args ...string) (string, error) {
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.String(), err
}

// waitReady waits until a connection succeeds.
func (s *Server) waitReady(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var last error
	for {
		conn, err := pgx.Connect(ctx, s.adminDSN)
		if err == nil {
			err = conn.Ping(ctx)
			_ = conn.Close(ctx)
			if err == nil {
				return nil
			}
		}
		last = err
		select {
		case <-ctx.Done():
			return fmt.Errorf("pgtest: waiting for postgres: %w (last error: %w)", ctx.Err(), last)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// Close removes the container, or drops the databases created on the
// server of [DSNEnv].
func (s *Server) Close(ctx context.Context) error {
	if s.container != "" {
		if out, err := docker(ctx, "rm", "-f", s.container); err != nil {
			return fmt.Errorf("pgtest: docker rm: %w: %s", err, out)
		}
		return nil
	}
	var errs []error
	for _, db := range slices.Backward(s.databases) {
		errs = append(errs, s.DropDatabase(ctx, db))
	}
	return errors.Join(errs...)
}

// Connect connects to database db (the server's default when empty) as
// the superuser.
func (s *Server) Connect(ctx context.Context, db string) (*pgx.Conn, error) {
	conn, err := pgx.Connect(ctx, s.DSN(db, "", ""))
	if err != nil {
		return nil, fmt.Errorf("pgtest: connect to %q: %w", db, err)
	}
	return conn, nil
}

// DSN returns the DSN of database db (the server's default when empty),
// authenticating as user with password when user is set and as the
// superuser otherwise.
func (s *Server) DSN(db, user, password string) string {
	if strings.HasPrefix(s.adminDSN, "postgres://") || strings.HasPrefix(s.adminDSN, "postgresql://") {
		u, err := url.Parse(s.adminDSN)
		if err != nil {
			return s.adminDSN
		}
		if db != "" {
			u.Path = "/" + db
		}
		if user != "" {
			u.User = url.UserPassword(user, password)
		}
		return u.String()
	}
	dsn := s.adminDSN
	if db != "" {
		dsn += " dbname=" + db
	}
	if user != "" {
		dsn += " user=" + user + " password=" + password
	}
	return dsn
}

// LocalConninfo returns the conninfo by which the server reaches its own
// database db, as a move's subscription does: inside the container when
// there is one, else the DSN of db.
func (s *Server) LocalConninfo(db string) string {
	if s.container != "" {
		return "host=localhost port=5432 user=postgres password=postgres dbname=" + db
	}
	return s.DSN(db, "", "")
}

// CreateDatabase creates a database, a clone of template unless it is
// empty, and returns its name. [Server.Close] drops the databases left.
func (s *Server) CreateDatabase(ctx context.Context, template string) (string, error) {
	name := RandomName("test_")
	conn, err := s.Connect(ctx, "")
	if err != nil {
		return "", err
	}
	defer func() { _ = conn.Close(ctx) }()
	sql := "CREATE DATABASE " + name
	if template != "" {
		sql += " TEMPLATE " + template
	}
	if _, err := conn.Exec(ctx, sql); err != nil {
		return "", fmt.Errorf("pgtest: create database: %w", err)
	}
	s.databases = append(s.databases, name)
	return name, nil
}

// DropDatabase drops database name.
func (s *Server) DropDatabase(ctx context.Context, name string) error {
	conn, err := s.Connect(ctx, "")
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
		return fmt.Errorf("pgtest: drop database %s: %w", name, err)
	}
	s.databases = slices.DeleteFunc(s.databases, func(d string) bool { return d == name })
	return nil
}

// RandomName returns prefix followed by random hex digits, a valid
// unquoted identifier when prefix is one.
func RandomName(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

// Env is the server and template database of a test package.
type Env struct {
	server   *Server
	template string
	skip     string
}

// Run starts a server, builds the template database with prepare, runs
// the package's tests and returns their exit code. Without a server the
// tests that call [Env.Pool] skip.
func (e *Env) Run(m *testing.M, prepare func(ctx context.Context, pool *pgxpool.Pool) error) int {
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	err := e.setup(ctx, prepare)
	cancel()
	if err != nil && !errors.Is(err, ErrUnavailable) {
		fmt.Fprintf(os.Stderr, "pgtest: %v\n", err)
		e.close()
		return 1
	}
	if err != nil {
		e.skip = err.Error()
	}
	code := m.Run()
	e.close()
	return code
}

func (e *Env) setup(ctx context.Context, prepare func(ctx context.Context, pool *pgxpool.Pool) error) error {
	if testing.Short() {
		return fmt.Errorf("%w: -short", ErrUnavailable)
	}
	s, err := Start(ctx)
	if err != nil {
		return err
	}
	e.server = s
	if e.template, err = s.CreateDatabase(ctx, ""); err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, s.DSN(e.template, "", ""))
	if err != nil {
		return fmt.Errorf("pgtest: %w", err)
	}
	// A template has no connections when it is cloned.
	defer pool.Close()
	if err := prepare(ctx, pool); err != nil {
		return fmt.Errorf("pgtest: prepare: %w", err)
	}
	return nil
}

func (e *Env) close() {
	if e.server == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := e.server.Close(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "pgtest: %v\n", err)
	}
}

// Pool creates a database for t from the template and returns a pool on
// it; both are removed when t ends. It skips t without a server.
func (e *Env) Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	if e.server == nil {
		t.Skipf("no PostgreSQL server: %s (set %s or start a Docker engine)", e.skip, DSNEnv)
	}
	db, err := e.server.CreateDatabase(t.Context(), e.template)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(t.Context(), e.server.DSN(db, "", ""))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := e.server.DropDatabase(ctx, db); err != nil {
			t.Error(err)
		}
	})
	return pool
}
