// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Command tanvo-mcp serves Tanvo's API as MCP tools (architecture §14.2).
//
//	tanvo-mcp serve   serve the tools over Streamable HTTP at /mcp
//	tanvo-mcp stdio   serve the tools to one client over stdin and stdout
//	tanvo-mcp tools   list the tools
//
// It reads its configuration from the environment:
//
//	TANVO_MCP_CORE_URL    the core's API URL, such as https://api.tanvo.example (serve, stdio)
//	TANVO_MCP_TOKEN_KEYS  the core's service token public keys (serve; stdio verifies the token with them when set)
//	TANVO_MCP_TOKEN       the MCP token the client acts with (stdio)
//	TANVO_MCP_DOMAINS     the API domains offered, comma-separated, such as catalog,customer,invoice; all by default
//	TANVO_LICENSE_KEY     the license key (serve, stdio)
//	TANVO_MCP_LISTEN      the listen address, :8091 by default (serve)
//	TANVO_LOG_LEVEL       debug, info (default), warn or error
//
// Telemetry is configured by the standard OTEL_* variables; over stdio it
// is off unless OTEL_EXPORTER_OTLP_ENDPOINT or OTEL_TRACES_EXPORTER is set,
// and logs go to stderr.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/tanvoxyz/tanvo/ee/license"
	"github.com/tanvoxyz/tanvo/ee/mcp/catalog"
	"github.com/tanvoxyz/tanvo/ee/mcp/core"
	"github.com/tanvoxyz/tanvo/ee/mcp/server"
	"github.com/tanvoxyz/tanvo/ee/servicetoken"
	"github.com/tanvoxyz/tanvo/libs/proto/descriptor"
)

