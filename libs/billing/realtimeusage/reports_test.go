package realtimeusage_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/billing/realtimeusage"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/metering"
	"github.com/tanvoxyz/tanvo/libs/period"
)

// now is after every window the tests read.
var now = time.Date(2026, 8, 24, 12, 30, 0, 0, time.UTC)

// bucketEvents is the harness event store with the usage buckets of the
// definitions defined on it.
type bucketEvents struct {
	*billingtest.Events
	defs []metering.BucketDefinition
}

func (b *bucketEvents) ReadBuckets(ctx context.Context, r metering.BucketRead) ([]metering.BucketTotal, bool, error) {
	return b.MemoryStore.Buckets(b.defs...).ReadBuckets(ctx, r)
}

func (b *bucketEvents) DefineBuckets(_ context.Context, d metering.BucketDefinition) error {
	b.defs = append(b.defs, d)
	return nil
}

// fixture is a customer subscribed to a plan and to another plan.
type fixture struct {
	*billingtest.Harness
	events          *bucketEvents
	svc             *realtimeusage.Service
	customer        *customer.Customer
	plan, otherPlan *catalog.Plan
	sub, otherSub   *subscription.Subscription
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	h := billingtest.New(t, now)
	be := &bucketEvents{Events: h.Events}
	d := *h.Deps
	d.Events = be
	svc, err := realtimeusage.New(&d)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	f := &fixture{Harness: h, events: be, svc: svc, customer: h.Customer()}
	f.plan, f.otherPlan = h.Plan(period.Monthly, 0), h.Plan(period.Monthly, 0)
	f.sub = h.Subscription(f.customer, f.plan, billingtest.SubscribedAt(now.AddDate(0, -2, 0)))
	f.otherSub = h.Subscription(f.customer, f.otherPlan, billingtest.SubscribedAt(now.AddDate(0, -2, 0)))
	return f
}

// metric creates a metric of the aggregation on the field value, with a
// region filter.
func (f *fixture) metric(code string, agg catalog.AggregationType, opts ...func(*catalog.BillableMetric)) *catalog.BillableMetric {
	f.T.Helper()
	field := "value"
	if agg == catalog.AggregationTypeCount {
		field = ""
	}
	return f.Metric(code, agg, field, append([]func(*catalog.BillableMetric){func(m *catalog.BillableMetric) {
		m.Filters = []catalog.MetricFilter{{Key: "region", Values: []string{"eu", "us", "asia", "af", "oc", "sa", "an"}}}
	}}, opts...)...)
}

// charge creates a standard charge of m on p with a filter per region.
func (f *fixture) charge(p *catalog.Plan, m *catalog.BillableMetric, properties string, regions ...string) *catalog.Charge {
	f.T.Helper()
	return f.Charge(p, m, catalog.ChargeModelStandard, properties, func(c *catalog.Charge) {
		for _, r := range regions {
			c.Filters = append(c.Filters, billingtest.ChargeFilter(map[string][]string{"region": {r}}, `{"amount":"2"}`))
		}
	})
}

// day parses "2006-01-02 15:04" in UTC.
func day(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t
}

// on returns the instant hm ("15:04") of 2026-08-24, or a full
// "2006-01-02 15:04".
func on(hm string) time.Time {
	if len(hm) == 5 {
		hm = "2026-08-24 " + hm
	}
	return day(hm)
}

// event stores an event of the metric code on s at hm with the value and
// properties, ingested at ingested (hm when empty).
func (f *fixture) event(s *subscription.Subscription, code, hm, value string, props ...string) {
	f.T.Helper()
	f.ingested(s, code, hm, hm, value, props...)
}

func (f *fixture) ingested(s *subscription.Subscription, code, hm, ingested, value string, props ...string) {
	f.T.Helper()
	f.Clock.Set(on(ingested))
	defer f.Clock.Set(now)
	if value != "" {
		props = append(props, "value", value)
	}
	f.Event(s, code, on(hm), props...)
}

