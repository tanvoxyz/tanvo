package billing_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/billing/products"
	"github.com/tanvoxyz/tanvo/libs/billing/refs"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/invoice"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/metering"
)

// advanceRates is a contract on a metered card shown on invoices whose
// rates change during its first monthly cycle, from 1 January 2027.
type advanceRates struct {
	*contractScenario
	metric *catalog.BillableMetric
	ct     *subscription.Subscription
	card   string
}

// rate returns the card's rate of the code.
func (s *advanceRates) rate(code string) *catalog.Rate {
	s.T.Helper()
	rc, err := s.cards.Rates(s.Ctx, s.OrgID(), refs.ByCode(s.card))
	s.must(err)
	for _, r := range rc.Rates {
		if r.Code == code {
			return r
		}
	}
	s.T.Fatalf("rate %s: got = none, want = one", code)
	return nil
}

// rateSetup configures [newRateScenario].
type rateSetup struct {
	// timing is the card's billing timing; advance when empty.
	timing catalog.BillingTiming
	// regions are the values of the metric's region filter; none when nil.
	regions []string
	// filter is the region of the product's filter; none when empty.
	filter string
	// defaultBucket prices the product's default bucket, not its filter.
	defaultBucket bool
	// rates are the card's rates.
	rates []products.RateInput
}

// newAdvanceRates is [newRateScenario] of an advance card of the rates.
func newAdvanceRates(t *testing.T, rates ...products.RateInput) *advanceRates {
	t.Helper()
	return newRateScenario(t, rateSetup{rates: rates})
}

// newRateScenario creates the card of the setup, the plan applying it and
// the contract started on 1 January 2027 at 00:05.
func newRateScenario(t *testing.T, c rateSetup) *advanceRates {
	t.Helper()
	cycle := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
	s := newContractScenario(t, cycle.Add(-12*time.Hour), time.UTC)
	var opts []func(*catalog.BillableMetric)
	if c.regions != nil {
		opts = append(opts, func(m *catalog.BillableMetric) {
			m.Filters = append(m.Filters, catalog.MetricFilter{ID: core.NewID[core.BillableMetricFilterID](s.IDs), Key: "region", Values: c.regions})
		})
	}
	m := s.Metric("graduated-usage", catalog.AggregationTypeSum, "quantity", opts...)
	p := s.product("graduated-product", catalog.ProductTypeMetered, m)
	if c.filter != "" {
		_, err := s.cards.CreateFilter(s.Ctx, s.OrgID(), p.ID, products.FilterInput{
			Code: c.filter, Name: c.filter, Values: []products.FilterValueInput{{Key: "region", Value: &c.filter}},
		})
		s.must(err)
	}
	timing := c.timing
	if timing == "" {
		timing = catalog.BillingTimingAdvance
	}
	s.addRateCardWith("graduated-card", "graduated-product", timing, false, cycle, "1", func(in *products.RateCardInput) {
		in.DisplayOnInvoice, in.Rates = ptrTo(true), c.rates
		if c.filter != "" && !c.defaultBucket {
			in.Filter = refs.ByCode(c.filter)
		}
	})
	s.travelTo(cycle.Add(5 * time.Minute))
	return &advanceRates{contractScenario: s, metric: m, ct: s.createContract("advance-graduated-contract", cycle, time.Time{}), card: "graduated-card"}
}

// event schedules the contract's segments and ingests an event of the
// quantity and properties at at.
func (s *advanceRates) event(at time.Time, qty int, props ...string) metering.Event {
	s.T.Helper()
	s.travelTo(at)
	s.contractClock(kernel.JobCreateBillingSegments)
	return s.ingest(s.ct, s.metric.Code, append([]string{"quantity", fmt.Sprint(qty)}, props...)...)
}

// process schedules and invoices the contract's segments at at.
func (s *advanceRates) process(at time.Time) {
	s.T.Helper()
	s.travelTo(at)
	s.contractClock(kernel.JobCreateBillingSegments, kernel.JobProcessBillingSegmentsAll)
}

