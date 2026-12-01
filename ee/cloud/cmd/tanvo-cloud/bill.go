// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package main

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tanvoxyz/tanvo/ee/cloud/billing"
	"github.com/tanvoxyz/tanvo/ee/cloud/controlplane"
	"github.com/tanvoxyz/tanvo/ee/cloud/directory"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
)

// billConfig is the configuration of Tanvo Cloud's own billing.
type billConfig struct {
	url, apiKey, plan string
	interval          time.Duration
	window, lag       time.Duration
}

// enabled reports whether the billing is configured.
func (c billConfig) enabled() bool { return c.url != "" }

// loadBillConfig reads the billing's configuration; without
// TANVO_CLOUD_BILLING_URL it is disabled, unless required.
func loadBillConfig(getenv func(string) string, required bool) (billConfig, error) {
	c := billConfig{
		url: getenv("TANVO_CLOUD_BILLING_URL"), apiKey: getenv("TANVO_CLOUD_BILLING_API_KEY"), plan: getenv("TANVO_CLOUD_BILLING_PLAN"),
		interval: time.Minute, window: billing.DefaultWindow, lag: billing.DefaultLag,
	}
	if c.url == "" {
		if required {
			return c, errors.New("TANVO_CLOUD_BILLING_URL is required: the billing organization's API URL")
		}
		return c, nil
	}
	var errs []error
	if c.apiKey == "" {
		errs = append(errs, errors.New("TANVO_CLOUD_BILLING_API_KEY is required with TANVO_CLOUD_BILLING_URL"))
	}
	if c.plan == "" {
		errs = append(errs, errors.New("TANVO_CLOUD_BILLING_PLAN is required with TANVO_CLOUD_BILLING_URL: the plan of new subscriptions"))
	}
	for _, d := range []struct {
		env string
		v   *time.Duration
		min time.Duration
	}{
		{"TANVO_CLOUD_BILLING_INTERVAL", &c.interval, time.Second},
		{"TANVO_CLOUD_METER_WINDOW", &c.window, time.Second},
		{"TANVO_CLOUD_METER_LAG", &c.lag, 0},
	} {
		s := getenv(d.env)
		if s == "" {
			continue
		}
		v, err := time.ParseDuration(s)
		if err != nil || v < d.min {
			errs = append(errs, fmt.Errorf("%s: %q is not a duration of at least %s", d.env, s, d.min))
			continue
		}
		*d.v = v
	}
	return c, errors.Join(errs...)
}

// newBiller returns the biller of cfg over the directory of pool.
func newBiller(tel *telemetry, pool *pgxpool.Pool, reg *registry.Registry, cells *controlplane.CellClients, hc *http.Client, cfg billConfig) *billing.Biller {
	lag := cfg.lag
	if lag == 0 {
		lag = -1 // none
	}
	return billing.New(billing.Config{
		Directory:   directory.New(pool, time.Now),
		Registry:    reg,
		Cells:       cells,
		Account:     billing.NewAPIAccount(cfg.url, cfg.apiKey, hc),
		DefaultPlan: cfg.plan,
		Window:      cfg.window,
		Lag:         lag,
		Log:         tel.log,
	})
}