// run calls fn until the definitions it enqueues are defined, as the
// definition job would.
func run[T any](f *fixture, fn func() (T, error)) (T, error) {
	f.T.Helper()
	for range 4 {
		v, err := fn()
		if err != nil {
			return v, err
		}
		defined := false
		for _, j := range f.Store.TakeJobs() {
			if j.Kind != kernel.JobDefineUsageBuckets {
				continue
			}
			var args kernel.DefineUsageBucketsArgs
			if err := json.Unmarshal(j.Args, &args); err != nil {
				f.T.Fatalf("decode definition: %v", err)
			}
			if err := f.events.DefineBuckets(f.Ctx, args.Definition); err != nil {
				f.T.Fatalf("define: %v", err)
			}
			defined = true
		}
		if !defined {
			return v, nil
		}
	}
	f.T.Fatalf("definitions: got = still enqueued after 4 reads, want = defined")
	var zero T
	return zero, nil
}

// window is the hourly window of the metric report specs.
var window = realtimeusage.Filters{From: on("09:20"), To: on("11:05")}

// summary renders a report: its units, its dimensions (name=units, *
// marking the folded series) and its points (units(breakdown)).
func summary(r *realtimeusage.MetricReport) string {
	dims := make([]string, 0, len(r.Dimensions))
	for _, d := range r.Dimensions {
		mark := ""
		if d.Other {
			mark = "*"
		}
		dims = append(dims, mark+d.Name+"="+d.Units.String())
	}
	points := make([]string, 0, len(r.Points))
	for _, p := range r.Points {
		bd := make([]string, 0, len(p.Breakdown))
		for _, b := range p.Breakdown {
			bd = append(bd, b.Units.String())
		}
		points = append(points, p.Units.String()+"("+strings.Join(bd, ",")+")")
	}
	return fmt.Sprintf("units=%s dims=[%s] points=[%s]", r.Units, strings.Join(dims, " "), strings.Join(points, " "))
}

// key is the dimension key of a region filter, "" for the default.
func key(region string) string {
	if region == "" {
		return realtimeusage.Separator
	}
	return `{"region":["` + region + `"]}` + realtimeusage.Separator
}

const metricsSpec = "spec/services/realtime_usage/reports/billable_metrics_service_spec.rb:"

