package contracts_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/billing/contracts"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/billing/products"
	"github.com/tanvoxyz/tanvo/libs/billing/refs"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// termFixture is an active contract of a customer and the services that
// price and end it.
type termFixture struct {
	h     *billingtest.Harness
	svc   *contracts.Service
	cards *products.Service
	cust  *customer.Customer
	ct    *subscription.Subscription
}

// newTermFixture returns a contract started at start (the clock's
// instant) for a customer in the time zone (nil inherits the billing
// entity's).
func newTermFixture(t *testing.T, start time.Time, loc *time.Location) *termFixture {
	t.Helper()
	h := billingtest.New(t, start)
	svc, err := contracts.New(h.Deps)
	if err != nil {
		t.Fatalf("contracts.New() error = %v", err)
	}
	cards, err := products.New(h.Deps)
	if err != nil {
		t.Fatalf("products.New() error = %v", err)
	}
	f := &termFixture{h: h, svc: svc, cards: cards}
	f.cust = h.Customer(func(c *customer.Customer) { c.Timezone = loc })
	f.ct = f.contract(f.cust, "contract-1", start)
	return f
}

// contract creates an active contract of the customer started at start.
func (f *termFixture) contract(c *customer.Customer, externalID string, start time.Time, opts ...func(*subscription.Subscription)) *subscription.Subscription {
	return f.h.Contract(c, nil, append([]func(*subscription.Subscription){billingtest.SubscribedAt(start), func(s *subscription.Subscription) {
		s.ExternalID = externalID
	}}, opts...)...)
}

// rateCard creates a rate card of a new fixed product in the timing,
// prorating or not, priced monthly from priced (none when zero).
func (f *termFixture) rateCard(t *testing.T, code string, timing catalog.BillingTiming, proration bool, priced time.Time) *catalog.RateCard {
	t.Helper()
	p, err := f.cards.CreateProduct(t.Context(), f.h.OrgID(), products.ProductInput{Code: code, Name: code, ProductType: catalog.ProductTypeFixed})
	if err != nil {
		t.Fatalf("CreateProduct() error = %v", err)
	}
	in := products.RateCardInput{
		Product: refs.ByID(p.ID), Code: code, Name: code, Currency: billingtest.USD, BillingTiming: timing, Proration: &proration,
	}
	if !priced.IsZero() {
		in.Rates = []products.RateInput{{
			Code: "base", EffectiveFrom: priced, RateModel: catalog.ChargeModelStandard,
			Properties: catalog.MustProperties(`{"amount":"10"}`), BillingIntervalUnit: catalog.IntervalUnitMonth,
		}}
	}
	// A rate cannot start before today: the card is created on its day.
	was := f.h.Now()
	if !priced.IsZero() {
		f.h.Clock.Set(priced)
	}
	c, err := f.cards.CreateRateCard(t.Context(), f.h.OrgID(), in)
	f.h.Clock.Set(was)
	if err != nil {
		t.Fatalf("CreateRateCard() error = %v", err)
	}
	return c
}

// attach applies the card to contract ct from the day, anchored on it,
// its clock at next.
func (f *termFixture) attach(ct *subscription.Subscription, c *catalog.RateCard, day core.Date, next time.Time) *subscription.RateCard {
	return f.h.ContractRateCard(ct, c, func(rc *subscription.RateCard) {
		rc.EffectiveDate, rc.BillingAnchorDate, rc.NextBillingAt = day, day, &next
	})
}

// segments returns the stored segments of the card by start.
func (f *termFixture) segments(card *subscription.RateCard) []*subscription.BillingSegment {
	segs := billingtest.Read(f.h, func(ctx context.Context, r port.Repos) ([]*subscription.BillingSegment, error) {
		return r.BillingSegments.ListOverlapping(ctx, f.h.OrgID(), card.ID, time.Time{}, time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC))
	})
	slices.SortFunc(segs, func(a, b *subscription.BillingSegment) int { return a.StartedAt.Compare(b.StartedAt) })
	return segs
}

// nextBilling returns the card's stored clock.
func (f *termFixture) nextBilling(card *subscription.RateCard) *time.Time {
	return billingtest.Read(f.h, func(ctx context.Context, r port.Repos) (*subscription.RateCard, error) {
		return r.ContractRateCards.Get(ctx, f.h.OrgID(), card.ID)
	}).NextBillingAt
}

// reload returns the stored contract ct.
func (f *termFixture) reload(ct *subscription.Subscription) *subscription.Subscription {
	return billingtest.Read(f.h, func(ctx context.Context, r port.Repos) (*subscription.Subscription, error) {
		return r.Subscriptions.Get(ctx, f.h.OrgID(), ct.ID)
	})
}

