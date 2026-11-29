package integrations_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/integration"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/payment"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
)

// catalogInvoice stores a finalized invoice of the fixture made a product
// catalog invoice by contract, its type, or product, one of its fees.
func (f *acctFixture) catalogInvoice(contract bool) *invoice.Invoice {
	inv := f.invoice()
	if contract {
		inv.Type = invoice.TypeContract
		f.h.SaveInvoice(inv)
		return inv
	}
	f.h.StoredFee(inv, 500, func(fe *invoice.Fee) { fe.Type = core.FeeTypeProduct })
	return inv
}

// Product catalog invoices, their payments and credit notes are not
// synced to accounting providers, which have no mapping for products.
func TestProductCatalogAccountingSync(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name     string
		contract bool
		source   string
	}{{"contract invoice", true, "838-844"}, {"invoice of a product fee", false, "846-852"}} {
		t.Run(tt.name+" is not enqueued", func(t *testing.T) {
			t.Log("source: spec/models/invoice_spec.rb:" + tt.source)
			f := newAcctFixture(t, integration.ProviderNetsuite, true)
			inv := f.catalogInvoice(tt.contract)
			err := f.svc.Triggers(f.h.Deps.Webhooks).Emit(ctx, webhook.Event{
				ID: core.NewID[core.AuditEventID](f.h.IDs), OrganizationID: f.h.OrgID(), Type: webhook.EventTypeInvoiceCreated,
				ObjectType: "invoice", ObjectID: inv.ID.UUID(), Payload: json.RawMessage(`{}`), OccurredAt: f.h.Now(),
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := len(syncJobs(f.h, kernel.JobSyncInvoice)); got != 0 {
				t.Errorf("jobs: got = %d, want = 0", got)
			}
		})
		t.Run(tt.name+" is not synced", func(t *testing.T) {
			// source: spec/jobs/integrations/aggregator/invoices/create_job_spec.rb:19-28
			f := newAcctFixture(t, integration.ProviderNetsuite, true)
			inv := f.catalogInvoice(tt.contract)
			if err := f.run(kernel.JobSyncInvoice, kernel.SyncInvoiceArgs{InvoiceID: inv.ID, FindFirst: true}, 1); err != nil {
				t.Fatal(err)
			}
			if len(f.gw.finds) != 0 || len(f.gw.invoices) != 0 {
				t.Errorf("got = %d lookups, %d creations, want = none", len(f.gw.finds), len(f.gw.invoices))
			}
		})
		t.Run(tt.name+" payment is not synced", func(t *testing.T) {
			// source: spec/models/payment_spec.rb:636-651
			f := newAcctFixture(t, integration.ProviderNetsuite, true)
			inv := f.catalogInvoice(tt.contract)
			p := f.h.StoredPayment(payment.InvoicePayable(inv.ID), f.cust.ID, 1000, payment.StateSucceeded, core.IntegrationID{})
			f.h.Do(func(ctx context.Context, r port.Repos) error { return f.svc.EnqueuePaymentSync(ctx, r, p, inv) })
			if got := len(syncJobs(f.h, kernel.JobSyncPayment)); got != 0 {
				t.Errorf("jobs: got = %d, want = 0", got)
			}
		})
		t.Run(tt.name+" credit note is not synced", func(t *testing.T) {
			// source: spec/services/integrations/aggregator/credit_notes/create_service_spec.rb:268-279
			f := newAcctFixture(t, integration.ProviderNetsuite, true)
			cn := f.creditNote(f.catalogInvoice(tt.contract))
			if err := f.run(kernel.JobSyncCreditNote, kernel.CreditNoteArgs{CreditNoteID: cn.ID}, 1); err != nil {
				t.Fatal(err)
			}
			if len(f.gw.creditNotes) != 0 {
				t.Errorf("got = %d creations, want = none", len(f.gw.creditNotes))
			}
		})
	}
}