func TestMetricReports(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, source string
		// setup stores the catalog and events; it returns the keys read.
		setup func(f *fixture) []string
		want  []string
	}{
		{
			name: "merges filters on the same values in two plans, biggest first", source: metricsSpec + "61",
			setup: func(f *fixture) []string {
				m := f.metric("calls", catalog.AggregationTypeSum)
				f.charge(f.plan, m, `{"amount":"1"}`, "eu", "us")
				f.charge(f.otherPlan, m, `{"amount":"1"}`, "eu")
				f.event(f.sub, "calls", "09:30", "10", "region", "eu")
				f.event(f.otherSub, "calls", "10:15", "5", "region", "eu")
				f.event(f.sub, "calls", "10:30", "7", "region", "us")
				f.event(f.sub, "calls", "10:45", "1")
				return nil
			},
			want: []string{"units=23 dims=[eu=15 us=7 =1] points=[10(10,0,0) 13(5,7,1) 0(0,0,0)]"},
		},
		{
			name: "with dimension keys, only reports them", source: metricsSpec + "87",
			setup: func(f *fixture) []string {
				m := f.metric("calls", catalog.AggregationTypeSum)
				f.charge(f.plan, m, `{"amount":"1"}`, "eu", "us")
				f.event(f.sub, "calls", "09:30", "10", "region", "eu")
				f.event(f.sub, "calls", "10:30", "7", "region", "us")
				return []string{key("us")}
			},
			want: []string{"units=7 dims=[us=7] points=[0(0) 7(7) 0(0)]"},
		},
		{
			name: "splits on the values of pricing group keys", source: metricsSpec + "102",
			setup: func(f *fixture) []string {
				m := f.metric("calls", catalog.AggregationTypeSum)
				f.charge(f.plan, m, `{"amount":"1","pricing_group_keys":["gpu"]}`)
				f.event(f.sub, "calls", "09:30", "3", "gpu", "a100")
				f.event(f.sub, "calls", "09:45", "4", "gpu", "h100")
				return nil
			},
			want: []string{"units=7 dims=[h100=4 a100=3] points=[7(4,3) 0(0,0) 0(0,0)]"},
		},
		{
			name: "folds the tail into one series that keeps every period summing to its total", source: metricsSpec + "118",
			setup: func(f *fixture) []string {
				m := f.metric("calls", catalog.AggregationTypeSum)
				f.charge(f.plan, m, `{"amount":"1"}`, "eu", "us", "asia", "af", "oc", "sa", "an")
				for i, r := range []string{"eu", "us", "asia", "af", "oc", "sa"} {
					f.event(f.sub, "calls", "09:30", fmt.Sprint(12-i), "region", r)
				}
				f.event(f.sub, "calls", "10:30", "2", "region", "an")
				// source: spec/services/realtime_usage/reports/billable_metrics_service_spec.rb:135
				// Another metric does not fold.
				count := f.metric("count", catalog.AggregationTypeCount)
				f.charge(f.plan, count, `{"amount":"1"}`)
				for range 3 {
					f.event(f.sub, "count", "09:30", "")
				}
				return nil
			},
			want: []string{
				"units=59 dims=[eu=12 us=11 asia=10 af=9 oc=8 *=9] points=[57(12,11,10,9,8,7) 2(0,0,0,0,0,2) 0(0,0,0,0,0,0)]",
				"units=3 dims=[=3] points=[3(3) 0(0) 0(0)]",
			},
		},
		{
			name: "folds the sum of the real maxes of the tail", source: metricsSpec + "154",
			setup: func(f *fixture) []string {
				m := f.metric("calls", catalog.AggregationTypeMax)
				f.charge(f.plan, m, `{"amount":"1"}`, "eu", "us", "asia", "af", "oc", "sa", "an")
				f.charge(f.otherPlan, m, `{"amount":"1"}`, "sa")
				for i, r := range []string{"eu", "us", "asia", "af", "oc"} {
					f.event(f.sub, "calls", "09:30", fmt.Sprint(12-i), "region", r)
				}
				f.event(f.sub, "calls", "09:30", "4", "region", "sa")
				f.event(f.sub, "calls", "09:45", "1", "region", "sa")
				f.event(f.otherSub, "calls", "10:30", "3", "region", "sa")
				f.event(f.sub, "calls", "10:30", "2", "region", "an")
				return nil
			},
			want: []string{"units=59 dims=[eu=12 us=11 asia=10 af=9 oc=8 *=9] points=[54(12,11,10,9,8,4) 5(0,0,0,0,0,5) 0(0,0,0,0,0,0)]"},
		},
		{
			name: "answers every metric the buckets serve, in order, and leaves the others out", source: metricsSpec + "175",
			setup: func(f *fixture) []string {
				m := f.metric("calls", catalog.AggregationTypeSum)
				f.charge(f.plan, m, `{"amount":"1"}`)
				count := f.metric("count", catalog.AggregationTypeCount)
				f.charge(f.plan, count, `{"amount":"1"}`)
				unique := f.metric("unique", catalog.AggregationTypeUniqueCount)
				f.charge(f.plan, unique, `{"amount":"1"}`)
				f.event(f.sub, "calls", "09:30", "10")
				for range 3 {
					f.event(f.sub, "count", "09:30", "")
				}
				f.event(f.sub, "unique", "09:30", "a")
				return nil
			},
			want: []string{"units=10 dims=[=10] points=[10(10) 0(0) 0(0)]", "units=3 dims=[=3] points=[3(3) 0(0) 0(0)]"},
		},
		{
			name: "aggregates sum, max and latest metrics read together each as its metric does", source: metricsSpec + "197",
			setup: func(f *fixture) []string {
				for _, m := range []struct {
					code string
					agg  catalog.AggregationType
				}{{"a_sum", catalog.AggregationTypeSum}, {"b_max", catalog.AggregationTypeMax}, {"c_latest", catalog.AggregationTypeLatest}} {
					f.charge(f.plan, f.metric(m.code, m.agg), `{"amount":"1"}`)
					f.event(f.sub, m.code, "09:30", "4")
					f.event(f.sub, m.code, "09:45", "2")
					f.event(f.sub, m.code, "10:15", "3")
				}
				return nil
			},
			want: []string{
				"units=9 dims=[=9] points=[6(6) 3(3) 0(0)]",
				"units=4 dims=[=4] points=[4(4) 3(3) 0(0)]",
				"units=3 dims=[=3] points=[2(2) 3(3) 0(0)]",
			},
		},
		{
			name: "counts the usage of a plan charging the metric twice once", source: metricsSpec + "212",
			setup: func(f *fixture) []string {
				m := f.metric("calls", catalog.AggregationTypeSum)
				f.charge(f.plan, m, `{"amount":"1"}`)
				f.charge(f.plan, m, `{"amount":"2"}`)
				f.event(f.sub, "calls", "09:30", "10")
				return nil
			},
			want: []string{"units=10 dims=[=10] points=[10(10) 0(0) 0(0)]"},
		},
		{
			name: "reads the charge splitting the usage the finest, once", source: metricsSpec + "227",
			setup: func(f *fixture) []string {
				m := f.metric("calls", catalog.AggregationTypeSum)
				f.charge(f.plan, m, `{"amount":"1"}`)
				f.charge(f.plan, m, `{"amount":"1"}`, "eu")
				f.event(f.sub, "calls", "09:30", "6", "region", "eu")
				f.event(f.sub, "calls", "09:30", "4")
				return nil
			},
			want: []string{"units=10 dims=[eu=6 =4] points=[10(6,4) 0(0,0) 0(0,0)]"},
		},
		{
			name: "filters the usage of the charge read on dimension keys", source: metricsSpec + "238",
			setup: func(f *fixture) []string {
				m := f.metric("calls", catalog.AggregationTypeSum)
				f.charge(f.plan, m, `{"amount":"1"}`)
				f.charge(f.plan, m, `{"amount":"1"}`, "eu")
				f.event(f.sub, "calls", "09:30", "6", "region", "eu")
				f.event(f.sub, "calls", "09:30", "4")
				return []string{key("")}
			},
			want: []string{"units=4 dims=[=4] points=[4(4) 0(0) 0(0)]"},
		},
		{
			// Tanvo reads a subscription with the charge of the plan of its
			// latest record, where lago keeps the charges of every bucket.
			name: "keeps the usage of a subscription whose plan changes in the window", source: metricsSpec + "252",
			setup: func(f *fixture) []string {
				m := f.metric("calls", catalog.AggregationTypeSum)
				f.charge(f.plan, m, `{"amount":"1"}`, "eu")
				upgraded := f.Plan(period.Monthly, 0)
				f.charge(upgraded, m, `{"amount":"1"}`)
				f.event(f.sub, "calls", "09:30", "10", "region", "eu")
				f.UpdateSubscription(f.sub, func(s *subscription.Subscription) { s.Status = subscription.StatusTerminated })
				f.Clock.Advance(time.Second)
				next := f.Subscription(f.customer, upgraded, func(s *subscription.Subscription) { s.ExternalID = f.sub.ExternalID })
				f.event(next, "calls", "10:30", "5")
				return nil
			},
			want: []string{"units=15 dims=[=15] points=[10(10) 5(5) 0(0)]"},
		},
		{
			name: "leaves a recurring metric out", source: metricsSpec + "272",
			setup: func(f *fixture) []string {
				m := f.metric("calls", catalog.AggregationTypeSum, func(m *catalog.BillableMetric) { m.Recurring = true })
				f.charge(f.plan, m, `{"amount":"1"}`)
				f.event(f.sub, "calls", "09:30", "10")
				return nil
			},
		},
		{
			name: "reads every subscription on its max and adds the subscriptions up", source: metricsSpec + "287",
			setup: func(f *fixture) []string {
				m := f.metric("calls", catalog.AggregationTypeMax)
				f.charge(f.plan, m, `{"amount":"1"}`)
				f.charge(f.otherPlan, m, `{"amount":"1"}`)
				f.event(f.sub, "calls", "09:30", "4")
				f.event(f.sub, "calls", "09:45", "9")
				f.event(f.sub, "calls", "10:15", "6")
				f.event(f.otherSub, "calls", "10:30", "5")
				return nil
			},
			want: []string{"units=14 dims=[=14] points=[9(9) 11(11) 0(0)]"},
		},
		{
			name: "reads every subscription on its latest value and adds the subscriptions up", source: metricsSpec + "305",
			setup: func(f *fixture) []string {
				m := f.metric("calls", catalog.AggregationTypeLatest)
				f.charge(f.plan, m, `{"amount":"1"}`)
				f.charge(f.otherPlan, m, `{"amount":"1"}`)
				f.event(f.sub, "calls", "09:30", "4")
				f.event(f.sub, "calls", "09:45", "2")
				f.event(f.sub, "calls", "10:15", "7")
				f.event(f.otherSub, "calls", "10:30", "5")
				return nil
			},
			want: []string{"units=12 dims=[=12] points=[2(2) 12(12) 0(0)]"},
		},
		{
			name: "reports empty periods without usage", source: metricsSpec + "317",
			setup: func(f *fixture) []string {
				f.charge(f.plan, f.metric("calls", catalog.AggregationTypeSum), `{"amount":"1"}`)
				return nil
			},
			want: []string{"units=0 dims=[] points=[0() 0() 0()]"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			keys := tt.setup(f)
			var got []string
			if keys == nil {
				page, err := run(f, func() (*realtimeusage.MetricsPage, error) { return f.svc.Metrics(f.Ctx, f.OrgID(), window, 0, 0) })
				if err != nil {
					t.Fatalf("%s: Metrics() error = %v", tt.source, err)
				}
				if page.TotalCount != len(tt.want) {
					t.Errorf("%s: total count got = %d, want = %d", tt.source, page.TotalCount, len(tt.want))
				}
				for _, r := range page.Reports {
					got = append(got, summary(r))
					if r.Granularity != realtimeusage.GranularityHour {
						t.Errorf("%s: granularity got = %s, want = hour", tt.source, r.Granularity)
					}
				}
			} else {
				r, err := run(f, func() (*realtimeusage.MetricReport, error) {
					return f.svc.Metric(f.Ctx, f.OrgID(), "calls", window, keys)
				})
				if err != nil {
					t.Fatalf("%s: Metric() error = %v", tt.source, err)
				}
				got = append(got, summary(r))
			}
			if g, w := strings.Join(got, "\n"), strings.Join(tt.want, "\n"); g != w {
				t.Errorf("%s: reports\ngot  = %s\nwant = %s", tt.source, g, w)
			}
		})
	}
}