// feesOf returns the contract's product fees in creation order.
func (s *advanceRates) feesOf() []*invoice.Fee {
	fs := s.contractFees(s.ct)
	slices.SortStableFunc(fs, func(a, b *invoice.Fee) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return fs
}

// graduatedRate is a monthly graduated rate: the first 100 units at
// first, the rest at over.
func graduatedRate(code string, from time.Time, first, over string) products.RateInput {
	return products.RateInput{
		Code: code, EffectiveFrom: from, RateModel: catalog.ChargeModelGraduated, BillingIntervalUnit: catalog.IntervalUnitMonth,
		Properties: catalog.MustProperties(`{"graduated_ranges":[{"to_value":"100","per_unit_amount":"` + first + `","flat_amount":"0"},{"to_value":null,"per_unit_amount":"` + over + `","flat_amount":"0"}]}`),
	}
}

// wantFee is an expected in-advance fee: "rate:amount:units", and its
// service and charges periods.
type wantFee struct {
	fee                string
	from, to, chargesF time.Time
}

// describe returns the fee as "rate:amount:units", rates named by code.
func (s *advanceRates) describe(f *invoice.Fee) string {
	return fmt.Sprintf("%s:%d:%s", s.rateCode(f.RateCardRateID), f.Amount, f.Units)
}

// A metered advance graduated card whose rate changes on 15 January: each
// event's fee takes the rate in force at its timestamp, tiers restart at
// the new rate, and an issued fee is never repriced; a rate appended once
// the first segment is stored prices later events and shortens the old
// rate's later fees to the change.
func TestScenarioAdvanceGraduatedRateChange(t *testing.T) {
	t.Parallel()
	cycle := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
	changed := time.Date(2027, time.January, 15, 0, 0, 0, 0, time.UTC)
	ended := time.Date(2027, time.February, 1, 0, 0, 0, 0, time.UTC)
	jan10, jan20 := time.Date(2027, time.January, 10, 12, 0, 0, 0, time.UTC), time.Date(2027, time.January, 20, 12, 0, 0, 0, time.UTC)
	graduated := graduatedRate("r1", cycle, "1", "0.80")
	standard := products.RateInput{
		Code: "r1", EffectiveFrom: cycle, RateModel: catalog.ChargeModelStandard, BillingIntervalUnit: catalog.IntervalUnitMonth,
		Properties: catalog.MustProperties(`{"amount":"1"}`),
	}
	type seg struct {
		rate                string
		from, to, cycleFrom time.Time
	}
	for _, c := range []struct {
		name, line string
		first      products.RateInput
		later      bool // r2 appended on 14 January, once the first segment is stored
		e1, e2     time.Time
		third      int // a third event's quantity on 25 January; none when 0
		want       []wantFee
		wantSegs   []seg
	}{
		{
			name: "resets tiers at the new rate without repricing the earlier fee", line: "143-158", first: graduated, e1: jan10, e2: jan20,
			want:     []wantFee{{"r1:8000:80", cycle, changed, cycle}, {"r2:8000:40", changed, ended, changed}},
			wantSegs: []seg{{"r1", cycle, changed, cycle}, {"r2", changed, ended, cycle}},
		},
		{
			name: "resets standard-priced usage and accumulates only events under the graduated rate", line: "160-178", first: standard, e1: jan10, e2: jan20, third: 30,
			want: []wantFee{{"r1:8000:80", cycle, changed, cycle}, {"r2:8000:40", changed, ended, changed}, {"r2:6000:30", changed, ended, changed}},
		},
		{
			name: "prices each event with the rate on its side of the microsecond boundary", line: "180-189", first: graduated,
			e1: changed.Add(-500 * time.Microsecond), e2: changed,
			want: []wantFee{{"r1:8000:80", cycle, changed, cycle}, {"r2:8000:40", changed, ended, changed}},
		},
		{
			name: "prices a later event with an appended rate and keeps the stored segment", line: "191-208", first: graduated, later: true, e1: jan10, e2: jan20,
			want:     []wantFee{{"r1:8000:80", cycle, ended, cycle}, {"r2:8000:40", changed, ended, changed}},
			wantSegs: []seg{{"r1", cycle, ended, cycle}},
		},
		{
			name: "shortens the old rate's later fees to the appended rate", line: "210-227", first: graduated, later: true,
			e1: jan10, e2: changed.Add(-12 * time.Hour), third: 40,
			want: []wantFee{{"r1:8000:80", cycle, ended, cycle}, {"r1:3600:40", cycle, changed, cycle}, {"r2:8000:40", changed, ended, changed}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			t.Logf("source: spec/scenarios/fees/advance_graduated_rate_change_spec.rb:%s", c.line)
			second := graduatedRate("r2", changed, "2", "1.50")
			rates := []products.RateInput{c.first}
			if !c.later {
				rates = append(rates, second)
			}
			s := newAdvanceRates(t, rates...)
			s.event(c.e1, 80)
			if c.later {
				s.travelTo(changed.AddDate(0, 0, -1))
				_, err := s.cards.CreateRate(s.Ctx, s.OrgID(), refs.ByCode(s.card), second)
				s.must(err)
			}
			s.event(c.e2, 40)
			if c.third > 0 {
				s.event(time.Date(2027, time.January, 25, 12, 0, 0, 0, time.UTC), c.third)
			}
			s.checkFees(c.want)
			if c.wantSegs == nil {
				return
			}
			var got, want []string
			for _, x := range s.segments(s.ct) {
				got = append(got, fmt.Sprintf("%s %s..%s cycle %s", s.rateCode(x.RateCardRateID), x.StartedAt, x.EndedAt, x.CycleStartedAt))
			}
			for _, x := range c.wantSegs {
				want = append(want, fmt.Sprintf("%s %s..%s cycle %s", x.rate, x.from, x.to, x.cycleFrom))
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("segments: got = %v, want = %v", got, want)
			}
		})
	}
}

// rateCode returns the code of the card's rate id.
func (s *advanceRates) rateCode(id core.RateCardRateID) string {
	s.T.Helper()
	rc, err := s.cards.Rates(s.Ctx, s.OrgID(), refs.ByCode(s.card))
	s.must(err)
	for _, r := range rc.Rates {
		if r.ID == id {
			return r.Code
		}
	}
	return "?"
}

// checkFees checks the contract's fees, in creation order, against want.
func (s *advanceRates) checkFees(want []wantFee) {
	s.T.Helper()
	fs := s.feesOf()
	if len(fs) != len(want) {
		var got []string
		for _, f := range fs {
			got = append(got, s.describe(f))
		}
		s.T.Fatalf("fees: got = %v, want = %d", got, len(want))
	}
	for i, f := range fs {
		w := want[i]
		p := f.Properties
		if got := s.describe(f); got != w.fee || !p.From.Equal(w.from) || !p.To.Equal(w.to) || !p.ChargesFrom.Equal(w.chargesF) || !p.ChargesTo.Equal(w.to) {
			s.T.Errorf("fee %d: got = %s %s..%s charges from %s to %s, want = %s %s..%s charges from %s to %s",
				i, got, p.From, p.To, p.ChargesFrom, p.ChargesTo, w.fee, w.from, w.to, w.chargesF, w.to)
		}
	}
}

// A graduated rate from 15 January with a $50 flat first tier, after a $1
// standard rate: the new segment's tiers start at zero, its first event
// pays the flat amount once, and an issued fee is never repriced. A
// product filter's tiers ignore earlier segments' usage outside its bucket.
func TestScenarioAdvanceGraduatedFlatFeeReset(t *testing.T) {
	t.Parallel()
	cycle := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
	changed := time.Date(2027, time.January, 15, 0, 0, 0, 0, time.UTC)
	ended := time.Date(2027, time.February, 1, 0, 0, 0, 0, time.UTC)
	jan10, jan20, jan25 := time.Date(2027, time.January, 10, 12, 0, 0, 0, time.UTC), time.Date(2027, time.January, 20, 12, 0, 0, 0, time.UTC), time.Date(2027, time.January, 25, 12, 0, 0, 0, time.UTC)
	type ev struct {
		at     time.Time
		qty    int
		region string
	}
	for _, c := range []struct {
		name, line string
		setup      rateSetup
		flat       string
		events     []ev
		want       []string    // "rate:amount:units", by service period start
		wantInvAt  []time.Time // the fees' invoices' creation instants; unchecked when nil
		wantFilter bool        // the fees price the card's product filter
		wantEvent  int         // the 1-based event of the only fee; unchecked when 0
	}{
		{
			name: "resets tiers at the rate change and invoices the new event with its flat amount", line: "102-111", flat: "50",
			events: []ev{{jan10, 80, ""}, {jan20, 40, ""}}, want: []string{"r1:8000:80", "r2:13000:40"}, wantInvAt: []time.Time{jan10, jan20},
		},
		{name: "resets tiers while charging only the per-unit amounts", line: "113-119", flat: "0", events: []ev{{jan10, 80, ""}, {jan20, 40, ""}}, want: []string{"r1:8000:80", "r2:8000:40"}},
		{
			name: "charges the flat amount once and keeps both new events in the first tier", line: "121-133", flat: "50",
			events: []ev{{jan10, 80, ""}, {jan20, 40, ""}, {jan25, 30, ""}}, want: []string{"r1:8000:80", "r2:13000:40", "r2:6000:30"},
		},
		{
			name: "accumulates within the segment without charging the flat amount again", line: "135-141", flat: "50",
			events: []ev{{jan10, 80, ""}, {jan20, 40, ""}, {jan25, 80, ""}}, want: []string{"r1:8000:80", "r2:13000:40", "r2:15000:80"},
		},
		{name: "charges the flat amount on the first graduated event", line: "144-150", flat: "50", events: []ev{{jan20, 40, ""}}, want: []string{"r2:13000:40"}},
		{
			name: "invoices the old segment at the rate change and resets tiers for the new segment", line: "152-164", flat: "50",
			setup: rateSetup{timing: catalog.BillingTimingArrears}, events: []ev{{jan10, 80, ""}, {jan20, 40, ""}},
			want: []string{"r1:8000:80", "r2:13000:40"}, wantInvAt: []time.Time{changed, ended},
		},
		{
			name: "excludes the earlier segment's nonmatching event from billing and aggregation", line: "167-180", flat: "0",
			setup:  rateSetup{regions: []string{"us", "eu"}, filter: "us"},
			events: []ev{{jan10, 80, "eu"}, {jan20, 40, "us"}}, want: []string{"r2:8000:40"}, wantFilter: true, wantEvent: 2,
		},
		{
			name: "keeps the matching usage entirely in the first tier", line: "182-188", flat: "0",
			setup: rateSetup{regions: []string{"us", "eu"}, filter: "us"}, events: []ev{{jan20, 40, "us"}}, want: []string{"r2:8000:40"}, wantFilter: true,
		},
		{
			name: "excludes the earlier segment's filtered usage from the default bucket's tiers", line: "190-201", flat: "0",
			setup:  rateSetup{regions: []string{"us", "eu"}, filter: "us", defaultBucket: true},
			events: []ev{{jan10, 80, "us"}, {jan20, 40, "eu"}}, want: []string{"r2:8000:40"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			t.Logf("source: spec/scenarios/fees/advance_graduated_flat_fee_reset_spec.rb:%s", c.line)
			setup := c.setup
			setup.rates = []products.RateInput{
				{
					Code: "r1", EffectiveFrom: cycle, RateModel: catalog.ChargeModelStandard, BillingIntervalUnit: catalog.IntervalUnitMonth,
					Properties: catalog.MustProperties(`{"amount":"1"}`),
				},
				{
					Code: "r2", EffectiveFrom: changed, RateModel: catalog.ChargeModelGraduated, BillingIntervalUnit: catalog.IntervalUnitMonth,
					Properties: catalog.MustProperties(`{"graduated_ranges":[{"to_value":"100","per_unit_amount":"2","flat_amount":"` + c.flat +
						`"},{"to_value":null,"per_unit_amount":"1.50","flat_amount":"0"}]}`),
				},
			}
			s := newRateScenario(t, setup)
			arrears := setup.timing == catalog.BillingTimingArrears
			var events []metering.Event
			for i, e := range c.events {
				if arrears && i == 1 {
					s.process(changed)
				}
				var props []string
				if e.region != "" {
					props = []string{"region", e.region}
				}
				events = append(events, s.event(e.at, e.qty, props...))
			}
			if arrears {
				s.process(ended)
			}
			fs := s.feesOf()
			slices.SortStableFunc(fs, func(a, b *invoice.Fee) int { return a.Properties.From.Compare(b.Properties.From) })
			var got []string
			for _, f := range fs {
				got = append(got, s.describe(f))
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("fees: got = %v, want = %v", got, c.want)
			}
			if last := fs[len(fs)-1]; s.rateCode(last.RateCardRateID) == "r2" && (!last.Properties.ChargesFrom.Equal(changed) || !last.Properties.From.Equal(changed)) {
				t.Errorf("new rate fee: got = from %s charges from %s, want = from %s", last.Properties.From, last.Properties.ChargesFrom, changed)
			}
			if c.wantInvAt != nil {
				var at []time.Time
				for _, f := range fs {
					at = append(at, s.Invoice(f.InvoiceID).CreatedAt)
				}
				if !slices.EqualFunc(at, c.wantInvAt, time.Time.Equal) {
					t.Errorf("invoices created: got = %v, want = %v", at, c.wantInvAt)
				}
			}
			for _, f := range fs {
				if got := !f.ProductFilterID.IsZero(); got != c.wantFilter {
					t.Errorf("fee %s on a product filter: got = %t, want = %t", s.describe(f), got, c.wantFilter)
				}
			}
			if c.wantEvent > 0 {
				if got, want := fs[0].PayInAdvanceEventTransactionID, events[c.wantEvent-1].TransactionID; got != want {
					t.Errorf("fee event: got = %s, want = %s", got, want)
				}
			}
		})
	}
}

// A graduated card whose only rate starts on 15 January: usage before the
// rate is not priced and leaves the new segment's tiers untouched, so 40
// units on 20 January bill at the first tier.
func TestScenarioAdvanceGraduatedUnpricedUsage(t *testing.T) {
	t.Parallel()
	started := time.Date(2027, time.January, 15, 0, 0, 0, 0, time.UTC)
	early, priced := time.Date(2027, time.January, 5, 12, 0, 0, 0, time.UTC), time.Date(2027, time.January, 20, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name, line string
		early      bool
	}{
		{name: "excludes unpriced usage and bills the 40 priced units at the first tier", line: "83-94", early: true},
		{name: "prices the same 40 units at the first tier without earlier usage", line: "96-102"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			t.Logf("source: spec/scenarios/fees/advance_graduated_unpriced_usage_spec.rb:%s", c.line)
			s := newAdvanceRates(t, graduatedRate("r1", started, "1", "0.80"))
			if c.early {
				s.event(early, 100)
			}
			e := s.event(priced, 40)
			fs := s.feesOf()
			var got []string
			for _, f := range fs {
				got = append(got, s.describe(f))
			}
			if want := []string{"r1:4000:40"}; !slices.Equal(got, want) {
				t.Fatalf("fees: got = %v, want = %v", got, want)
			}
			f := fs[0]
			if f.PayInAdvanceEventTransactionID != e.TransactionID || !f.Properties.From.Equal(started) || !f.Properties.ChargesFrom.Equal(started) {
				t.Errorf("fee: got = event %s from %s charges from %s, want = event %s from %s", f.PayInAdvanceEventTransactionID, f.Properties.From, f.Properties.ChargesFrom, e.TransactionID, started)
			}
		})
	}
}

