// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Command tanvo-assistant serves the billing assistant (architecture
// §14.3).
//
//	tanvo-assistant serve    migrate, then serve the assistant
//	tanvo-assistant migrate  apply the assistant migrations
//
// It reads its configuration from the environment:
//
//	TANVO_ASSISTANT_DATABASE_URL  a PostgreSQL database for the assistant schema (required)
//	TANVO_ASSISTANT_CORE_URL      the core's API URL, such as https://api.tanvo.example (serve)
//	TANVO_ASSISTANT_ANALYTICS_URL tanvo-analytics' URL, to answer with the Data API (optional)
//	TANVO_ASSISTANT_PUBLIC_URL    the origin of the export links, the core's API URL by default
//	TANVO_ASSISTANT_TOKEN_KEYS    the core's service token public keys (serve)
//	TANVO_ASSISTANT_PROVIDER      anthropic, openai, mistral or openai-compatible (serve)
//	TANVO_ASSISTANT_MODEL         the provider's model; each provider but openai-compatible has a default
//	TANVO_ASSISTANT_API_KEY       the provider's API key (serve)
//	TANVO_ASSISTANT_BASE_URL      the provider's API URL; required by openai-compatible
//	TANVO_ASSISTANT_MAX_TURNS     the model's turns per message, 24 by default
//	TANVO_LICENSE_KEY             the license key (serve)
//	TANVO_ASSISTANT_LISTEN        the listen address, :8092 by default
//	TANVO_LOG_LEVEL               debug, info (default), warn or error
//
// Telemetry is configured by the standard OTEL_* variables.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	"buf.build/go/protovalidate"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/tanvoxyz/tanvo/ee/assistant/chat"
	"github.com/tanvoxyz/tanvo/ee/assistant/server"
	"github.com/tanvoxyz/tanvo/ee/assistant/store"
	"github.com/tanvoxyz/tanvo/ee/license"
	"github.com/tanvoxyz/tanvo/ee/mcp/catalog"
	"github.com/tanvoxyz/tanvo/ee/mcp/core"
	"github.com/tanvoxyz/tanvo/ee/servicetoken"
	"github.com/tanvoxyz/tanvo/libs/proto/descriptor"
)