// The dimensions carry their key, name and values, and every period breaks
// down in the order of the dimensions.
//
// source: spec/services/realtime_usage/reports/billable_metrics_service_spec.rb:61-78
func TestMetricReportDimensions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	m := f.metric("calls", catalog.AggregationTypeSum)
	f.charge(f.plan, m, `{"amount":"1"}`, "eu", "us")
	f.event(f.sub, "calls", "09:30", "10", "region", "eu")
	f.event(f.sub, "calls", "10:30", "7", "region", "us")
	f.event(f.sub, "calls", "10:45", "1")
	r, err := run(f, func() (*realtimeusage.MetricReport, error) {
		return f.svc.Metric(f.Ctx, f.OrgID(), "calls", window, nil)
	})
	if err != nil {
		t.Fatalf("Metric() error = %v", err)
	}
	var got []string
	for _, d := range r.Dimensions {
		got = append(got, fmt.Sprintf("%q %q %v", d.Key, d.Name, d.Values))
	}
	want := []string{
		fmt.Sprintf("%q %q map[region:[eu]]", key("eu"), "eu"),
		fmt.Sprintf("%q %q map[region:[us]]", key("us"), "us"),
		fmt.Sprintf("%q %q map[]", key(""), ""),
	}
	if g, w := strings.Join(got, "; "), strings.Join(want, "; "); g != w {
		t.Errorf("dimensions got = %s, want = %s", g, w)
	}
	for _, p := range r.Points {
		for i, b := range p.Breakdown {
			if b.DimensionKey != r.Dimensions[i].Key {
				t.Errorf("breakdown key got = %q, want = %q", b.DimensionKey, r.Dimensions[i].Key)
			}
		}
	}
	if r.Metric.ID != m.ID {
		t.Errorf("metric got = %s, want = %s", r.Metric.ID, m.ID)
	}
	// The buckets are defined on the first reads only.
	defined := len(f.events.defs)
	if _, err := run(f, func() (*realtimeusage.MetricReport, error) {
		return f.svc.Metric(f.Ctx, f.OrgID(), "calls", window, nil)
	}); err != nil {
		t.Fatalf("Metric() again: error = %v", err)
	}
	if got := len(f.events.defs); got != defined {
		t.Errorf("definitions got = %d, want = %d", got, defined)
	}
}

