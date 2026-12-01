// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/valkey-io/valkey-go"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/tanvoxyz/tanvo/ee/cloud/router"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1/cloudv1connect"
)

// routerConfig is the configuration of the router command.
type routerConfig struct {
	region     string
	cloudURL   string
	cloudToken string
	identity   *url.URL
	valkeyURL  string
	defaults   router.Limits
	listen     string
}

var regionCode = regexp.MustCompile(`^[a-z]{3}$`)

// loadRouterConfig reads and checks the router's configuration.
func loadRouterConfig(getenv func(string) string) (routerConfig, error) {
	c := routerConfig{
		region: getenv("TANVO_ROUTER_REGION"), cloudURL: getenv("TANVO_ROUTER_CLOUD_URL"), cloudToken: getenv("TANVO_ROUTER_CLOUD_TOKEN"),
		valkeyURL: getenv("TANVO_ROUTER_VALKEY_URL"), listen: getenv("TANVO_ROUTER_LISTEN"),
		defaults: router.Limits{RequestsPerSecond: 100, Burst: 200, MaxBodyBytes: 16 << 20},
	}
	if c.listen == "" {
		c.listen = ":8095"
	}
	var errs []error
	if !regionCode.MatchString(c.region) {
		errs = append(errs, errors.New("TANVO_ROUTER_REGION is required: the region's three-letter code"))
	}
	if u, err := url.Parse(c.cloudURL); c.cloudURL == "" || err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		errs = append(errs, errors.New("TANVO_ROUTER_CLOUD_URL is required: the control plane's http(s) URL"))
	}
	if c.cloudToken == "" {
		errs = append(errs, errors.New("TANVO_ROUTER_CLOUD_TOKEN is required: the router's token at the control plane"))
	}
	if u, err := url.Parse(getenv("TANVO_ROUTER_IDENTITY_URL")); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		errs = append(errs, errors.New("TANVO_ROUTER_IDENTITY_URL is required: identity's http(s) URL"))
	} else {
		c.identity = u
	}
	if v := getenv("TANVO_ROUTER_REQUESTS_PER_SECOND"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f <= 0 {
			errs = append(errs, errors.New("TANVO_ROUTER_REQUESTS_PER_SECOND: want a positive number"))
		}
		c.defaults.RequestsPerSecond = f
	}
	for _, x := range []struct {
		env string
		set func(int64)
	}{
		{"TANVO_ROUTER_BURST", func(n int64) { c.defaults.Burst = int(n) }},
		{"TANVO_ROUTER_MAX_BODY_BYTES", func(n int64) { c.defaults.MaxBodyBytes = n }},
	} {
		if v := getenv(x.env); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n <= 0 {
				errs = append(errs, fmt.Errorf("%s: want a positive integer", x.env))
			}
			x.set(n)
		}
	}
	return c, errors.Join(errs...)
}

// serveRouter serves the router until ctx ends.
func serveRouter(ctx context.Context, tel *telemetry, cfg routerConfig) error {
	instrument := func(base http.RoundTripper) http.RoundTripper {
		return otelhttp.NewTransport(base,
			otelhttp.WithTracerProvider(tel.tracer), otelhttp.WithMeterProvider(tel.meter), otelhttp.WithPropagators(tel.propagator))
	}
	cloud := &http.Client{Transport: bearerTransport{token: cfg.cloudToken, base: instrument(http.DefaultTransport)}}
	dir := router.NewDirectory(cloudv1connect.NewDirectoryServiceClient(connect.NewClient(connecthttp.NewTransport(cloud, cfg.cloudURL))), cfg.region, tel.log)
	var limiter router.Limiter = router.NewLocalLimiter()
	if cfg.valkeyURL != "" {
		opt, err := valkey.ParseURL(cfg.valkeyURL)
		if err != nil {
			return fmt.Errorf("TANVO_ROUTER_VALKEY_URL: %w", err)
		}
		opt.DisableCache = true
		client, err := valkey.NewClient(opt)
		if err != nil {
			return fmt.Errorf("TANVO_ROUTER_VALKEY_URL: %w", err)
		}
		defer client.Close()
		limiter = router.NewValkeyLimiter(client, "tanvo:router:"+cfg.region+":")
	}
	rt := router.New(router.Config{
		Region: cfg.region, Directory: dir, Identity: cfg.identity, Limiter: limiter, Defaults: cfg.defaults,
		Transport: instrument(router.NewTransport()), Log: tel.log,
	})
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go dir.Follow(ctx)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /readyz", rt.Ready)
	mux.Handle("/", otelhttp.NewHandler(rt, "tanvo-router",
		otelhttp.WithTracerProvider(tel.tracer), otelhttp.WithMeterProvider(tel.meter), otelhttp.WithPropagators(tel.propagator)))
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	srv := &http.Server{Addr: cfg.listen, Handler: mux, Protocols: protocols, ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() {
		tel.log.InfoContext(ctx, "serving the router", "address", cfg.listen, "region", cfg.region, "shared_limits", cfg.valkeyURL != "", "version", version())
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return fmt.Errorf("router: %w", err)
	case <-ctx.Done():
	}
	shutdown, cancelShutdown := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdown); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

// bearerTransport presents a bearer token.
type bearerTransport struct {
	token string
	base  http.RoundTripper
}

func (t bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(r)
}