const usage = `usage: tanvo-assistant <command>

commands:
  serve    apply the migrations, then serve the assistant
  migrate  apply the assistant migrations
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "tanvo-assistant:", err)
		os.Exit(1)
	}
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
	switch args[0] {
	case "serve", "migrate":
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	default:
		fmt.Fprint(os.Stderr, usage)
		return fmt.Errorf("unknown command %q", args[0])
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
	if args[0] == "migrate" {
		return nil
	}
	return serve(ctx, tel, pool)
}

// connect opens the pool of TANVO_ASSISTANT_DATABASE_URL.
func connect(ctx context.Context) (*pgxpool.Pool, error) {
	const env = "TANVO_ASSISTANT_DATABASE_URL"
	url := os.Getenv(env)
	if url == "" {
		return nil, fmt.Errorf("%s is required", env)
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

// config is the configuration of serve.
type config struct {
	coreURL, analyticsURL, publicURL, listen string
	keys                                     servicetoken.Keys
	model                                    chat.Config
	apiKey                                   string
	maxTurns                                 int
}

func loadConfig() (config, error) {
	c := config{
		coreURL:      os.Getenv("TANVO_ASSISTANT_CORE_URL"),
		analyticsURL: os.Getenv("TANVO_ASSISTANT_ANALYTICS_URL"),
		publicURL:    os.Getenv("TANVO_ASSISTANT_PUBLIC_URL"),
		listen:       os.Getenv("TANVO_ASSISTANT_LISTEN"),
		model: chat.Config{
			Provider: os.Getenv("TANVO_ASSISTANT_PROVIDER"),
			Model:    os.Getenv("TANVO_ASSISTANT_MODEL"),
			BaseURL:  os.Getenv("TANVO_ASSISTANT_BASE_URL"),
		},
		apiKey: os.Getenv("TANVO_ASSISTANT_API_KEY"),
	}
	if c.coreURL == "" {
		return c, errors.New("TANVO_ASSISTANT_CORE_URL is required: the core's API URL")
	}
	if c.publicURL == "" {
		c.publicURL = c.coreURL
	}
	if c.listen == "" {
		c.listen = ":8092"
	}
	var err error
	if c.keys, err = servicetoken.ParseKeys(os.Getenv("TANVO_ASSISTANT_TOKEN_KEYS")); err != nil {
		return c, fmt.Errorf("TANVO_ASSISTANT_TOKEN_KEYS: %w", err)
	}
	if len(c.keys) == 0 {
		return c, errors.New("TANVO_ASSISTANT_TOKEN_KEYS is required: run `tanvo admin service-token-key public` on the core")
	}
	if c.model.Provider == "" {
		return c, errors.New("TANVO_ASSISTANT_PROVIDER is required: anthropic, openai, mistral or openai-compatible")
	}
	if c.apiKey == "" && c.model.Provider != chat.ProviderOpenAICompatible {
		return c, errors.New("TANVO_ASSISTANT_API_KEY is required")
	}
	if v := os.Getenv("TANVO_ASSISTANT_MAX_TURNS"); v != "" {
		if c.maxTurns, err = strconv.Atoi(v); err != nil || c.maxTurns < 1 || c.maxTurns > 200 {
			return c, fmt.Errorf("TANVO_ASSISTANT_MAX_TURNS: want 1 to 200, got %q", v)
		}
	}
	return c, nil
}

func serve(ctx context.Context, tel *telemetry, pool *pgxpool.Pool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	log := tel.log
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	checker := license.NewChecker(license.NewVerifier(license.TrustedKeys(), nil), os.Getenv(license.EnvKey), license.ServiceAssistant, log)
	if err := checker.Start(ctx); err != nil {
		return fmt.Errorf("license: %w", err)
	}
	model, err := chat.NewModel(cfg.model)
	if err != nil {
		return err
	}
	files, err := descriptor.Files()
	if err != nil {
		return err
	}
	coreCatalog, err := catalog.New(files)
	if err != nil {
		return err
	}
	instrumented := otelhttp.NewTransport(http.DefaultTransport,
		otelhttp.WithTracerProvider(tel.tracer), otelhttp.WithMeterProvider(tel.meter), otelhttp.WithPropagators(tel.propagator))
	apiClient := &http.Client{Timeout: 2 * time.Minute, Transport: instrumented}
	// The model streams for minutes; its client has no overall timeout.
	modelClient := &http.Client{Transport: instrumented}
	runner, err := chat.NewRunner(chat.Options{
		Model: model, APIKey: cfg.apiKey, HTTPClient: modelClient, MaxTurns: cfg.maxTurns, Meter: tel.meter,
	})
	if err != nil {
		return err
	}
	st := store.New(pool, nil)
	opts := server.Options{
		Store:      st,
		Runner:     runner,
		Core:       coreCatalog,
		CoreCaller: core.New(cfg.coreURL, apiClient, files),
		PublicURL:  cfg.publicURL,
		Log:        log,
	}
	var dataVerifier *servicetoken.Verifier
	if cfg.analyticsURL != "" {
		if opts.DataAPI, err = catalog.NewDataAPI(files); err != nil {
			return err
		}
		opts.DataAPICaller = core.New(cfg.analyticsURL, apiClient, files)
		dataVerifier = servicetoken.NewVerifier(cfg.keys, servicetoken.AudienceDataAPI, time.Now)
	}
	svc, err := server.New(opts)
	if err != nil {
		return err
	}
	validator, err := protovalidate.New()
	if err != nil {
		return fmt.Errorf("validator: %w", err)
	}
	telemetry, err := server.Telemetry(tel.tracer, tel.meter, log)
	if err != nil {
		return err
	}
	handler, err := server.Handler(svc, st, log,
		telemetry, server.Recover(log), server.Licensed(checker),
		server.Auth(servicetoken.NewVerifier(cfg.keys, servicetoken.AudienceMCP, time.Now), dataVerifier),
		server.Validate(validator))
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr: cfg.listen,
		Handler: otelhttp.NewHandler(handler, "tanvo-assistant",
			otelhttp.WithTracerProvider(tel.tracer), otelhttp.WithMeterProvider(tel.meter), otelhttp.WithPropagators(tel.propagator)),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// Answers in progress outlive the signal until the shutdown ends.
		BaseContext: func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	go cleanLoop(ctx, st, log)
	errc := make(chan error, 1)
	go func() {
		log.InfoContext(ctx, "serving the assistant", "address", cfg.listen, "provider", cfg.model.Provider,
			"model", model.ID, "data_api", cfg.analyticsURL != "", "version", version())
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	// Answers in progress get a minute to finish.
	shutdown, done := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer done()
	if err := srv.Shutdown(shutdown); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

// cleanLoop deletes the expired exports every hour until ctx is done.
func cleanLoop(ctx context.Context, st *store.Store, log *slog.Logger) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		n, err := st.DeleteExpiredExports(ctx)
		switch {
		case err != nil && ctx.Err() == nil:
			log.ErrorContext(ctx, "deleting expired exports failed", "error", err)
		case n > 0:
			log.InfoContext(ctx, "expired exports deleted", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// version returns the module's version, or "devel".
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "devel"
}
