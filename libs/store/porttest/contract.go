package porttest

import (
	"context"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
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
}
