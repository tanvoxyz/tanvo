package port_test

import (
	"context"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// Read replicas with writer pinning are a Tanvo addition.
func TestReadOnly(t *testing.T) {
	bg := context.Background()
	for _, tt := range []struct {
		name string
		ctx  context.Context
		want bool
	}{
		{"unmarked", bg, false},
		{"read only", port.ReadOnly(bg), true},
		{"read write again", port.ReadWrite(port.ReadOnly(bg)), false},
		{"read write", port.ReadWrite(bg), false},
	} {
		if got := port.IsReadOnly(tt.ctx); got != tt.want {
			t.Errorf("%s: IsReadOnly() got = %v, want = %v", tt.name, got, tt.want)
		}
		if port.ReadOnlyWrote(tt.ctx) {
			t.Errorf("%s: ReadOnlyWrote() got = true, want = false", tt.name)
		}
		port.NoteReadOnlyWrite(tt.ctx)
		if got := port.ReadOnlyWrote(tt.ctx); got != tt.want {
			t.Errorf("%s: ReadOnlyWrote() after a write got = %v, want = %v", tt.name, got, tt.want)
		}
	}
}
