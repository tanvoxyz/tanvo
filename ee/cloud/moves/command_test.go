// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package moves_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tanvoxyz/tanvo/ee/cloud/moves"
	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
)

// TestCommandMover runs a fake tanvo that records its arguments and
// environment, and fails when asked to.
func TestCommandMover(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "tanvo")
	script := "#!/bin/sh\n" +
		"echo \"$@\" > \"$RECORD\"\n" +
		"env | grep '^TANVO_' >> \"$RECORD\"\n" +
		"if [ -n \"$FAIL\" ]; then echo 'move: the target holds keys' >&2; exit 1; fi\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil { //nolint:gosec // an executable script
		t.Fatal(err)
	}
	record := filepath.Join(dir, "record")
	configs := filepath.Join(dir, "configs")
	if err := os.Mkdir(configs, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configs, "fra-1.args"), []byte("# reached from the other cells\n--source-conninfo\nhost=fra-1-pg\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	spec := moves.Spec{Organization: "org-1", Source: registry.Cell{ID: "fra-1"}, Target: registry.Cell{ID: "fra-2"}}
	base := []string{"PATH=" + os.Getenv("PATH"), "RECORD=" + record, "TANVO_CLOUD_DATABASE_URL=postgres://cloud"}
	for _, tt := range []struct {
		name    string
		fail    bool
		recover bool
		want    string
	}{
		{name: "move", want: "admin org move org-1 --config C/fra-1.toml --target-config C/fra-2.toml --source-conninfo host=fra-1-pg\n"},
		{name: "recover", recover: true, want: "admin org move org-1 --config C/fra-1.toml --target-config C/fra-2.toml --source-conninfo host=fra-1-pg --recover\n"},
		{name: "failure", fail: true},
	} {
		environ := base
		if tt.fail {
			environ = append(environ, "FAIL=1")
		}
		m := moves.CommandMover{Binary: bin, Configs: configs, Environ: environ}
		var err error
		if tt.recover {
			err = m.Recover(t.Context(), spec)
		} else {
			err = m.Move(t.Context(), spec)
		}
		if tt.fail {
			if err == nil || !strings.Contains(err.Error(), "the target holds keys") {
				t.Errorf("%s: error got = %v, want = the child's output", tt.name, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: error = %v", tt.name, err)
		}
		got, err := os.ReadFile(record)
		if err != nil {
			t.Fatal(err)
		}
		if want := strings.ReplaceAll(tt.want, "C/", configs+"/"); string(got) != want {
			t.Errorf("%s: arguments and TANVO_ variables got = %q, want = %q", tt.name, got, want)
		}
	}
}
