// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Command tanvo-cloud runs Tanvo Cloud's control plane (cloud §5): the
// organization directory and its change feed, the global claims, and the
// creation of organizations in the cells of their regions; and its
// regional router (cloud §5.4).
//
//	tanvo-cloud serve                    migrate, then serve the control plane
//	tanvo-cloud router                   serve a region's router
//	tanvo-cloud migrate                  apply the directory's migrations
//	tanvo-cloud registry validate [DIR]  check the region and cell registries
//	tanvo-cloud public-key               print the cell admin key's public key, for the cells
//	tanvo-cloud move <org> <cell>        move an organization to another cell of its region
//	tanvo-cloud move resume              settle the moves an earlier run left running
//	tanvo-cloud bill                     sync the subscriptions and meter the cells' usage once
//
// It reads its configuration from the environment:
//
//	TANVO_CLOUD_DATABASE_URL              the directory's database (serve, migrate, move)
//	TANVO_CLOUD_REGISTRY                  the registries' directory, holding regions/ and cells/ (serve, registry, move)
//	TANVO_CLOUD_CALLERS                   the internal callers, comma-separated <role>:<name>:<token> (serve)
//	TANVO_CLOUD_ACCESS_TOKEN_PUBLIC_KEYS  identity's access token keys, comma-separated <key id>:<public key> (serve)
//	TANVO_CLOUD_IDENTITY_URL              identity's internal API URL, for members' profiles (serve)
//	TANVO_CLOUD_CELL_ADMIN_KEY            the key signing cell admin tokens, <key id>:<seed> (serve, public-key, move)
//	TANVO_CLOUD_LISTEN                    the listen address, :8094 by default (serve)
//	TANVO_CLOUD_MOVE_CONFIGS              the directory of the cells' tanvo configurations, <cell id>.toml (move)
//	TANVO_CLOUD_TANVO                     the tanvo executable that moves the data, tanvo on PATH by default (move)
//	TANVO_CLOUD_BILLING_URL               the billing organization's API URL; unset, serve bills nothing (serve, bill)
//	TANVO_CLOUD_BILLING_API_KEY           the billing organization's API key (serve, bill)
//	TANVO_CLOUD_BILLING_PLAN              the plan code of new subscriptions (serve, bill)
//	TANVO_CLOUD_BILLING_INTERVAL          how often serve syncs and meters, 1m by default (serve)
//	TANVO_CLOUD_METER_WINDOW              the metering window, 1h by default (serve, bill)
//	TANVO_CLOUD_METER_LAG                 how long after a window ends it is metered, 10m by default (serve, bill)
//	TANVO_LOG_LEVEL                       debug, info (default), warn or error
//
// The router reads:
//
//	TANVO_ROUTER_REGION               the region's code (required)
//	TANVO_ROUTER_CLOUD_URL            the control plane's internal URL (required)
//	TANVO_ROUTER_CLOUD_TOKEN          the router's token at the control plane (required)
//	TANVO_ROUTER_IDENTITY_URL         identity's internal URL, for requests naming no organization (required)
//	TANVO_ROUTER_VALKEY_URL           the region's Valkey, sharing the rate limits between replicas; each replica limits alone when unset
//	TANVO_ROUTER_REQUESTS_PER_SECOND  the rate of an organization whose plan sets none, 100 by default
//	TANVO_ROUTER_BURST                its burst, 200 by default
//	TANVO_ROUTER_MAX_BODY_BYTES       its largest request body, 16 MiB by default
//	TANVO_ROUTER_LISTEN               the listen address, :8095 by default
//
// Telemetry is configured by the standard OTEL_* variables.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/tanvoxyz/tanvo/ee/cloud/billing"
	"github.com/tanvoxyz/tanvo/ee/cloud/controlplane"
	"github.com/tanvoxyz/tanvo/ee/cloud/directory"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
	"github.com/tanvoxyz/tanvo/ee/cloud/tokens"
)

const usage = `usage: tanvo-cloud <command>

commands:
  serve                    apply the migrations, then serve the control plane
  router                   serve a region's router
  migrate                  apply the directory's migrations
  registry validate [DIR]  check the region and cell registries (DIR or TANVO_CLOUD_REGISTRY)
  public-key               print the cell admin key's public key, for the cells' TANVO_CELL_ADMIN_PUBLIC_KEYS
  move <org> <cell>        move an organization to another open cell of its region
  move resume              settle the moves an earlier run left running
  bill                     sync the subscriptions and meter the cells' usage once
`

