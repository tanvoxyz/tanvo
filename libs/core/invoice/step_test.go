package invoice_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
)

// Invoice steps are a Tanvo addition (roadmap §4 item 5).
func TestNewStep(t *testing.T) {
	at := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	long := strings.Repeat("é", invoice.MaxStepErrorLength)
	tests := []struct {
		name       string
		err        error
		final      bool
		wantStatus invoice.StepStatus
		wantLen    int
	}{
		{"success", nil, true, invoice.StepStatusSucceeded, 0},
		{"failure retried", errors.New("timeout"), false, invoice.StepStatusRetrying, 7},
		{"last failure", errors.New("timeout"), true, invoice.StepStatusFailed, 7},
		{"long message cut on a character", errors.New(long), true, invoice.StepStatusFailed, invoice.MaxStepErrorLength},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := invoice.NewStep(core.OrganizationID{}, core.InvoiceID{}, invoice.StepTax, 2, tt.err, tt.final, at)
			if s.Status != tt.wantStatus || len(s.Error) != tt.wantLen || s.Attempt != 2 || !s.UpdatedAt.Equal(at) {
				t.Errorf("NewStep() got = %+v, want = status %s, error of %d bytes", s, tt.wantStatus, tt.wantLen)
			}
			if err := s.Validate(); err != nil {
				t.Errorf("Validate() got = %v, want = nil", err)
			}
		})
	}
	bad := &invoice.Step{Kind: "nope", Status: invoice.StepStatusFailed}
	if err := bad.Validate(); err == nil {
		t.Errorf("Validate(bad) got = nil, want = an error")
	}
}