const eventsSpec = "spec/services/realtime_usage/reports/events_service_spec.rb:"

func TestEventsReport(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, source string
		setup        func(f *fixture, m *catalog.BillableMetric, filters *realtimeusage.Filters)
		count        int64
		points       string
		last         string
	}{
		{
			name: "counts the events of every period of the window", source: eventsSpec + "41",
			setup: func(*fixture, *catalog.BillableMetric, *realtimeusage.Filters) {}, count: 9, points: "[6 0 3 0]", last: "2026-08-24 11:15",
		},
		{
			name: "counts the events of two charges of the same metric once", source: eventsSpec + "55",
			setup: func(f *fixture, m *catalog.BillableMetric, _ *realtimeusage.Filters) {
				f.charge(f.plan, m, `{"amount":"2"}`)
			},
			count: 9, points: "[6 0 3 0]", last: "2026-08-24 11:15",
		},
		{
			name: "has no last ingestion without buckets in the window", source: eventsSpec + "62",
			setup: func(_ *fixture, _ *catalog.BillableMetric, filters *realtimeusage.Filters) {
				filters.From, filters.To = on("2026-08-25 09:00"), on("2026-08-25 10:00")
			},
			points: "[0]",
		},
		{
			name: "only counts the events of a customer", source: eventsSpec + "71",
			setup: func(f *fixture, _ *catalog.BillableMetric, filters *realtimeusage.Filters) {
				other := f.Subscription(f.Customer(), f.plan)
				f.event(other, "calls", "10:00", "")
				filters.ExternalCustomerID = f.customer.ExternalID
			},
			count: 9, points: "[6 0 3 0]", last: "2026-08-24 11:15",
		},
		{
			name: "still counts the events of a deleted customer", source: eventsSpec + "76",
			setup: func(f *fixture, _ *catalog.BillableMetric, filters *realtimeusage.Filters) {
				other := f.Subscription(f.Customer(), f.plan)
				f.event(other, "calls", "10:00", "")
				f.UpdateCustomer(f.customer, func(c *customer.Customer) { c.DeletedAt = new(now) })
				filters.ExternalCustomerID = f.customer.ExternalID
			},
			count: 9, points: "[6 0 3 0]", last: "2026-08-24 11:15",
		},
		{
			name: "only counts the events of a subscription, not those of the customer's other subscriptions", source: eventsSpec + "86",
			setup: func(f *fixture, _ *catalog.BillableMetric, filters *realtimeusage.Filters) {
				f.event(f.otherSub, "calls", "10:00", "")
				filters.ExternalSubscriptionID = f.sub.ExternalID
			},
			count: 9, points: "[6 0 3 0]", last: "2026-08-24 11:15",
		},
		{
			name: "counts the events of every subscription", source: eventsSpec + "41",
			setup: func(f *fixture, _ *catalog.BillableMetric, _ *realtimeusage.Filters) {
				f.event(f.otherSub, "calls", "10:00", "")
			},
			count: 10, points: "[6 1 3 0]", last: "2026-08-24 11:15",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			m := f.metric("calls", catalog.AggregationTypeCount)
			f.charge(f.plan, m, `{"amount":"1"}`)
			f.charge(f.otherPlan, m, `{"amount":"1"}`)
			for range 4 {
				f.event(f.sub, "calls", "09:30", "")
			}
			for range 2 {
				f.ingested(f.sub, "calls", "09:45", "09:46", "")
			}
			for range 3 {
				f.event(f.sub, "calls", "11:15", "")
			}
			// Past the end of the window.
			f.event(f.sub, "calls", "12:15", "")
			filters := realtimeusage.Filters{From: on("09:20"), To: on("12:05")}
			tt.setup(f, m, &filters)
			r, err := run(f, func() (*realtimeusage.EventsReport, error) { return f.svc.Events(f.Ctx, f.OrgID(), filters) })
			if err != nil {
				t.Fatalf("%s: Events() error = %v", tt.source, err)
			}
			if r.EventsCount != tt.count {
				t.Errorf("%s: events count got = %d, want = %d", tt.source, r.EventsCount, tt.count)
			}
			counts := make([]int64, 0, len(r.Points))
			for _, p := range r.Points {
				counts = append(counts, p.EventsCount)
			}
			if got := fmt.Sprint(counts); got != tt.points {
				t.Errorf("%s: points got = %s, want = %s", tt.source, got, tt.points)
			}
			switch {
			case tt.last == "" && r.LastIngestedAt != nil:
				t.Errorf("%s: last ingested at got = %s, want = none", tt.source, r.LastIngestedAt)
			case tt.last != "" && (r.LastIngestedAt == nil || !r.LastIngestedAt.Equal(on(tt.last))):
				t.Errorf("%s: last ingested at got = %v, want = %s", tt.source, r.LastIngestedAt, tt.last)
			}
			if r.Granularity != realtimeusage.GranularityHour || r.Location != time.UTC {
				t.Errorf("%s: span got = %s %s, want = hour UTC", tt.source, r.Granularity, r.Location)
			}
		})
	}
}