// A standard advance card whose rate changes are appended during the
// cycle, its segments never stored: each event's fee takes the rate in
// force at the event's instant, over that rate's window of the cycle, on
// an invoice of its own; a backdated rate is refused.
func TestScenarioAdvanceStandardRateChange(t *testing.T) {
	t.Parallel()
	d := func(day, hour, minute int) time.Time {
		return time.Date(2027, time.January, day, hour, minute, 0, 0, time.UTC)
	}
	cycle, ended := d(1, 0, 0), time.Date(2027, time.February, 1, 0, 0, 0, 0, time.UTC)
	type change struct {
		code        string
		added, from time.Time
		amount      string
	}
	type ev struct {
		at, received time.Time // received is the event's arrival; at when zero
		qty          int
	}
	type period struct{ from, to time.Time }
	for _, c := range []struct {
		name, line  string
		first       time.Time // r1's start; the cycle start when zero
		changes     []change
		backdated   bool // r3 from 12 January is attempted on 25 January
		events      []ev
		want        []string // "rate:amount:units" in creation order
		wantPeriods []period
	}{
		{
			name: "prices the event at the active rate and shortens the fee period at the future rate change", line: "114-123",
			changes: []change{{"r2", d(5, 0, 0), d(20, 0, 0), "2"}}, events: []ev{{at: d(16, 12, 0), qty: 10}},
			want: []string{"r1:1000:10"}, wantPeriods: []period{{cycle, d(20, 0, 0)}},
		},
		{
			name: "accepts the event without a priced product fee or invoice when the first rate begins after it", line: "125-136",
			first: d(20, 0, 0), events: []ev{{at: d(16, 12, 0), qty: 10}},
		},
		{
			name: "rejects the backdated rate and invoices the later event at the surviving rate", line: "138-160",
			changes: []change{{"r2", d(5, 0, 0), d(15, 0, 0), "2"}}, backdated: true, events: []ev{{at: d(26, 12, 0), qty: 10}},
			want: []string{"r2:2000:10"}, wantPeriods: []period{{d(15, 0, 0), ended}},
		},
		{
			name: "prices by event instant while retaining the noon service boundary", line: "162-185",
			changes: []change{{"r2", d(15, 12, 0), d(15, 12, 0), "2"}},
			events:  []ev{{at: d(15, 14, 24), qty: 10}, {at: d(15, 6, 0), received: d(15, 18, 0), qty: 10}},
			want:    []string{"r2:2000:10", "r1:1000:10"}, wantPeriods: []period{{d(15, 12, 0), ended}, {cycle, d(15, 12, 0)}},
		},
		{
			name: "resets the usage window and creates a new February invoice across the cycle boundary", line: "187-207",
			changes:     []change{{"r2", d(5, 0, 0), d(15, 0, 0), "2"}},
			events:      []ev{{at: time.Date(2027, time.January, 31, 23, 59, 59, 0, time.UTC), qty: 80}, {at: ended, qty: 40}},
			want:        []string{"r2:16000:80", "r2:8000:40"},
			wantPeriods: []period{{d(15, 0, 0), ended}, {ended, time.Date(2027, time.March, 1, 0, 0, 0, 0, time.UTC)}},
		},
		{
			name: "uses the rate active for the event and saves its Jan 10-20 service window", line: "209-228",
			changes: []change{{"r2", d(2, 0, 0), d(10, 0, 0), "2"}, {"r3", d(3, 0, 0), d(20, 0, 0), "3"}},
			events:  []ev{{at: d(16, 12, 0), qty: 10}},
			want:    []string{"r2:2000:10"}, wantPeriods: []period{{d(10, 0, 0), d(20, 0, 0)}},
		},
		{
			name: "issues one invoice at each rate without persisting event segments", line: "230-257",
			changes:     []change{{"r2", d(2, 0, 0), d(10, 0, 0), "2"}, {"r3", d(3, 0, 0), d(20, 0, 0), "3"}},
			events:      []ev{{at: d(5, 12, 0), qty: 10}, {at: d(15, 12, 0), qty: 10}, {at: d(25, 12, 0), qty: 10}},
			want:        []string{"r1:1000:10", "r2:2000:10", "r3:3000:10"},
			wantPeriods: []period{{cycle, d(10, 0, 0)}, {d(10, 0, 0), d(20, 0, 0)}, {d(20, 0, 0), ended}},
		},
		{
			name: "issues one invoice per event at its rate without repricing the earlier fee", line: "260-283",
			changes:     []change{{"r2", d(5, 0, 0), d(15, 0, 0), "2"}},
			events:      []ev{{at: d(10, 12, 0), qty: 80}, {at: d(20, 12, 0), qty: 40}, {at: d(25, 12, 0), qty: 30}},
			want:        []string{"r1:8000:80", "r2:8000:40", "r2:6000:30"},
			wantPeriods: []period{{cycle, d(15, 0, 0)}, {d(15, 0, 0), ended}, {d(15, 0, 0), ended}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			t.Logf("source: spec/scenarios/fees/advance_standard_rate_change_spec.rb:%s", c.line)
			first := c.first
			if first.IsZero() {
				first = cycle
			}
			rate := func(code string, from time.Time, amount string) products.RateInput {
				return products.RateInput{
					Code: code, EffectiveFrom: from, RateModel: catalog.ChargeModelStandard, BillingIntervalUnit: catalog.IntervalUnitMonth,
					Properties: catalog.MustProperties(`{"amount":"` + amount + `"}`),
				}
			}
			s := newAdvanceRates(t, rate("r1", first, "1"))
			for _, ch := range c.changes {
				s.travelTo(ch.added)
				_, err := s.cards.CreateRate(s.Ctx, s.OrgID(), refs.ByCode(s.card), rate(ch.code, ch.from, ch.amount))
				s.must(err)
			}
			if c.backdated {
				s.travelTo(d(25, 12, 0))
				_, err := s.cards.CreateRate(s.Ctx, s.OrgID(), refs.ByCode(s.card), rate("r3", d(12, 0, 0), "3"))
				if err == nil || !strings.Contains(err.Error(), catalog.CodeMustNotBeBeforeToday) {
					t.Errorf("backdated rate: got = %v, want = %s", err, catalog.CodeMustNotBeBeforeToday)
				}
			}
			before := len(s.segments(s.ct))
			for _, e := range c.events {
				received := e.received
				if received.IsZero() {
					received = e.at
				}
				s.travelTo(received)
				s.ingestAt(s.ct, s.metric.Code, e.at, "quantity", fmt.Sprint(e.qty))
			}
			fs := s.feesOf()
			var got []string
			var periods []period
			invs := map[core.InvoiceID]bool{}
			for _, f := range fs {
				got = append(got, s.describe(f))
				periods = append(periods, period{f.Properties.From, f.Properties.To})
				inv := s.Invoice(f.InvoiceID)
				if inv.Status != invoice.StatusFinalized || len(s.Fees(inv.ID)) != 1 {
					t.Errorf("invoice of %s: got = %s with %d fees, want = finalized with 1", s.describe(f), inv.Status, len(s.Fees(inv.ID)))
				}
				invs[inv.ID] = true
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("fees: got = %v, want = %v", got, c.want)
			}
			if !slices.EqualFunc(periods, c.wantPeriods, func(a, b period) bool { return a.from.Equal(b.from) && a.to.Equal(b.to) }) {
				t.Errorf("fee periods: got = %v, want = %v", periods, c.wantPeriods)
			}
			var contractInvs int
			for _, inv := range s.Invoices(s.cust.ID) {
				if inv.Type == invoice.TypeContract {
					contractInvs++
				}
			}
			if contractInvs != len(fs) || len(invs) != len(fs) {
				t.Errorf("contract invoices: got = %d (%d of the fees), want = %d", contractInvs, len(invs), len(fs))
			}
			// Pricing an event persists no segment.
			if got := len(s.segments(s.ct)); got != before {
				t.Errorf("segments: got = %d, want = %d", got, before)
			}
		})
	}
}
