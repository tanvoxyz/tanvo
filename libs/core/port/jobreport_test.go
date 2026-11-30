package port_test

import (
	"errors"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core/port"
)

func TestJobReport(t *testing.T) {
	first, last := errors.New("first"), errors.New("last")
	tests := []struct {
		name   string
		report []error
		want   error
	}{
		{"nothing reported", nil, nil},
		{"nil is ignored", []error{nil}, nil},
		{"last wins", []error{first, last, nil}, last},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, r := port.WithJobReport(t.Context())
			for _, err := range tt.report {
				port.ReportJobFailure(ctx, err)
			}
			if got := r.Failure(); !errors.Is(got, tt.want) || (got == nil) != (tt.want == nil) {
				t.Errorf("Failure() got = %v, want = %v", got, tt.want)
			}
		})
	}
	port.ReportJobFailure(t.Context(), first) // no report: no panic
}