const usage = `usage: tanvo-mcp <command>

commands:
  serve   serve the tools over Streamable HTTP at /mcp
  stdio   serve the tools to one client over stdin and stdout
  tools   list the tools
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "tanvo-mcp:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return errors.New("missing command")
	}
	var level slog.Level
	if v := os.Getenv("TANVO_LOG_LEVEL"); v != "" {
		if err := level.UnmarshalText([]byte(v)); err != nil {
			return fmt.Errorf("TANVO_LOG_LEVEL: %w", err)
		}
	}
	switch args[0] {
	case "serve", "stdio":
	case "tools":
		cat, _, err := tools()
		if err != nil {
			return err
		}
		for _, t := range cat.Tools() {
			mode := "read"
			if !t.ReadOnly {
				mode = "write"
			}
			fmt.Fprintf(stdout, "%-48s %-12s %-5s %s\n", t.Name, t.Domain, mode, t.Permission)
		}
		return nil
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return nil
	default:
		fmt.Fprint(stderr, usage)
		return fmt.Errorf("unknown command %q", args[0])
	}

	// Over stdio, stdout carries the protocol: logs go to stderr.
	stdio := args[0] == "stdio"
	logs, sdk := stdout, true
	if stdio {
		logs = stderr
		sdk = os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" || os.Getenv("OTEL_TRACES_EXPORTER") != ""
	}
	tel, err := setupTelemetry(ctx, level, logs, sdk)
	if err != nil {
		return err
	}
	defer func() {
		if err := tel.shutdown(context.WithoutCancel(ctx)); err != nil {
			tel.log.Warn("telemetry shutdown", "error", err)
		}
	}()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	checker := license.NewChecker(license.NewVerifier(license.TrustedKeys(), nil), os.Getenv(license.EnvKey), license.ServiceMCP, tel.log)
	if err := checker.Start(ctx); err != nil {
		return fmt.Errorf("license: %w", err)
	}
	srv, err := newServer(tel, checker)
	if err != nil {
		return err
	}
	if stdio {
		return serveStdio(ctx, srv, stdin, stdout)
	}
	return serveHTTP(ctx, srv, tel)
}

// tools returns the catalog of TANVO_MCP_DOMAINS and the API's files.
func tools() (*catalog.Catalog, *protoregistry.Files, error) {
	files, err := descriptor.Files()
	if err != nil {
		return nil, nil, err
	}
	cat, err := catalog.New(files)
	if err != nil {
		return nil, nil, err
	}
	var domains []string
	for d := range strings.SplitSeq(os.Getenv("TANVO_MCP_DOMAINS"), ",") {
		if d = strings.TrimSpace(d); d != "" {
			domains = append(domains, d)
		}
	}
	if cat, err = cat.Select(domains); err != nil {
		return nil, nil, fmt.Errorf("TANVO_MCP_DOMAINS: %w", err)
	}
	return cat, files, nil
}

func newServer(tel *telemetry, checker *license.Checker) (*server.Server, error) {
	coreURL := os.Getenv("TANVO_MCP_CORE_URL")
	if coreURL == "" {
		return nil, errors.New("TANVO_MCP_CORE_URL is required: the core's API URL")
	}
	cat, files, err := tools()
	if err != nil {
		return nil, err
	}
	httpClient := &http.Client{
		Timeout: 2 * time.Minute,
		Transport: otelhttp.NewTransport(http.DefaultTransport,
			otelhttp.WithTracerProvider(tel.tracer), otelhttp.WithMeterProvider(tel.meter), otelhttp.WithPropagators(tel.propagator)),
	}
	return server.New(server.Options{
		Catalog:  cat,
		Core:     core.New(coreURL, httpClient, files),
		Licensed: checker.Valid,
		Version:  version(),
		Log:      tel.log,
		Tracer:   tel.tracer,
		Meter:    tel.meter,
	})
}

// version returns the module's version, or "devel".
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "devel"
}

// keys returns the verifier of TANVO_MCP_TOKEN_KEYS, nil when unset.
func keys() (*servicetoken.Verifier, error) {
	v := os.Getenv("TANVO_MCP_TOKEN_KEYS")
	if v == "" {
		return nil, nil //nolint:nilnil // no keys configured
	}
	keys, err := servicetoken.ParseKeys(v)
	if err != nil {
		return nil, fmt.Errorf("TANVO_MCP_TOKEN_KEYS: %w", err)
	}
	return servicetoken.NewVerifier(keys, servicetoken.AudienceMCP, time.Now), nil
}

// serveStdio serves the tools to the client on stdin and stdout with
// TANVO_MCP_TOKEN. The core verifies the token on each call; with
// TANVO_MCP_TOKEN_KEYS it is verified at start-up too, else only read
// to know whether it allows writes.
func serveStdio(ctx context.Context, srv *server.Server, stdin io.Reader, stdout io.Writer) error {
	token := strings.TrimSpace(os.Getenv("TANVO_MCP_TOKEN"))
	if token == "" {
		return errors.New("TANVO_MCP_TOKEN is required: create an MCP token in the console under Developers")
	}
	v, err := keys()
	if err != nil {
		return err
	}
	var claims servicetoken.Claims
	if v != nil {
		claims, err = v.Verify(token)
	} else {
		claims, err = servicetoken.Inspect(token)
		if err == nil && claims.Audience != servicetoken.AudienceMCP {
			err = servicetoken.ErrAudience
		}
	}
	if err != nil {
		return fmt.Errorf("TANVO_MCP_TOKEN: %w", err)
	}
	return srv.Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(stdin), Writer: nopWriteCloser{stdout}}, token, claims)
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

func serveHTTP(ctx context.Context, srv *server.Server, tel *telemetry) error {
	log := tel.log
	v, err := keys()
	if err != nil {
		return err
	}
	if v == nil {
		return errors.New("TANVO_MCP_TOKEN_KEYS is required: run `tanvo admin service-token-key public` on the core")
	}
	listen := os.Getenv("TANVO_MCP_LISTEN")
	if listen == "" {
		listen = ":8091"
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", srv.HTTPHandler(v))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	hs := &http.Server{
		Addr: listen,
		Handler: otelhttp.NewHandler(mux, "tanvo-mcp",
			otelhttp.WithTracerProvider(tel.tracer), otelhttp.WithMeterProvider(tel.meter), otelhttp.WithPropagators(tel.propagator)),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	errc := make(chan error, 1)
	go func() {
		log.InfoContext(ctx, "serving the MCP tools", "address", listen)
		errc <- hs.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	shutdown, done := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer done()
	if err := hs.Shutdown(shutdown); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
