package porttest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// testInvoiceStep checks invoice.StepRepository: one step per invoice and
// kind, replaced by the next attempt, listed in kind order (Tanvo
// addition, roadmap §4 item 5).
func testInvoiceStep(t *testing.T, h Harness) {
	e := newEnv(t, h)
	p, other := subscriptionFixtures(e)
	e.tx(func(ctx context.Context, r port.Repos) error {
		newInvoice := func(c *customer.Customer) *invoice.Invoice {
			inv := &invoice.Invoice{
				ID: core.NewID[core.InvoiceID](e.ids), OrganizationID: c.OrganizationID, CustomerID: c.ID,
				BillingEntityID: c.BillingEntityID, Type: invoice.TypeOneOff, Status: invoice.StatusFinalized,
				PaymentStatus: core.PaymentStatusPending, Currency: money.MustCurrency("EUR"),
				IssuingDate: core.NewDate(2025, time.March, 14), PaymentDueDate: core.NewDate(2025, time.March, 14),
				ExpectedFinalizationDate: core.NewDate(2025, time.March, 14),
				PaymentMethodType:        core.PaymentMethodTypeProvider, CreatedAt: now, UpdatedAt: now,
			}
			noErr(t, "Invoices.Create()", r.Invoices.Create(ctx, inv))
			return inv
		}
		inv := newInvoice(p.customer)
		save := func(kind invoice.StepKind, attempt int, err error, final bool) {
			t.Helper()
			noErr(t, "InvoiceSteps.Save()", r.InvoiceSteps.Save(ctx, invoice.NewStep(p.org, inv.ID, kind, attempt, err, final, now)))
		}
		save(invoice.StepPayment, 1, nil, true)
		save(invoice.StepTax, 1, errors.New("timeout"), false)
		save(invoice.StepTax, 2, errors.New("api limit"), true)

		got, err := r.InvoiceSteps.ListByInvoice(ctx, p.org, inv.ID)
		noErr(t, "ListByInvoice()", err)
		equal(t, "ListByInvoice()", got, []*invoice.Step{
			{OrganizationID: p.org, InvoiceID: inv.ID, Kind: invoice.StepTax, Status: invoice.StepStatusFailed, Attempt: 2, Error: "api limit", UpdatedAt: now},
			{OrganizationID: p.org, InvoiceID: inv.ID, Kind: invoice.StepPayment, Status: invoice.StepStatusSucceeded, Attempt: 1, UpdatedAt: now},
		})

		none, err := r.InvoiceSteps.ListByInvoice(ctx, other.org, inv.ID)
		noErr(t, "ListByInvoice(other organization)", err)
		equal(t, "ListByInvoice(other organization)", len(none), 0)

		missing := invoice.NewStep(p.org, core.NewID[core.InvoiceID](e.ids), invoice.StepTax, 1, nil, true, now)
		wantErr(t, "Save(missing invoice)", r.InvoiceSteps.Save(ctx, missing), core.ErrNotFound)
		foreign := invoice.NewStep(other.org, inv.ID, invoice.StepTax, 1, nil, true, now)
		wantErr(t, "Save(invoice of another organization)", r.InvoiceSteps.Save(ctx, foreign), core.ErrNotFound)
		bad := &invoice.Step{OrganizationID: p.org, InvoiceID: inv.ID, Kind: invoice.StepTax, Status: invoice.StepStatusFailed, Attempt: 1}
		wantErr(t, "Save(failed without error)", r.InvoiceSteps.Save(ctx, bad), core.ErrInvalidValue)
		return nil
	})
}
