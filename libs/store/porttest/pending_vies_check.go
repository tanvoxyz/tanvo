package porttest

import (
	"context"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

func testPendingVIESCheck(t *testing.T, h Harness) {
	e := newEnv(t, h)
	a, b := e.twoOrgs()
	org := a.OrganizationID
	c := customer.New(org, core.NewID[core.CustomerID](e.ids), "vies-1", a.ID, now)
	e.tx(func(ctx context.Context, r port.Repos) error {
		noErr(t, "Customers.Create()", r.Customers.Create(ctx, c))
		_, err := r.PendingVIESChecks.Get(ctx, org, c.ID)
		wantErr(t, "Get() without a check", err, core.ErrNotFound)

		p := &customer.PendingVIESCheck{
			OrganizationID: org, CustomerID: c.ID, BillingEntityID: a.ID,
			TaxIdentificationNumber: ptr("IE6388047V"), CreatedAt: now, UpdatedAt: now,
		}
		noErr(t, "Save()", r.PendingVIESChecks.Save(ctx, p))
		got, err := r.PendingVIESChecks.Get(ctx, org, c.ID)
		noErr(t, "Get()", err)
		equal(t, "Get()", got, p)

		// A second save replaces the check and keeps its creation instant.
		next := *p
		next.AttemptsCount = 2
		next.LastAttemptAt = ptr(at(time.Minute))
		next.LastErrorType = ptr("timeout")
		next.LastErrorMessage = ptr("The VIES web service returned the error: TIMEOUT")
		next.CreatedAt = at(time.Minute)
		next.UpdatedAt = at(time.Minute)
		noErr(t, "Save() again", r.PendingVIESChecks.Save(ctx, &next))
		got, err = r.PendingVIESChecks.Get(ctx, org, c.ID)
		noErr(t, "Get() after the second save", err)
		next.CreatedAt = now
		equal(t, "Get() after the second save", got, &next)

		bad := next
		bad.LastErrorType = ptr("nope")
		wantErr(t, "Save() with an unknown error type", r.PendingVIESChecks.Save(ctx, &bad), core.ErrInvalidValue)
		missing := next
		missing.CustomerID = core.NewID[core.CustomerID](e.ids)
		wantErr(t, "Save() of an unknown customer", r.PendingVIESChecks.Save(ctx, &missing), core.ErrNotFound)

		_, err = r.PendingVIESChecks.Get(ctx, b.OrganizationID, c.ID)
		wantErr(t, "Get() from another organization", err, core.ErrNotFound)
		deleted, err := r.PendingVIESChecks.Delete(ctx, b.OrganizationID, c.ID)
		noErr(t, "Delete() from another organization", err)
		equal(t, "Delete() from another organization", deleted, false)

		deleted, err = r.PendingVIESChecks.Delete(ctx, org, c.ID)
		noErr(t, "Delete()", err)
		equal(t, "Delete()", deleted, true)
		deleted, err = r.PendingVIESChecks.Delete(ctx, org, c.ID)
		noErr(t, "Delete() twice", err)
		equal(t, "Delete() twice", deleted, false)
		_, err = r.PendingVIESChecks.Get(ctx, org, c.ID)
		wantErr(t, "Get() after Delete()", err, core.ErrNotFound)
		return nil
	})

	// Stale checks: unchanged for PendingVIESCheckStaleAfter, of a live
	// customer whose billing entity manages EU taxes.
	e.tx(func(ctx context.Context, r port.Repos) error {
		a.EUTaxManagement = true
		noErr(t, "BillingEntities.Update()", r.BillingEntities.Update(ctx, a))
		save := func(id string, updated time.Time) *customer.Customer {
			c := customer.New(org, core.NewID[core.CustomerID](e.ids), id, a.ID, now)
			noErr(t, "Customers.Create()", r.Customers.Create(ctx, c))
			noErr(t, "Save()", r.PendingVIESChecks.Save(ctx, &customer.PendingVIESCheck{
				OrganizationID: org, CustomerID: c.ID, BillingEntityID: a.ID, CreatedAt: now, UpdatedAt: updated,
			}))
			return c
		}
		stale := save("vies-stale", now)
		save("vies-recent", at(time.Hour))
		gone := save("vies-deleted", now)
		noErr(t, "Archive()", gone.Archive(at(time.Hour)))
		noErr(t, "Customers.Update()", r.Customers.Update(ctx, gone))
		cutoff := at(2*time.Hour + time.Second).Add(-customer.PendingVIESCheckStaleAfter)
		got, err := r.PendingVIESChecks.ListStale(ctx, org, cutoff)
		noErr(t, "ListStale()", err)
		if len(got) != 1 || got[0].CustomerID != stale.ID {
			t.Errorf("ListStale(): got = %+v, want = the stale check of %s", got, stale.ID)
		}
		orgs, err := r.Organizations.WithWork(ctx, organization.WorkStalePendingVIESChecks, at(2*time.Hour+time.Second))
		noErr(t, "WithWork()", err)
		equal(t, "WithWork()", orgs, []core.OrganizationID{org})
		got, err = r.PendingVIESChecks.ListStale(ctx, b.OrganizationID, cutoff)
		noErr(t, "ListStale() of another organization", err)
		equal(t, "ListStale() of another organization", len(got), 0)

		a.EUTaxManagement = false
		noErr(t, "BillingEntities.Update() without EU taxes", r.BillingEntities.Update(ctx, a))
		got, err = r.PendingVIESChecks.ListStale(ctx, org, cutoff)
		noErr(t, "ListStale() without EU taxes", err)
		equal(t, "ListStale() without EU taxes", len(got), 0)
		return nil
	})
}