// jobsOf returns the enqueued jobs of the kind.
func (f *termFixture) jobsOf(kind string) []port.Job {
	var out []port.Job
	for _, j := range f.h.Store.Jobs() {
		if j.Kind == kind {
			out = append(out, j)
		}
	}
	return out
}

// TestTerminateClosesBilling: started on 1 August and terminated on 21
// August at 14:00, both in the customer's time, the termination day is
// served.
func TestTerminateClosesBilling(t *testing.T) {
	t.Parallel()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, time.August, 1, 0, 0, 0, 0, ny)
	terminated := time.Date(2026, time.August, 21, 14, 0, 0, 0, ny)
	day := core.NewDate(2026, time.August, 1)
	type cards struct{ arrears, advance, unpriced *subscription.RateCard }
	setup := func(t *testing.T, prorate bool) (*termFixture, cards) {
		t.Helper()
		f := newTermFixture(t, started, ny)
		var c cards
		c.arrears = f.attach(f.ct, f.rateCard(t, "arrears", catalog.BillingTimingArrears, prorate, started.AddDate(0, -1, 0)), day, started)
		c.advance = f.attach(f.ct, f.rateCard(t, "advance", catalog.BillingTimingAdvance, false, started.AddDate(0, -1, 0)), day, started)
		c.unpriced = f.attach(f.ct, f.rateCard(t, "unpriced", catalog.BillingTimingArrears, false, time.Time{}), day, started)
		if _, err := f.svc.ScheduleSegments(t.Context(), f.h.OrgID(), f.cust.ID, started); err != nil {
			t.Fatalf("ScheduleSegments() error = %v", err)
		}
		f.h.Clock.Set(terminated)
		return f, c
	}
	terminate := func(t *testing.T, f *termFixture) {
		t.Helper()
		if _, err := f.svc.Terminate(t.Context(), f.h.OrgID(), f.ct.ExternalID); err != nil {
			t.Fatalf("Terminate() error = %v", err)
		}
	}
	// source: spec/services/contracts/terminate_service_spec.rb:57-67
	t.Run("bills the arrears card's whole price, as it does not prorate", func(t *testing.T) {
		t.Parallel()
		f, c := setup(t, false)
		terminate(t, f)
		segs := f.segments(c.arrears)
		if len(segs) != 1 {
			t.Fatalf("arrears segments: got = %d, want = 1", len(segs))
		}
		s := segs[0]
		if !s.StartedAt.Equal(started) || !s.EndedAt.Equal(terminated) || !s.BillingAt.Equal(terminated) ||
			!s.ProrationRatio.Equal(money.NewFromInt(1)) || s.Status != subscription.SegmentPending {
			t.Errorf("segment: got = %s..%s billed %s ratio %s %s, want = %s..%s billed at its end, ratio 1, pending",
				s.StartedAt, s.EndedAt, s.BillingAt, s.ProrationRatio, s.Status, started, terminated)
		}
	})
	// source: spec/services/contracts/terminate_service_spec.rb:69-80
	t.Run("a prorating card bills the days served, the termination day included", func(t *testing.T) {
		t.Parallel()
		f, c := setup(t, true)
		terminate(t, f)
		segs := f.segments(c.arrears)
		if len(segs) != 1 {
			t.Fatalf("arrears segments: got = %d, want = 1", len(segs))
		}
		want := money.MustParse("21").Div(money.MustParse("31"))
		if got := segs[0].ProrationRatio; !got.Round(10, money.HalfUp).Equal(want.Round(10, money.HalfUp)) || !segs[0].EndedAt.Equal(terminated) {
			t.Errorf("segment: got = ratio %s ending %s, want = ratio %s ending %s", got, segs[0].EndedAt, want.Round(10, money.HalfUp), terminated)
		}
	})
	// source: spec/services/contracts/terminate_service_spec.rb:82-84
	t.Run("bills nothing more for the advance card, paid for the month already", func(t *testing.T) {
		t.Parallel()
		f, c := setup(t, false)
		before := f.segments(c.advance)
		terminate(t, f)
		if got := f.segments(c.advance); len(got) != len(before) || len(got) != 1 {
			t.Errorf("advance segments: got = %d, want = %d (the month billed at its start)", len(got), len(before))
		}
	})
	// source: spec/services/contracts/terminate_service_spec.rb:86-90
	t.Run("stops every card's clock", func(t *testing.T) {
		t.Parallel()
		f, c := setup(t, false)
		terminate(t, f)
		for name, card := range map[string]*subscription.RateCard{"arrears": c.arrears, "advance": c.advance} {
			if next := f.nextBilling(card); next != nil {
				t.Errorf("%s clock: got = %v, want = nil", name, next)
			}
		}
	})
	// source: spec/services/contracts/terminate_service_spec.rb:92-95
	t.Run("invoices the closed period once the termination commits", func(t *testing.T) {
		t.Parallel()
		f, _ := setup(t, false)
		terminate(t, f)
		jobs := f.jobsOf(kernel.JobProcessBillingSegments)
		if len(jobs) != 1 {
			t.Fatalf("process jobs: got = %d, want = 1", len(jobs))
		}
		var a kernel.CustomerArgs
		if err := json.Unmarshal(jobs[0].Args, &a); err != nil || a.CustomerID != f.cust.ID {
			t.Errorf("process job customer: got = %v (%v), want = %s", a.CustomerID, err, f.cust.ID)
		}
	})
	// source: spec/services/contracts/terminate_service_spec.rb:107-120
	t.Run("terminates without billing a card that has no price yet", func(t *testing.T) {
		t.Parallel()
		f, c := setup(t, false)
		terminate(t, f)
		if got := f.reload(f.ct).Status; got != subscription.StatusTerminated {
			t.Errorf("status: got = %s, want = terminated", got)
		}
		if got := f.segments(c.unpriced); len(got) != 0 {
			t.Errorf("unpriced segments: got = %d, want = 0", len(got))
		}
	})
}

