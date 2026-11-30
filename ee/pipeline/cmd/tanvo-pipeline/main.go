// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Command tanvo-pipeline copies the core's export views to data
// warehouses (architecture §14.4).
//
//	tanvo-pipeline serve                       migrate, then run each sync on its interval
//	tanvo-pipeline migrate                     apply the pipeline migrations
//	tanvo-pipeline sync -name S                run the sync S once
//	tanvo-pipeline reset -sync S [-view V]...  copy the sync's tables (or the tables V) again from the start
//
// It reads its configuration from the environment:
//
//	TANVO_PIPELINE_DATABASE_URL  the core database, as the pipeline's role (required)
//	TANVO_PIPELINE_CONFIG        the syncs' JSON configuration file (serve, sync)
//	TANVO_LICENSE_KEY            the license key (serve, sync)
//	TANVO_PIPELINE_LISTEN        the health check's listen address, :8093 by default (serve)
//	TANVO_LOG_LEVEL              debug, info (default), warn or error
//
// Telemetry is configured by the standard OTEL_* variables.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/tanvoxyz/tanvo/ee/license"
	"github.com/tanvoxyz/tanvo/ee/pipeline/config"
	"github.com/tanvoxyz/tanvo/ee/pipeline/dest"
	"github.com/tanvoxyz/tanvo/ee/pipeline/store"
	"github.com/tanvoxyz/tanvo/ee/pipeline/syncer"
	"github.com/tanvoxyz/tanvo/ee/pipeline/table"
)

