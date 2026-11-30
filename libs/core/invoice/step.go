package invoice

import (
	"context"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
)

// StepKind is an external step of an invoice, run by a background job
// (Tanvo addition, roadmap §4 item 5).
type StepKind string

// StepKind values.
const (
	// StepTax is "tax": the taxes computed or reported by a tax provider.
	StepTax StepKind = "tax"
	// StepRendering is "rendering": the PDF and e-invoice documents.
	StepRendering StepKind = "rendering"
	// StepAccountingSync is "accounting_sync": the invoice created at the
	// customer's accounting provider.
	StepAccountingSync StepKind = "accounting_sync"
	// StepCRMSync is "crm_sync": the invoice's record at the customer's CRM.
	StepCRMSync StepKind = "crm_sync"
	// StepPayment is "payment": the automatic payment through the
	// customer's payment provider.
	StepPayment StepKind = "payment"
)

// StepKindValues returns every StepKind, in declaration order.
func StepKindValues() []StepKind {
	return []StepKind{StepTax, StepRendering, StepAccountingSync, StepCRMSync, StepPayment}
}

// Valid reports whether v is one of the declared StepKind values.
func (v StepKind) Valid() bool {
	switch v {
	case StepTax, StepRendering, StepAccountingSync, StepCRMSync, StepPayment:
		return true
	default:
		return false
	}
}

// String returns the stored form of v.
func (v StepKind) String() string { return string(v) }

// ParseStepKind parses the stored form s, failing with
// [core.ErrInvalidValue] for anything but a declared value.
func ParseStepKind(s string) (StepKind, error) {
	if v := StepKind(s); v.Valid() {
		return v, nil
	}
	return "", core.InvalidEnum("invoice.StepKind", s)
}

// StepStatus is where an invoice step stands after its last attempt.
type StepStatus string

// StepStatus values.
const (
	// StepStatusSucceeded is "succeeded": the last attempt succeeded.
	StepStatusSucceeded StepStatus = "succeeded"
	// StepStatusRetrying is "retrying": the last attempt failed and the job
	// runs again.
	StepStatusRetrying StepStatus = "retrying"
	// StepStatusFailed is "failed": the last attempt failed and no other
	// follows; the step waits for a manual retry.
	StepStatusFailed StepStatus = "failed"
)

// StepStatusValues returns every StepStatus, in declaration order.
func StepStatusValues() []StepStatus {
	return []StepStatus{StepStatusSucceeded, StepStatusRetrying, StepStatusFailed}
}

// Valid reports whether v is one of the declared StepStatus values.
func (v StepStatus) Valid() bool {
	switch v {
	case StepStatusSucceeded, StepStatusRetrying, StepStatusFailed:
		return true
	default:
		return false
	}
}

// String returns the stored form of v.
func (v StepStatus) String() string { return string(v) }

// ParseStepStatus parses the stored form s, failing with
// [core.ErrInvalidValue] for anything but a declared value.
func ParseStepStatus(s string) (StepStatus, error) {
	if v := StepStatus(s); v.Valid() {
		return v, nil
	}
	return "", core.InvalidEnum("invoice.StepStatus", s)
}

// MaxStepErrorLength bounds the stored error message of a step.
const MaxStepErrorLength = 2000

// Step is the state of one external step of an invoice after its last
// attempt; an invoice has at most one per kind, and none for a step that
// never ran.
type Step struct {
	// OrganizationID is the owning organization.
	OrganizationID core.OrganizationID
	// InvoiceID is the invoice.
	InvoiceID core.InvoiceID
	// Kind is the step.
	Kind StepKind
	// Status is where the step stands.
	Status StepStatus
	// Attempt is the number of the last attempt of its job, 1 for the
	// first run.
	Attempt int
	// Error is the last attempt's error, empty on success.
	Error string
	// UpdatedAt is the instant of the last attempt.
	UpdatedAt time.Time
}

// NewStep returns the step of an attempt that ended with err (nil on
// success); final tells that no attempt follows. The message is cut to
// [MaxStepErrorLength] bytes.
func NewStep(org core.OrganizationID, inv core.InvoiceID, kind StepKind, attempt int, err error, final bool, at time.Time) *Step {
	s := &Step{OrganizationID: org, InvoiceID: inv, Kind: kind, Status: StepStatusSucceeded, Attempt: attempt, UpdatedAt: at.UTC()}
	if err != nil {
		s.Status = StepStatusRetrying
		if final {
			s.Status = StepStatusFailed
		}
		s.Error = truncateUTF8(err.Error(), MaxStepErrorLength)
	}
	return s
}

// truncateUTF8 cuts s to at most n bytes without splitting a character.
func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

// Validate checks the step's invariants.
func (s *Step) Validate() error {
	var v core.Validator
	v.Enum("kind", s.Kind)
	v.Enum("status", s.Status)
	v.Check(s.Attempt >= 1, "attempt", core.CodeInvalid)
	v.Check((s.Status == StepStatusSucceeded) == (s.Error == ""), "error", core.CodeInvalid)
	return v.Err()
}

// StepRepository stores the steps of invoices.
type StepRepository interface {
	// Save creates or replaces the step of its invoice and kind.
	Save(ctx context.Context, s *Step) error
	// ListByInvoice returns the steps of an invoice, in the order of
	// [StepKindValues].
	ListByInvoice(ctx context.Context, org core.OrganizationID, invoice core.InvoiceID) ([]*Step, error)
}