// TestTerminateFinalSegments: a contract started on 1 January and
// terminated on 1 March writes what its cards still owe, whatever their
// clock.
func TestTerminateFinalSegments(t *testing.T) {
	t.Parallel()
	jan, feb, mar, apr := billingtest.Date(2026, time.January, 1), billingtest.Date(2026, time.February, 1),
		billingtest.Date(2026, time.March, 1), billingtest.Date(2026, time.April, 1)
	setup := func(t *testing.T) (*termFixture, *subscription.RateCard) {
		t.Helper()
		f := newTermFixture(t, jan, nil)
		// Its clock is past the termination, so the clock alone would
		// never bill it again.
		card := f.attach(f.ct, f.rateCard(t, "seats", catalog.BillingTimingArrears, false, jan), core.NewDate(2026, time.January, 1), apr)
		f.h.Clock.Set(mar)
		return f, card
	}
	terminate := func(t *testing.T, f *termFixture) {
		t.Helper()
		if _, err := f.svc.Terminate(t.Context(), f.h.OrgID(), f.ct.ExternalID); err != nil {
			t.Fatalf("Terminate() error = %v", err)
		}
	}
	starts := func(segs []*subscription.BillingSegment) []time.Time {
		var out []time.Time
		for _, s := range segs {
			out = append(out, s.StartedAt)
		}
		return out
	}
	// source: spec/services/billing_segments/schedule_final_segments_service_spec.rb:49-53
	t.Run("writes the contract's cards whatever their clock", func(t *testing.T) {
		t.Parallel()
		f, card := setup(t)
		terminate(t, f)
		if got, want := starts(f.segments(card)), []time.Time{jan, feb}; !slices.EqualFunc(got, want, time.Time.Equal) {
			t.Errorf("segment starts: got = %v, want = %v", got, want)
		}
	})
	// source: spec/services/billing_segments/schedule_final_segments_service_spec.rb:55-57
	t.Run("stops the cards' clocks", func(t *testing.T) {
		t.Parallel()
		f, card := setup(t)
		terminate(t, f)
		if next := f.nextBilling(card); next != nil {
			t.Errorf("clock: got = %v, want = nil", next)
		}
	})
	// source: spec/services/billing_segments/schedule_final_segments_service_spec.rb:59-65
	t.Run("leaves out the customer's other contracts", func(t *testing.T) {
		t.Parallel()
		f, _ := setup(t)
		other := f.contract(f.cust, "contract-2", jan)
		card := f.attach(other, f.rateCard(t, "other", catalog.BillingTimingArrears, false, jan), core.NewDate(2026, time.January, 1), feb)
		terminate(t, f)
		if got := f.segments(card); len(got) != 0 {
			t.Errorf("other contract segments: got = %d, want = 0", len(got))
		}
	})
	// source: spec/services/billing_segments/schedule_final_segments_service_spec.rb:67-74
	// source: spec/services/billing_segments/schedule_final_segments_service_spec.rb:76-90
	t.Run("leaves out a card with no price, or starting after the contract ends", func(t *testing.T) {
		t.Parallel()
		f, _ := setup(t)
		unpriced := f.attach(f.ct, f.rateCard(t, "unpriced", catalog.BillingTimingArrears, false, time.Time{}), core.NewDate(2026, time.January, 1), feb)
		late := f.attach(f.ct, f.rateCard(t, "late", catalog.BillingTimingArrears, false, jan), core.NewDate(2026, time.April, 1), billingtest.Date(2026, time.May, 1))
		terminate(t, f)
		for name, card := range map[string]*subscription.RateCard{"unpriced": unpriced, "late": late} {
			if got := f.segments(card); len(got) != 0 {
				t.Errorf("%s segments: got = %d, want = 0", name, len(got))
			}
		}
	})
}

