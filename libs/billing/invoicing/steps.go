package invoicing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// stepKinds maps the jobs of an invoice's external steps to their step.
// lago-api keeps only the invoice's tax status and error details; the
// per-step state is a Tanvo addition.
var stepKinds = map[string]invoice.StepKind{
	kernel.JobPullProviderTaxes:       invoice.StepTax,
	kernel.JobReportInvoiceTaxes:      invoice.StepTax,
	kernel.JobGenerateInvoiceDocument: invoice.StepRendering,
	kernel.JobSyncInvoice:             invoice.StepAccountingSync,
	kernel.JobCreateCRMInvoice:        invoice.StepCRMSync,
	kernel.JobUpdateCRMInvoice:        invoice.StepCRMSync,
	kernel.JobAssociateCRMInvoice:     invoice.StepCRMSync,
	kernel.JobCreateInvoicePayment:    invoice.StepPayment,
}

// StepAttempt is the outcome of one attempt of a job.
type StepAttempt struct {
	// Kind is the job's kind.
	Kind string
	// OrganizationID is the job's organization.
	OrganizationID core.OrganizationID
	// Args are the job's JSON arguments.
	Args json.RawMessage
	// Attempt is the attempt's number, from 1.
	Attempt int
	// Err is the attempt's failure, nil when it succeeded.
	Err error
	// Final reports that no further attempt follows.
	Final bool
}

// RecordStep stores the state of the invoice step a job attempt ran: a
// job that is no invoice step, or whose invoice is gone, is ignored.
// Tanvo addition.
func (s *Service) RecordStep(ctx context.Context, a StepAttempt) error {
	kind, ok := stepKinds[a.Kind]
	if !ok || a.OrganizationID.IsZero() {
		return nil
	}
	var args kernel.InvoiceArgs
	if err := json.Unmarshal(a.Args, &args); err != nil || args.InvoiceID.IsZero() {
		return nil //nolint:nilerr // arguments without an invoice record nothing.
	}
	attempt := max(a.Attempt, 1)
	st := invoice.NewStep(a.OrganizationID, args.InvoiceID, kind, attempt, a.Err, a.Final, s.d.Now())
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		return r.InvoiceSteps.Save(ctx, st)
	})
	if errors.Is(err, core.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("record %s step of invoice %s: %w", kind, args.InvoiceID, err)
	}
	return nil
}

// Steps returns the recorded external steps of invoice id, in step
// order. Tanvo addition.
func (s *Service) Steps(ctx context.Context, org core.OrganizationID, id core.InvoiceID) ([]*invoice.Step, error) {
	var out []*invoice.Step
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		if _, err := r.Invoices.Get(ctx, org, id); err != nil {
			return fmt.Errorf("load invoice %s: %w", id, asNotFound(err, "invoice"))
		}
		var err error
		out, err = r.InvoiceSteps.ListByInvoice(ctx, org, id)
		return err
	})
	return out, err
}
