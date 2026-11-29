package creditnotes_test

import (
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/creditnotes"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
)

// TestInvoiceStatus checks that manual credit notes and estimates refuse
// open (lago pending) and failed invoices, while billing's own automatic
// notes do not.
//
// source: app/services/credit_notes/create_service.rb:156-158
// source: app/services/credit_notes/estimate_service.rb:54-55
func TestInvoiceStatus(t *testing.T) {
	for _, c := range []struct {
		name      string
		status    invoice.Status
		automatic bool
		want      string
	}{
		{name: "a finalized invoice", status: invoice.StatusFinalized},
		{name: "an open invoice", status: invoice.StatusOpen, want: creditnotes.CodeInvalidTypeOrStatus},
		{name: "a failed invoice", status: invoice.StatusFailed, want: creditnotes.CodeInvalidTypeOrStatus},
		{name: "an automatic note on an open invoice", status: invoice.StatusOpen, automatic: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.inv.Status = c.status
			f.h.SaveInvoice(f.inv)
			in := f.input(5, 0, item(f.fees[0], "5"))
			in.Automatic = c.automatic
			_, err := f.svc.Create(f.h.Ctx, in)
			if c.want != "" {
				wantRule(t, err, c.want)
			} else {
				must(t, err)
			}
			if c.automatic {
				return
			}
			_, err = f.svc.Estimate(f.h.Ctx, f.h.OrgID(), f.inv.ID, []creditnotes.ItemInput{item(f.fees[0], "5")})
			if c.want != "" {
				wantRule(t, err, c.want)
			} else {
				must(t, err)
			}
		})
	}
}