const usage = `usage: tanvo-pipeline <command> [flags]

commands:
  serve                       apply the migrations, then run each sync on its interval
  migrate                     apply the pipeline migrations
  sync -name S                run the sync S once
  reset -sync S [-view V]...  copy the sync's tables (or the tables V) again from the start
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "tanvo-pipeline:", err)
		os.Exit(1)
	}
}

// views is a repeated -view flag.
type views []string

func (v *views) String() string { return strings.Join(*v, ",") }

func (v *views) Set(s string) error {
	*v = append(*v, s)
	return nil
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return errors.New("missing command")
	}
	var level slog.Level
	if v := os.Getenv("TANVO_LOG_LEVEL"); v != "" {
		if err := level.UnmarshalText([]byte(v)); err != nil {
			return fmt.Errorf("TANVO_LOG_LEVEL: %w", err)
		}
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	var name, syncName string
	var resetViews views
	switch args[0] {
	case "serve", "migrate":
	case "sync":
		fs.StringVar(&name, "name", "", "the sync to run")
	case "reset":
		fs.StringVar(&syncName, "sync", "", "the sync to reset")
		fs.Var(&resetViews, "view", "a table to reset, such as invoices; every table when none")
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	default:
		fmt.Fprint(os.Stderr, usage)
		return fmt.Errorf("unknown command %q", args[0])
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("%s: unexpected arguments %q", args[0], fs.Args())
	}
	tel, err := setupTelemetry(ctx, level)
	if err != nil {
		return err
	}
	defer func() {
		if err := tel.shutdown(context.WithoutCancel(ctx)); err != nil {
			tel.log.Warn("telemetry shutdown", "error", err)
		}
	}()
	pool, err := connect(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := store.Migrate(ctx, pool, tel.log); err != nil {
		return err
	}
	st := store.New(pool, store.Options{})
	switch args[0] {
	case "migrate":
		return nil
	case "reset":
		return reset(ctx, tel.log, st, syncName, resetViews)
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if args[0] == "sync" {
		i := slices.IndexFunc(cfg.Syncs, func(s config.Sync) bool { return s.Name == name })
		if i < 0 {
			return fmt.Errorf("sync: no sync named %q in %s", name, os.Getenv("TANVO_PIPELINE_CONFIG"))
		}
		cfg.Syncs = cfg.Syncs[i : i+1]
	}
	checker := license.NewChecker(license.NewVerifier(license.TrustedKeys(), nil), os.Getenv(license.EnvKey), license.ServicePipeline, tel.log)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := checker.Start(ctx); err != nil {
		return fmt.Errorf("license: %w", err)
	}
	client := &http.Client{
		// A load of a full batch to a warehouse takes minutes at most.
		Timeout: 15 * time.Minute,
		Transport: otelhttp.NewTransport(http.DefaultTransport,
			otelhttp.WithTracerProvider(tel.tracer), otelhttp.WithMeterProvider(tel.meter), otelhttp.WithPropagators(tel.propagator)),
	}
	s, err := syncer.New(syncer.Options{
		Store: st,
		Open: func(ctx context.Context, d config.Destination) (dest.Destination, error) {
			return dest.Open(ctx, d, client)
		},
		Lag:               time.Duration(cfg.Lag),
		ReconcileInterval: time.Duration(cfg.ReconcileInterval),
		Gate:              checker.Err,
		Log:               tel.log,
		TracerProvider:    tel.tracer,
		MeterProvider:     tel.meter,
	})
	if err != nil {
		return err
	}
	if args[0] == "sync" {
		res, err := s.Run(ctx, cfg.Syncs[0])
		if err != nil {
			return err
		}
		for view, n := range res.Rows {
			fmt.Printf("%s\t%d rows\n", view, n)
		}
		if res.Reconciled {
			fmt.Printf("reconciled\t%d deletions\n", res.Deleted)
		}
		return nil
	}
	return serve(ctx, tel.log, s, cfg, checker)
}

// connect opens the pool of TANVO_PIPELINE_DATABASE_URL.
func connect(ctx context.Context) (*pgxpool.Pool, error) {
	const env = "TANVO_PIPELINE_DATABASE_URL"
	url := os.Getenv(env)
	if url == "" {
		return nil, fmt.Errorf("%s is required: the core database, as the pipeline's role", env)
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", env, err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("%s: %w", env, err)
	}
	return pool, nil
}

// loadConfig reads TANVO_PIPELINE_CONFIG.
func loadConfig() (*config.Config, error) {
	const env = "TANVO_PIPELINE_CONFIG"
	path := os.Getenv(env)
	if path == "" {
		return nil, fmt.Errorf("%s is required: the syncs' configuration file", env)
	}
	cfg, err := config.Load(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", env, err)
	}
	return cfg, nil
}

func reset(ctx context.Context, log *slog.Logger, st *store.Store, name string, vs views) error {
	if name == "" {
		return errors.New("reset: -sync is required")
	}
	names := make([]string, len(vs))
	for i, v := range vs {
		names[i] = table.ViewPrefix + strings.TrimPrefix(v, table.ViewPrefix)
	}
	ok, err := st.Reset(ctx, name, names)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("reset: the sync %q has nothing to reset", name)
	}
	log.InfoContext(ctx, "sync reset: its next run copies everything again", "sync", name, "views", []string(vs))
	return nil
}

func serve(ctx context.Context, log *slog.Logger, s *syncer.Syncer, cfg *config.Config, checker *license.Checker) error {
	listen := os.Getenv("TANVO_PIPELINE_LISTEN")
	if listen == "" {
		listen = ":8093"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		if err := checker.Err(); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok\n"))
	})
	srv := &http.Server{Addr: listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() {
		log.InfoContext(ctx, "serving the pipeline", "address", listen, "syncs", len(cfg.Syncs), "version", version())
		errc <- srv.ListenAndServe()
	}()
	done := make(chan struct{})
	go func() {
		s.Serve(ctx, cfg.Syncs)
		close(done)
	}()
	select {
	case err := <-errc:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	// Runs in progress stop at their next request; their cursors stay
	// where the last write left them.
	<-done
	if err := srv.Shutdown(shutdown); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

// version returns the module's version, or "devel".
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "devel"
}
