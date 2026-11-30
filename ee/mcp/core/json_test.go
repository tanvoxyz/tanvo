// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package core

import (
	"bytes"
	"encoding/json"
	"testing"
)

// compact returns b without insignificant spaces, which protojson adds
// at random.
func compact(t *testing.T, b []byte) string {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Compact(&buf, b); err != nil {
		t.Fatalf("compact %s: %v", b, err)
	}
	return buf.String()
}