// loadInterval is how often the cells' loads are measured.
const loadInterval = time.Minute

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Getenv)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "tanvo-cloud:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, getenv func(string) string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return errors.New("missing command")
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	case "registry":
		if len(args) < 2 || args[1] != "validate" || len(args) > 3 {
			return errors.New("usage: tanvo-cloud registry validate [DIR]")
		}
		dir := getenv("TANVO_CLOUD_REGISTRY")
		if len(args) == 3 {
			dir = args[2]
		}
		reg, err := loadRegistry(dir)
		if err != nil {
			return err
		}
		fmt.Printf("%s: %d regions, %d cells\n", dir, len(reg.Regions), len(reg.Cells))
		return nil
	case "public-key":
		key, err := tokens.ParsePrivateKey(getenv("TANVO_CLOUD_CELL_ADMIN_KEY"))
		if err != nil {
			return fmt.Errorf("TANVO_CLOUD_CELL_ADMIN_KEY: %w", err)
		}
		fmt.Println(key.Public())
		return nil
	case "serve", "migrate", "router", "bill":
		if len(args) > 1 {
			return fmt.Errorf("%s: unexpected arguments %q", args[0], args[1:])
		}
	case "move":
		if (len(args) != 2 || args[1] != "resume") && len(args) != 3 {
			return errors.New("usage: tanvo-cloud move <organization id> <cell id> | tanvo-cloud move resume")
		}
	default:
		fmt.Fprint(os.Stderr, usage)
		return fmt.Errorf("unknown command %q", args[0])
	}
	var level slog.Level
	if v := getenv("TANVO_LOG_LEVEL"); v != "" {
		if err := level.UnmarshalText([]byte(v)); err != nil {
			return fmt.Errorf("TANVO_LOG_LEVEL: %w", err)
		}
	}
	if args[0] == "router" {
		cfg, err := loadRouterConfig(getenv)
		if err != nil {
			return err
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
		return serveRouter(ctx, tel, cfg)
	}
	var (
		cfg  serveConfig
		mcfg moveConfig
		bcfg billConfig
		err  error
	)
	switch args[0] {
	case "serve":
		cfg, err = loadServeConfig(getenv)
	case "move", "bill":
		mcfg, err = loadMoveConfig(getenv, args[0] == "move")
	}
	if err == nil && (args[0] == "serve" || args[0] == "bill") {
		bcfg, err = loadBillConfig(getenv, args[0] == "bill")
	}
	if err != nil {
		return err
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
	pool, err := connectDB(ctx, getenv("TANVO_CLOUD_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := directory.Migrate(ctx, pool, tel.log); err != nil {
		return err
	}
	switch args[0] {
	case "migrate":
		return nil
	case "move":
		return move(ctx, tel, pool, mcfg, args[1:], os.Stdout)
	case "bill":
		hc := httpClient(tel)
		cells := controlplane.NewCellClients(tokens.NewSigner(mcfg.cellAdmin, "tanvo-cloud", time.Now), hc)
		return newBiller(tel, pool, mcfg.registry, cells, billing.NewAPIAccount(bcfg.url, bcfg.apiKey, hc), bcfg).RunOnce(ctx)
	}
	return serve(ctx, tel, pool, cfg, bcfg)
}

// serveConfig is the configuration of serve.
type serveConfig struct {
	registryDir string
	registry    *registry.Registry
	callers     *tokens.Static
	members     tokens.PublicKeys
	identityURL string
	cellAdmin   tokens.PrivateKey
	listen      string
}

// loadServeConfig reads and checks serve's configuration.
func loadServeConfig(getenv func(string) string) (serveConfig, error) {
	c := serveConfig{registryDir: getenv("TANVO_CLOUD_REGISTRY"), identityURL: getenv("TANVO_CLOUD_IDENTITY_URL"), listen: getenv("TANVO_CLOUD_LISTEN")}
	if c.listen == "" {
		c.listen = ":8094"
	}
	var errs []error
	var err error
	if c.registry, err = loadRegistry(c.registryDir); err != nil {
		errs = append(errs, err)
	}
	if c.callers, err = tokens.ParseStatic(getenv("TANVO_CLOUD_CALLERS")); err != nil {
		errs = append(errs, fmt.Errorf("TANVO_CLOUD_CALLERS: %w", err))
	}
	if c.members, err = tokens.ParsePublicKeys(getenv("TANVO_CLOUD_ACCESS_TOKEN_PUBLIC_KEYS")); err != nil {
		errs = append(errs, fmt.Errorf("TANVO_CLOUD_ACCESS_TOKEN_PUBLIC_KEYS: %w", err))
	} else if len(c.members) == 0 {
		errs = append(errs, errors.New("TANVO_CLOUD_ACCESS_TOKEN_PUBLIC_KEYS is required: identity's access token public keys"))
	}
	if c.identityURL == "" {
		errs = append(errs, errors.New("TANVO_CLOUD_IDENTITY_URL is required: identity's internal API URL"))
	}
	if c.cellAdmin, err = tokens.ParsePrivateKey(getenv("TANVO_CLOUD_CELL_ADMIN_KEY")); err != nil {
		errs = append(errs, fmt.Errorf("TANVO_CLOUD_CELL_ADMIN_KEY: %w", err))
	}
	return c, errors.Join(errs...)
}

// loadRegistry reads the registries of dir.
func loadRegistry(dir string) (*registry.Registry, error) {
	if dir == "" {
		return nil, errors.New("TANVO_CLOUD_REGISTRY is required: the registries' directory")
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("registry %s: not a directory", dir)
	}
	reg, err := registry.Load(os.DirFS(dir))
	if err != nil {
		return nil, fmt.Errorf("registry %s: %w", dir, err)
	}
	return reg, nil
}

// connectDB opens the pool of url.
func connectDB(ctx context.Context, url string) (*pgxpool.Pool, error) {
	const env = "TANVO_CLOUD_DATABASE_URL"
	if url == "" {
		return nil, fmt.Errorf("%s is required: the directory's database", env)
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

// httpClient returns the instrumented client of the calls to the cells,
// identity and the billing organization.
func httpClient(tel *telemetry) *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: otelhttp.NewTransport(http.DefaultTransport,
			otelhttp.WithTracerProvider(tel.tracer), otelhttp.WithMeterProvider(tel.meter), otelhttp.WithPropagators(tel.propagator)),
	}
}

func serve(ctx context.Context, tel *telemetry, pool *pgxpool.Pool, cfg serveConfig, bcfg billConfig) error {
	hc := httpClient(tel)
	cells := controlplane.NewCellClients(tokens.NewSigner(cfg.cellAdmin, "tanvo-cloud", time.Now), hc)
	loads := controlplane.NewLoads(cfg.registry, cells, tel.log)
	var account *billing.APIAccount
	var bill controlplane.Billing
	if bcfg.enabled() {
		account = billing.NewAPIAccount(bcfg.url, bcfg.apiKey, hc)
		bill = account
	}
	handler, err := controlplane.New(controlplane.Config{
		Registry: cfg.registry,
		Store:    directory.New(pool, time.Now),
		Callers:  cfg.callers,
		Members:  tokens.NewAccessVerifier(cfg.members, time.Now),
		Cells:    cells,
		Loads:    loads,
		Profiles: controlplane.NewIdentityProfiles(cfg.identityURL, hc),
		Billing:  bill,
		Log:      tel.log,
	}).Handler()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	loads.Refresh(ctx)
	go loads.Run(ctx, loadInterval)
	if bcfg.enabled() {
		go newBiller(tel, pool, cfg.registry, cells, account, bcfg).Run(ctx, bcfg.interval)
	}
	srv := &http.Server{
		Addr: cfg.listen,
		Handler: otelhttp.NewHandler(handler, "tanvo-cloud",
			otelhttp.WithTracerProvider(tel.tracer), otelhttp.WithMeterProvider(tel.meter), otelhttp.WithPropagators(tel.propagator)),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errc := make(chan error, 1)
	go func() {
		tel.log.InfoContext(ctx, "serving the control plane", "address", cfg.listen, "registry", cfg.registryDir,
			"regions", len(cfg.registry.Regions), "cells", len(cfg.registry.Cells), "version", version())
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	shutdown, cancelShutdown := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancelShutdown()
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