// TestTerminateEnded: the planned end of a contract started a month ago
// came an hour ago.
func TestTerminateEnded(t *testing.T) {
	t.Parallel()
	start := billingtest.Date(2026, time.September, 1)
	at := billingtest.Date(2026, time.October, 1, 1)
	ended := billingtest.Date(2026, time.October, 1)
	for _, c := range []struct {
		name, line string
		ending     time.Time
		status     subscription.Status
		want       bool
	}{
		{name: "terminates the contract at its planned end", line: "13-17", ending: ended, status: subscription.StatusActive, want: true},
		{name: "leaves alone a contract terminated since it was enqueued", line: "19-27", ending: ended, status: subscription.StatusTerminated},
		{name: "leaves alone a contract whose end moved later", line: "29-37", ending: at.AddDate(0, 0, 1), status: subscription.StatusActive},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			t.Logf("source: spec/jobs/contracts/terminate_job_spec.rb:%s", c.line)
			f := newTermFixture(t, start, nil)
			f.ct.EndingAt, f.ct.Status = &c.ending, c.status
			if c.status == subscription.StatusTerminated {
				f.ct.TerminatedAt = &at
			}
			f.h.Do(func(ctx context.Context, r port.Repos) error { return r.Subscriptions.Update(ctx, f.ct) })
			f.h.Clock.Set(at)
			done, err := f.svc.TerminateEnded(t.Context(), f.h.OrgID(), f.ct.ID)
			if err != nil {
				t.Fatalf("TerminateEnded() error = %v", err)
			}
			if done != c.want {
				t.Errorf("terminated: got = %t, want = %t", done, c.want)
			}
			got := f.reload(f.ct)
			if c.want && (got.Status != subscription.StatusTerminated || got.TerminatedAt == nil || !got.TerminatedAt.Equal(ended)) {
				t.Errorf("contract: got = %s at %v, want = terminated at %s", got.Status, got.TerminatedAt, ended)
			}
			if !c.want && got.Status != c.status {
				t.Errorf("status: got = %s, want = %s", got.Status, c.status)
			}
		})
	}
}

// source: spec/services/contracts/terminate_all_ended_service_spec.rb:26-30
func TestTerminateAllEnded(t *testing.T) {
	t.Parallel()
	start := billingtest.Date(2026, time.September, 1)
	f := newTermFixture(t, start, nil)
	ending := func(t time.Time) func(*subscription.Subscription) {
		return func(s *subscription.Subscription) { s.EndingAt = &t }
	}
	ended := f.contract(f.cust, "ended", start, ending(billingtest.Date(2026, time.September, 30)))
	f.contract(f.cust, "ending_later", start, ending(billingtest.Date(2026, time.October, 1)))
	gone := f.h.Customer()
	f.contract(gone, "of_deleted_customer", start, ending(billingtest.Date(2026, time.September, 29)))
	f.h.Do(func(ctx context.Context, r port.Repos) error {
		if err := gone.Archive(start); err != nil {
			return err
		}
		return r.Customers.Update(ctx, gone)
	})
	n, err := f.svc.TerminateAllEnded(t.Context(), f.h.OrgID(), billingtest.Date(2026, time.September, 30, 0, 5))
	if err != nil {
		t.Fatalf("TerminateAllEnded() error = %v", err)
	}
	jobs := f.jobsOf(kernel.JobTerminateContract)
	if n != 1 || len(jobs) != 1 {
		t.Fatalf("enqueued: got = %d (%d jobs), want = 1", n, len(jobs))
	}
	var a kernel.SubscriptionArgs
	if err := json.Unmarshal(jobs[0].Args, &a); err != nil || a.SubscriptionID != ended.ID {
		t.Errorf("job contract: got = %v (%v), want = %s", a.SubscriptionID, err, ended.ID)
	}
}
