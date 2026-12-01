// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/tanvoxyz/tanvo/ee/cloud/controlplane"
	"github.com/tanvoxyz/tanvo/ee/cloud/directory"
	"github.com/tanvoxyz/tanvo/ee/cloud/moves"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
	"github.com/tanvoxyz/tanvo/ee/cloud/tokens"
)

// moveConfig is the configuration of move.
type moveConfig struct {
	registry  *registry.Registry
	cellAdmin tokens.PrivateKey
	configs   string
	binary    string
}

// loadMoveConfig reads and checks move's configuration.
func loadMoveConfig(getenv func(string) string) (moveConfig, error) {
	c := moveConfig{configs: getenv("TANVO_CLOUD_MOVE_CONFIGS"), binary: getenv("TANVO_CLOUD_TANVO")}
	if c.binary == "" {
		c.binary = "tanvo"
	}
	var err error
	if c.registry, err = loadRegistry(getenv("TANVO_CLOUD_REGISTRY")); err != nil {
		return moveConfig{}, err
	}
	if c.cellAdmin, err = tokens.ParsePrivateKey(getenv("TANVO_CLOUD_CELL_ADMIN_KEY")); err != nil {
		return moveConfig{}, fmt.Errorf("TANVO_CLOUD_CELL_ADMIN_KEY: %w", err)
	}
	if c.configs == "" {
		return moveConfig{}, errors.New("TANVO_CLOUD_MOVE_CONFIGS is required: the directory of the cells' <cell id>.toml")
	}
	if fi, err := os.Stat(c.configs); err != nil || !fi.IsDir() {
		return moveConfig{}, fmt.Errorf("TANVO_CLOUD_MOVE_CONFIGS: %s is not a directory", c.configs)
	}
	return c, nil
}

// move moves an organization (args: its ID and the target cell's), or
// settles the running moves (args: resume), and prints the moves.
func move(ctx context.Context, tel *telemetry, pool *pgxpool.Pool, cfg moveConfig, args []string, out io.Writer) error {
	hc := &http.Client{
		Timeout: 30 * time.Second,
		Transport: otelhttp.NewTransport(http.DefaultTransport,
			otelhttp.WithTracerProvider(tel.tracer), otelhttp.WithMeterProvider(tel.meter), otelhttp.WithPropagators(tel.propagator)),
	}
	o := moves.New(moves.Config{
		Directory: directory.New(pool, time.Now),
		Registry:  cfg.registry,
		Cells:     controlplane.NewCellClients(tokens.NewSigner(cfg.cellAdmin, "tanvo-cloud", time.Now), hc),
		Mover:     moves.CommandMover{Binary: cfg.binary, Configs: cfg.configs, Environ: os.Environ(), Log: tel.log},
		Log:       tel.log,
	})
	var (
		ms  []directory.Move
		err error
	)
	if len(args) == 1 && args[0] == "resume" {
		ms, err = o.Resume(ctx)
	} else {
		var m directory.Move
		m, err = o.Move(ctx, args[0], args[1])
		if m.ID != 0 {
			ms = append(ms, m)
		}
	}
	for _, m := range ms {
		fmt.Fprintf(out, "move %d: organization %s from %s to %s: %s", m.ID, m.Organization, m.Source, m.Target, m.State)
		if m.State != directory.MoveRunning {
			fmt.Fprintf(out, " at epoch %d", m.Epoch)
		}
		if m.Error != "" {
			fmt.Fprintf(out, " (%s)", m.Error)
		}
		fmt.Fprintln(out)
	}
	return err
}
