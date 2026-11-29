package invoicing_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// A product fee names the product, filter, rate card and rate it was
// priced from, discarded ones included, with the filter values it was
// billed on, else the filter's current values.
//
// source: spec/serializers/v2/fee_serializer_spec.rb:123-129, :252-270
func TestFeeProductView(t *testing.T) {
	t.Parallel()
	f := newSegmentFixture(t, 0)
	m := f.Metric("regional", catalog.AggregationTypeCount, "", f.filtered("region", "eu", "us"))
	card, pf := f.meteredCard("regional", m, "region", "eu")
	c := f.contract()
	f.segment(c, card, 0, "10.00")
	f.Event(c, m.Code, billingtest.Date(2026, time.August, 10), "region", "eu")
	invs := f.process()
	if len(invs) != 1 {
		t.Fatalf("invoices = %d, want = 1", len(invs))
	}
	fee := f.productFee(invs[0], card)
	eu := "eu"
	want := map[string][]*string{"region": {&eu}}
	check := func(t *testing.T, discarded bool) {
		t.Helper()
		v, err := f.svc.GetFee(f.Ctx, f.OrgID(), fee.ID)
		if err != nil {
			t.Fatalf("GetFee() error = %v", err)
		}
		p := v.Product
		if p == nil || p.Product == nil || p.Filter == nil || p.RateCard == nil || p.ContractRateCard == nil || p.Rate == nil {
			t.Fatalf("GetFee() product = %+v, want every record", p)
		}
		if got := p.Filter.DeletedAt != nil && p.RateCard.DeletedAt != nil; got != discarded {
			t.Errorf("filter and rate card discarded got = %t, want = %t", got, discarded)
		}
		if p.Product.ID != card.ProductID || p.Filter.ID != pf.ID || p.RateCard.ID != card.ID || p.Rate.ID != fee.RateCardRateID {
			t.Errorf("records = %s, %s, %s, %s, want = %s, %s, %s, %s",
				p.Product.ID, p.Filter.ID, p.RateCard.ID, p.Rate.ID, card.ProductID, pf.ID, card.ID, fee.RateCardRateID)
		}
		if diff := cmp.Diff(want, p.FilterValues); diff != "" {
			t.Errorf("filter values (-want +got):\n%s", diff)
		}
		if got := p.FilterValueEntries(); len(got) != 1 || got[0].Key != "region" || got[0].Value == nil || *got[0].Value != "eu" {
			t.Errorf("FilterValueEntries() got = %v, want = [region=eu]", got)
		}
	}
	// Fees billed before the values were kept show the filter's current ones.
	stored := fee.Properties.ProductFilterValues
	f.Do(func(ctx context.Context, r port.Repos) error {
		fee.Properties.ProductFilterValues = nil
		return r.Fees.Update(ctx, fee)
	})
	t.Run("current values", func(t *testing.T) { check(t, false) })
	f.Do(func(ctx context.Context, r port.Repos) error {
		fee.Properties.ProductFilterValues = stored
		if err := r.Fees.Update(ctx, fee); err != nil {
			return err
		}
		// Discarding the filter discards its rate cards.
		return r.ProductFilters.Discard(ctx, f.OrgID(), pf.ID, f.Now())
	})
	t.Run("stored values of discarded records", func(t *testing.T) { check(t, true) })
}