// models stores the events of the dimensions and dimension names specs: a
// count metric charged per model.
func models(f *fixture) {
	f.T.Helper()
	m := f.Metric("tokens", catalog.AggregationTypeCount, "")
	f.Charge(f.plan, m, catalog.ChargeModelStandard, `{"amount":"1","pricing_group_keys":["model"]}`)
	for _, e := range []struct {
		at, model string
		n         int
	}{
		{"2026-07-26 09:30", "haiku", 50},
		{"2026-08-22 09:30", "opus", 10},
		{"2026-08-24 10:30", "opus", 3},
		{"2026-08-23 09:30", "sonnet", 7},
		{"2026-08-24 09:30", "haiku", 2},
	} {
		for range e.n {
			f.event(f.sub, "tokens", e.at, "", "model", e.model)
		}
	}
}

var days = realtimeusage.Filters{From: on("2026-08-21 09:00"), To: on("2026-08-24 11:05")}

// source: spec/services/realtime_usage/reports/dimensions_service_spec.rb
func TestDimensions(t *testing.T) {
	t.Parallel()
	const src = "spec/services/realtime_usage/reports/dimensions_service_spec.rb:"
	tests := []struct {
		name, source string
		offset       int
		want         string
	}{
		{"pages through every dimension, biggest first, with its units per day", src + "37", 0, "opus=13[0 10 0 3] sonnet=7[0 0 7 0]"},
		{"returns the tail on the next page", src + "48", 2, "haiku=2[0 0 0 2]"},
		{"returns no dimension past the last page and still counts them", src + "55", 4, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			models(f)
			page, err := run(f, func() (*realtimeusage.DimensionsPage, error) {
				return f.svc.Dimensions(f.Ctx, f.OrgID(), "tokens", days, nil, tt.offset, 2)
			})
			if err != nil {
				t.Fatalf("%s: Dimensions() error = %v", tt.source, err)
			}
			if page.TotalCount != 3 || page.Granularity != realtimeusage.GranularityDay {
				t.Errorf("%s: page got = %d %s, want = 3 day", tt.source, page.TotalCount, page.Granularity)
			}
			var rows []string
			for _, r := range page.Rows {
				var units []string
				for _, p := range r.Points {
					units = append(units, p.Units.String())
				}
				rows = append(rows, r.Name+"="+r.Units.String()+"["+strings.Join(units, " ")+"]")
				if got, want := r.Points[0].Time, on("2026-08-21 00:00"); !got.Equal(want) {
					t.Errorf("%s: first day got = %s, want = %s", tt.source, got, want)
				}
			}
			if got := strings.Join(rows, " "); got != tt.want {
				t.Errorf("%s: rows got = %s, want = %s", tt.source, got, tt.want)
			}
		})
	}
}

