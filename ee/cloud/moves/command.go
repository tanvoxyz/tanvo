// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package moves

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// CommandMover moves organizations with `tanvo admin org move`, run as a
// child process for each move. Each cell's configuration is the TOML file
// <cell id>.toml in Configs, which names its databases as a role that
// owns the tables and may replicate; the move is run with the source's,
// and reads the target's. The optional file <cell id>.args holds more
// arguments for the moves out of the cell, one per line, such as
// --source-conninfo when the other cells' PostgreSQL servers reach its
// database by another address; blank lines and lines starting with # are
// skipped.
//
// The child inherits the given environment without its TANVO_* variables,
// so that only the files configure it, and is killed when the context
// ends; the move's lock in the source dies with it.
type CommandMover struct {
	// Binary is the tanvo executable, a path or a name on PATH.
	Binary string
	// Configs is the directory of the cells' configurations.
	Configs string
	// Environ is the environment the child inherits, as os.Environ
	// returns it.
	Environ []string
	// Log reports the child's output; nil discards it.
	Log *slog.Logger
}

var _ Mover = CommandMover{}

// Move implements [Mover].
func (c CommandMover) Move(ctx context.Context, spec Spec) error { return c.run(ctx, spec) }

// Recover implements [Mover] with --recover.
func (c CommandMover) Recover(ctx context.Context, spec Spec) error {
	return c.run(ctx, spec, "--recover")
}

// outputTail is how much of a failed child's output its error carries.
const outputTail = 2048

func (c CommandMover) run(ctx context.Context, spec Spec, extra ...string) error {
	args := []string{
		"admin", "org", "move", spec.Organization,
		"--config", filepath.Join(c.Configs, spec.Source.ID+".toml"),
		"--target-config", filepath.Join(c.Configs, spec.Target.ID+".toml"),
	}
	more, err := os.ReadFile(filepath.Join(c.Configs, spec.Source.ID+".args"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("moves: %w", err)
	}
	for line := range strings.Lines(string(more)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			args = append(args, line)
		}
	}
	args = append(args, extra...)
	cmd := exec.CommandContext(ctx, c.Binary, args...)
	cmd.Env = make([]string, 0, len(c.Environ))
	for _, kv := range c.Environ {
		if !strings.HasPrefix(kv, "TANVO_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.WaitDelay = 10 * time.Second
	err = cmd.Run()
	log := c.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	log.InfoContext(ctx, "moves: tanvo admin org move", slog.String("organization_id", spec.Organization),
		slog.String("from", spec.Source.ID), slog.String("to", spec.Target.ID), slog.Any("arguments", extra),
		slog.String("output", out.String()), slog.Any("error", err))
	if err != nil {
		tail := out.String()
		if len(tail) > outputTail {
			tail = "…" + tail[len(tail)-outputTail:]
		}
		return fmt.Errorf("moves: tanvo admin org move %s: %w: %s", spec.Organization, err, strings.TrimSpace(tail))
	}
	return nil
}
