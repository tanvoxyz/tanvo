package porttest

import (
	"context"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/money"
)

func testContract(t *testing.T, h Harness) {
	t.Run("due for termination", func(t *testing.T) {
		t.Parallel()
		t.Log("source: app/models/contract.rb:69")
		t.Log("source: app/services/contracts/terminate_all_ended_service.rb:15-18")
		e := newEnv(t, h)
		p, other := subscriptionFixtures(e)
		contract := func(parents subscriptionParents, cust core.CustomerID, ext string, st subscription.Status, ending *time.Time) *subscription.Subscription {
			s := parents.newSub(e, ext)
			s.CustomerID, s.Contract, s.Status, s.EndingAt = cust, true, st, ending
			return s
		}
		ended := contract(p, p.customer.ID, "ended", subscription.StatusActive, ptr(at(time.Hour)))
		atNow := contract(p, p.customer.ID, "at_now", subscription.StatusActive, ptr(at(2*time.Hour)))
		later := contract(p, p.customer.ID, "later", subscription.StatusActive, ptr(at(3*time.Hour)))
		open := contract(p, p.customer.ID, "open", subscription.StatusActive, nil)
		pending := contract(p, p.customer.ID, "pending", subscription.StatusPending, ptr(at(time.Hour)))
		archived := contract(p, p.other.ID, "archived", subscription.StatusActive, ptr(at(time.Hour)))
		elsewhere := contract(other, other.customer.ID, "elsewhere", subscription.StatusActive, ptr(at(time.Hour)))
		e.tx(func(ctx context.Context, r port.Repos) error {
			for _, s := range []*subscription.Subscription{ended, atNow, later, open, pending, archived, elsewhere} {
				noErr(t, "Subscriptions.Create", r.Subscriptions.Create(ctx, s))
			}
			c := *p.other
			noErr(t, "Customer.Archive", c.Archive(now))
			return r.Customers.Update(ctx, &c)
		})
		e.tx(func(ctx context.Context, r port.Repos) error {
			due, err := r.Contracts.ListDueForTermination(ctx, p.org, at(2*time.Hour))
			noErr(t, "ListDueForTermination()", err)
			equal(t, "ListDueForTermination()", ids(due, subID), []core.SubscriptionID{ended.ID, atNow.ID})
			return nil
		})
	})

	t.Run("cards before contract end", func(t *testing.T) {
		t.Parallel()
		t.Log("source: app/models/contract_rate_card.rb:30-42")
		t.Log("source: spec/services/billing_segments/schedule_final_segments_service_spec.rb")
		e := newEnv(t, h)
		p, _ := subscriptionFixtures(e)
		f := newProductCatalogFixture(t, e, p.org)
		day := func(n int) time.Time { return time.Date(2025, time.March, 10+n, 0, 0, 0, 0, time.UTC) }
		rate := &catalog.Rate{
			ID: core.NewID[core.RateCardRateID](e.ids), OrganizationID: p.org, RateCardID: f.card.ID, Code: "v1",
			EffectiveFrom: day(0), RateModel: catalog.ChargeModelStandard, Properties: catalog.MustProperties(`{"amount":"1"}`),
			BillingIntervalCount: 1, BillingIntervalUnit: catalog.IntervalUnitMonth, CreatedAt: now, UpdatedAt: now,
		}
		contract := func(ext string, ending, terminated *time.Time) *subscription.Subscription {
			s := p.newSub(e, ext)
			s.Contract, s.EndingAt, s.TerminatedAt = true, ending, terminated
			if terminated != nil {
				s.Status = subscription.StatusTerminated
			}
			return s
		}
		card := func(s *subscription.Subscription, rc *catalog.RateCard, effective int) *subscription.RateCard {
			d := core.DateOf(day(effective), time.UTC)
			return &subscription.RateCard{
				ID: core.NewID[core.SubscriptionRateCardID](e.ids), OrganizationID: p.org, SubscriptionID: s.ID,
				RateCardID: rc.ID, EffectiveDate: d, BillingAnchorDate: d, CreatedAt: now, UpdatedAt: now,
			}
		}
		// Terminated on day 2: the priced card started on day 0 is kept,
		// the unpriced one is not.
		terminated := contract("terminated", nil, ptr(day(2)))
		priced, unpriced := card(terminated, f.card, 0), card(terminated, f.filtered, 0)
		// Planned to end on day 1, a card starting on day 3 has no period.
		planned := contract("planned", ptr(day(1)), nil)
		afterPlanned := card(planned, f.card, 3)
		// Terminated on day 1 ahead of a planned end on day 10: the earlier
		// end counts.
		early := contract("early", ptr(day(10)), ptr(day(1)))
		afterEarly := card(early, f.card, 3)
		// Ending on day 3 exactly: a card starting then has no period.
		sameDay := contract("same_day", ptr(day(3)), nil)
		atEnd := card(sameDay, f.card, 3)
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Rates.Create", r.Rates.Create(ctx, rate))
			for _, s := range []*subscription.Subscription{terminated, planned, early, sameDay} {
				noErr(t, "Subscriptions.Create", r.Subscriptions.Create(ctx, s))
			}
			return nil
		})
		e.tx(func(ctx context.Context, r port.Repos) error {
			for _, c := range []*subscription.RateCard{priced, unpriced, afterPlanned, afterEarly, atEnd} {
				noErr(t, "ContractRateCards.Create", r.ContractRateCards.Create(ctx, c, nil))
			}
			return nil
		})
		cardID := func(c *subscription.RateCard) core.SubscriptionRateCardID { return c.ID }
		e.tx(func(ctx context.Context, r port.Repos) error {
			for _, c := range []struct {
				name string
				sub  *subscription.Subscription
				want []core.SubscriptionRateCardID
			}{
				{"terminated", terminated, []core.SubscriptionRateCardID{priced.ID}},
				{"planned", planned, nil},
				{"early", early, nil},
				{"same day", sameDay, nil},
			} {
				got, err := r.ContractRateCards.ListBeforeContractEnd(ctx, p.org, c.sub.ID)
				noErr(t, "ListBeforeContractEnd("+c.name+")", err)
				equal(t, "ListBeforeContractEnd("+c.name+")", ids(got, cardID), c.want)
			}
			return nil
		})
	})

	t.Run("segments ready for invoicing", func(t *testing.T) {
		t.Parallel()
		t.Log("source: app/models/billing_segment.rb:33-50")
		t.Log("source: spec/models/billing_segment_spec.rb")
		e := newEnv(t, h)
		p, _ := subscriptionFixtures(e)
		f := newProductCatalogFixture(t, e, p.org)
		day := func(n int) time.Time { return time.Date(2025, time.March, 10+n, 0, 0, 0, 0, time.UTC) }
		recurring := catalogFixtureMetric(e, p.org, "seats")
		recurring.AggregationType, recurring.FieldName, recurring.Recurring = catalog.AggregationTypeSum, ptr("seats"), true
		seats := &catalog.Product{
			ID: core.NewID[core.ProductID](e.ids), OrganizationID: p.org, BillableMetricID: recurring.ID,
			ProductType: catalog.ProductTypeMetered, Code: "seats", Name: "Seats", CreatedAt: now, UpdatedAt: now,
		}
		renewed := &catalog.RateCard{
			ID: core.NewID[core.RateCardID](e.ids), OrganizationID: p.org, ProductID: seats.ID, Code: "seats_eur",
			Name: "Seats EUR", Currency: money.MustCurrency("EUR"), BillingTiming: catalog.BillingTimingAdvance,
			DisplayOnInvoice: true, CreatedAt: now, UpdatedAt: now,
		}
		hidden := *renewed
		hidden.ID, hidden.Code, hidden.DisplayOnInvoice = core.NewID[core.RateCardID](e.ids), "seats_hidden", false
		ct := p.newSub(e, "contract")
		ct.Contract = true
		type applied struct {
			card *subscription.RateCard
			rate *catalog.Rate
		}
		apply := func(rc *catalog.RateCard) applied {
			d := core.DateOf(day(0), time.UTC)
			return applied{
				card: &subscription.RateCard{
					ID: core.NewID[core.SubscriptionRateCardID](e.ids), OrganizationID: p.org, SubscriptionID: ct.ID,
					RateCardID: rc.ID, EffectiveDate: d, BillingAnchorDate: d, CreatedAt: now, UpdatedAt: now,
				},
				rate: &catalog.Rate{
					ID: core.NewID[core.RateCardRateID](e.ids), OrganizationID: p.org, RateCardID: rc.ID, Code: "v1",
					EffectiveFrom: day(0), RateModel: catalog.ChargeModelStandard, Properties: catalog.MustProperties(`{"amount":"1"}`),
					BillingIntervalCount: 1, BillingIntervalUnit: catalog.IntervalUnitMonth, CreatedAt: now, UpdatedAt: now,
				},
			}
		}
		arrears, advance, renewal, notShown := apply(f.card), apply(f.filtered), apply(renewed), apply(&hidden)
		segment := func(a applied, billing int, st subscription.SegmentStatus) *subscription.BillingSegment {
			return &subscription.BillingSegment{
				ID: core.NewID[core.BillingSegmentID](e.ids), OrganizationID: p.org, SubscriptionID: ct.ID,
				CustomerID: ct.CustomerID, RateCardID: a.card.ID, RateCardRateID: a.rate.ID,
				CycleStartedAt: day(billing), StartedAt: day(billing), EndedAt: day(billing + 30), BillingAt: day(billing),
				RateModel: catalog.ChargeModelStandard, RateProperties: catalog.MustProperties(`{"amount":"1"}`),
				Currency: money.MustCurrency("EUR"), ProrationRatio: money.NewFromInt(1), Status: st,
				CreatedAt: now, UpdatedAt: now,
			}
		}
		// The periodic segment is ready whatever its billing time; the
		// per-event ones once ended, to reconcile their paid fees, or at the
		// renewal of a recurring metric shown on invoices.
		periodic := segment(arrears, 5, subscription.SegmentPending)
		processing := segment(arrears, 40, subscription.SegmentProcessing)
		perEvent := segment(advance, 0, subscription.SegmentPending)
		renewing := segment(renewal, 1, subscription.SegmentPending)
		later := segment(renewal, 40, subscription.SegmentPending)
		hiddenSeg := segment(notShown, 1, subscription.SegmentPending)
		e.tx(func(ctx context.Context, r port.Repos) error {
			noErr(t, "Metrics.Create", r.Metrics.Create(ctx, recurring))
			noErr(t, "Products.Create", r.Products.Create(ctx, seats))
			noErr(t, "RateCards.Create", r.RateCards.Create(ctx, renewed))
			noErr(t, "RateCards.Create(hidden)", r.RateCards.Create(ctx, &hidden))
			noErr(t, "Subscriptions.Create", r.Subscriptions.Create(ctx, ct))
			for _, a := range []applied{arrears, advance, renewal, notShown} {
				noErr(t, "Rates.Create", r.Rates.Create(ctx, a.rate))
			}
			return nil
		})
		e.tx(func(ctx context.Context, r port.Repos) error {
			for _, a := range []applied{arrears, advance, renewal, notShown} {
				noErr(t, "ContractRateCards.Create", r.ContractRateCards.Create(ctx, a.card, nil))
			}
			return r.BillingSegments.InsertAll(ctx, []*subscription.BillingSegment{periodic, processing, perEvent, renewing, later, hiddenSeg})
		})
		segID := func(s *subscription.BillingSegment) core.BillingSegmentID { return s.ID }
		e.tx(func(ctx context.Context, r port.Repos) error {
			for _, c := range []struct {
				name string
				at   time.Time
				want []core.BillingSegmentID
			}{
				{"before the renewal", day(0), []core.BillingSegmentID{periodic.ID}},
				{"at the renewal", day(1), []core.BillingSegmentID{renewing.ID, periodic.ID}},
				{"at the first per-event end", day(30), []core.BillingSegmentID{perEvent.ID, renewing.ID, periodic.ID}},
				{"past every renewal", day(41), []core.BillingSegmentID{perEvent.ID, renewing.ID, hiddenSeg.ID, periodic.ID, later.ID}},
			} {
				got, err := r.BillingSegments.ListAwaitingInvoicing(ctx, p.org, ct.CustomerID, c.at)
				noErr(t, "ListAwaitingInvoicing("+c.name+")", err)
				equal(t, "ListAwaitingInvoicing("+c.name+")", ids(got, segID), c.want)
				customers, err := r.BillingSegments.CustomersAwaitingInvoicing(ctx, p.org, c.at)
				noErr(t, "CustomersAwaitingInvoicing("+c.name+")", err)
				equal(t, "CustomersAwaitingInvoicing("+c.name+")", customers, []core.CustomerID{ct.CustomerID})
			}
			return nil
		})
	})
}
