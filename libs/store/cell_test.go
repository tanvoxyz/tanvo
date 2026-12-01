package store_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/money"
	"github.com/tanvoxyz/tanvo/libs/store"
	"github.com/tanvoxyz/tanvo/libs/store/pgtest"
)

// TestCellUsage counts each organization's invoices finalized in the
// window and its customers not deleted, and leaves out the organizations
// moved out.
func TestCellUsage(t *testing.T) {
	ctx := t.Context()
	db := pgtest.New(t, template)
	pool := pgtest.Pool(t, db.AdminDSN)
	st := store.New(pool)
	acme, be := moveFixture(t, st, "Acme", "ana@acme.test")
	quiet, _ := moveFixture(t, st, "Quiet", "bo@quiet.test")
	gone, _ := moveFixture(t, st, "Gone", "cy@gone.test")
	from := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	ids := core.UUIDv7Generator{}
	err := st.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		cus := customer.New(acme.ID, core.NewID[core.CustomerID](ids), "cus_2", be.ID, from)
		if err := r.Customers.Create(ctx, cus); err != nil {
			return err
		}
		deleted := customer.New(acme.ID, core.NewID[core.CustomerID](ids), "cus_3", be.ID, from)
		deleted.DeletedAt = &from
		if err := r.Customers.Create(ctx, deleted); err != nil {
			return err
		}
		for i, at := range []*time.Time{new(from), new(from.Add(59 * time.Minute)), new(from.Add(time.Hour)), new(from.Add(-time.Second)), nil} {
			inv := &invoice.Invoice{
				ID: core.NewID[core.InvoiceID](ids), OrganizationID: acme.ID, CustomerID: cus.ID, BillingEntityID: be.ID,
				Type: invoice.TypeSubscription, Status: invoice.StatusFinalized, PaymentStatus: core.PaymentStatusPending,
				Number: "ACM-" + string(rune('1'+i)), Currency: money.MustCurrency("EUR"), TotalAmount: 100,
				IssuingDate: core.DateOf(from, time.UTC), CreatedAt: from, UpdatedAt: from, FinalizedAt: at,
			}
			if at == nil {
				inv.Status, inv.Number = invoice.StatusDraft, ""
			}
			if err := r.Invoices.Create(ctx, inv); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE organizations SET lifecycle_state = $2 WHERE id = $1`, gone.ID.String(), organization.LifecycleMoved); err != nil {
		t.Fatal(err)
	}
	got, err := st.CellUsage(ctx, from, from.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	want := []store.OrganizationUsage{
		{Organization: acme.ID.String(), InvoicesFinalized: 2, Customers: 2},
		{Organization: quiet.ID.String(), Customers: 1},
	}
	slices.SortFunc(want, func(a, b store.OrganizationUsage) int { return strings.Compare(a.Organization, b.Organization) })
	if !slices.Equal(got, want) {
		t.Errorf("cell usage got = %+v, want = %+v", got, want)
	}
}