// source: spec/services/realtime_usage/reports/dimension_names_service_spec.rb
func TestDimensionNames(t *testing.T) {
	t.Parallel()
	const src = "spec/services/realtime_usage/reports/dimension_names_service_spec.rb:"
	tests := []struct {
		name, source string
		filters      realtimeusage.Filters
		limit        int
		want         string
	}{
		{"lists the biggest dimensions of the window", src + "38", days, 2, `opus "\x1f{\"model\":\"opus\"}"; sonnet "\x1f{\"model\":\"sonnet\"}"`},
		{"reads the longest window without a start", src + "47", realtimeusage.Filters{}, 0, `haiku "\x1f{\"model\":\"haiku\"}"; opus "\x1f{\"model\":\"opus\"}"; sonnet "\x1f{\"model\":\"sonnet\"}"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			models(f)
			names, err := run(f, func() ([]realtimeusage.Dimension, error) {
				return f.svc.DimensionNames(f.Ctx, f.OrgID(), "tokens", tt.filters, tt.limit)
			})
			if err != nil {
				t.Fatalf("%s: DimensionNames() error = %v", tt.source, err)
			}
			got := make([]string, 0, len(names))
			for _, d := range names {
				got = append(got, fmt.Sprintf("%s %q", d.Name, d.Key))
			}
			if g := strings.Join(got, "; "); g != tt.want {
				t.Errorf("%s: names got = %s, want = %s", tt.source, g, tt.want)
			}
		})
	}
}

// The per-metric reports validate the metric, then the window, then the
// metric's aggregation, then the dimension keys.
func TestReportErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, source string
		metric       func(f *fixture) string
		filters      realtimeusage.Filters
		keys         []string
		field, code  string
		notFound     bool
	}{
		{
			name: "fails on the folded series as a dimension key", source: metricsSpec + "263",
			metric: func(f *fixture) string { return f.metric("calls", catalog.AggregationTypeSum).Code },
			keys:   []string{realtimeusage.OtherKey}, field: "dimension_keys", code: realtimeusage.CodeInvalidDimensionKey,
		},
		{
			name: "fails on a metric the buckets do not serve", source: "spec/services/realtime_usage/reports/dimensions_service_spec.rb:72",
			metric: func(f *fixture) string { return f.metric("calls", catalog.AggregationTypeUniqueCount).Code },
			field:  "billable_metric_code", code: realtimeusage.CodeUnsupportedAggregationType,
		},
		{
			name: "fails on a recurring metric", source: "spec/services/realtime_usage/reports/dimensions_service_spec.rb:78",
			metric: func(f *fixture) string {
				return f.metric("calls", catalog.AggregationTypeSum, func(m *catalog.BillableMetric) { m.Recurring = true }).Code
			},
			field: "billable_metric_code", code: realtimeusage.CodeUnsupportedAggregationType,
		},
		{
			name: "fails on an invalid window", source: "spec/services/realtime_usage/reports/window_spec.rb:87",
			metric:  func(f *fixture) string { return f.metric("calls", catalog.AggregationTypeUniqueCount).Code },
			filters: realtimeusage.Filters{From: on("09:20"), To: on("08:20")}, field: "from", code: realtimeusage.CodeInvalidWindow,
		},
		{
			name: "fails on an unknown metric", source: "app/services/realtime_usage/reports/base_service.rb",
			metric: func(*fixture) string { return "unknown" }, notFound: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			code := tt.metric(f)
			if tt.filters.From.IsZero() {
				tt.filters = window
			}
			calls := map[string]func() error{
				"Metric": func() error {
					_, err := f.svc.Metric(f.Ctx, f.OrgID(), code, tt.filters, tt.keys)
					return err
				},
				"Dimensions": func() error {
					_, err := f.svc.Dimensions(f.Ctx, f.OrgID(), code, tt.filters, tt.keys, 0, 0)
					return err
				},
			}
			if tt.keys == nil {
				calls["DimensionNames"] = func() error {
					_, err := f.svc.DimensionNames(f.Ctx, f.OrgID(), code, tt.filters, 0)
					return err
				}
			}
			for name, call := range calls {
				err := call()
				if tt.notFound {
					if !errors.Is(err, core.ErrNotFound) {
						t.Errorf("%s: %s() error got = %v, want = not found", tt.source, name, err)
					}
					continue
				}
				var ve *core.ValidationError
				if !errors.As(err, &ve) || !ve.Has(tt.field, tt.code) {
					t.Errorf("%s: %s() error got = %v, want = %s %s", tt.source, name, err, tt.field, tt.code)
				}
			}
		})
	}
}

// An event store without usage buckets cannot answer the reports.
//
// source: spec/services/realtime_usage/reports/billable_metrics_service_spec.rb:326
func TestReportsUnavailable(t *testing.T) {
	t.Parallel()
	h := billingtest.New(t, now)
	d := *h.Deps
	d.Events = struct{ metering.Store }{h.Events}
	svc, err := realtimeusage.New(&d)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	h.Metric("calls", catalog.AggregationTypeCount, "")
	if _, err := svc.Events(h.Ctx, h.OrgID(), window); !errors.Is(err, realtimeusage.ErrUnavailable) {
		t.Errorf("Events() error got = %v, want = %v", err, realtimeusage.ErrUnavailable)
	}
	if _, err := svc.Metrics(h.Ctx, h.OrgID(), window, 0, 0); !errors.Is(err, realtimeusage.ErrUnavailable) {
		t.Errorf("Metrics() error got = %v, want = %v", err, realtimeusage.ErrUnavailable)
	}
	if _, err := svc.Metric(h.Ctx, h.OrgID(), "calls", window, nil); !errors.Is(err, realtimeusage.ErrUnavailable) {
		t.Errorf("Metric() error got = %v, want = %v", err, realtimeusage.ErrUnavailable)
	}
}
