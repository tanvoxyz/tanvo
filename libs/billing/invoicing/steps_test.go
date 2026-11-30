package invoicing_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/invoicing"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
)

// The per-step state of an invoice's external work is a Tanvo addition.
func TestRecordStep(t *testing.T) {
	f := newFixture(t, billingDay)
	inv := f.StoredInvoice(f.cust, func(inv *invoice.Invoice) { inv.Status = invoice.StatusFinalized })
	args, err := json.Marshal(kernel.InvoiceArgs{InvoiceID: inv.ID})
	if err != nil {
		t.Fatal(err)
	}
	fail := errors.New("provider down")
	type want struct {
		kind    invoice.StepKind
		status  invoice.StepStatus
		attempt int
		err     string
	}
	for _, tt := range []struct {
		name string
		a    invoicing.StepAttempt
		want []want
	}{
		{
			"not a step",
			invoicing.StepAttempt{Kind: kernel.JobRefreshDraft, Args: args, Attempt: 1, Err: fail},
			nil,
		},
		{
			"tax retrying",
			invoicing.StepAttempt{Kind: kernel.JobPullProviderTaxes, Args: args, Attempt: 1, Err: fail},
			[]want{{invoice.StepTax, invoice.StepStatusRetrying, 1, "provider down"}},
		},
		{
			"payment failed",
			invoicing.StepAttempt{Kind: kernel.JobCreateInvoicePayment, Args: args, Attempt: 3, Err: fail, Final: true},
			[]want{{invoice.StepTax, invoice.StepStatusRetrying, 1, "provider down"}, {invoice.StepPayment, invoice.StepStatusFailed, 3, "provider down"}},
		},
		{
			"tax succeeded",
			invoicing.StepAttempt{Kind: kernel.JobPullProviderTaxes, Args: args, Attempt: 2},
			[]want{{invoice.StepTax, invoice.StepStatusSucceeded, 2, ""}, {invoice.StepPayment, invoice.StepStatusFailed, 3, "provider down"}},
		},
		{
			"unknown invoice",
			invoicing.StepAttempt{Kind: kernel.JobSyncInvoice, Args: json.RawMessage(`{"invoice_id": "` + core.NewID[core.InvoiceID](f.IDs).String() + `"}`), Attempt: 1},
			[]want{{invoice.StepTax, invoice.StepStatusSucceeded, 2, ""}, {invoice.StepPayment, invoice.StepStatusFailed, 3, "provider down"}},
		},
		{
			"no invoice",
			invoicing.StepAttempt{Kind: kernel.JobSyncInvoice, Args: json.RawMessage(`{}`), Attempt: 1},
			[]want{{invoice.StepTax, invoice.StepStatusSucceeded, 2, ""}, {invoice.StepPayment, invoice.StepStatusFailed, 3, "provider down"}},
		},
	} {
		// The cases run in order: each sees the steps of those before it.
		tt.a.OrganizationID = f.OrgID()
		if err := f.svc.RecordStep(f.Ctx, tt.a); err != nil {
			t.Fatalf("%s: RecordStep() error got = %v, want = nil", tt.name, err)
		}
		steps, err := f.svc.Steps(f.Ctx, f.OrgID(), inv.ID)
		if err != nil {
			t.Fatalf("%s: Steps() error got = %v, want = nil", tt.name, err)
		}
		var got []want
		for _, s := range steps {
			got = append(got, want{s.Kind, s.Status, s.Attempt, s.Error})
		}
		if len(got) != len(tt.want) {
			t.Fatalf("%s: steps got = %+v, want = %+v", tt.name, got, tt.want)
		}
		for i := range got {
			if got[i] != tt.want[i] {
				t.Errorf("%s: step %d got = %+v, want = %+v", tt.name, i, got[i], tt.want[i])
			}
		}
	}
	if _, err := f.svc.Steps(f.Ctx, f.OrgID(), core.NewID[core.InvoiceID](f.IDs)); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Steps(unknown) error got = %v, want = %v", err, core.ErrNotFound)
	}
}
