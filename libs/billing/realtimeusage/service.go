package realtimeusage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/metering"
	"github.com/tanvoxyz/tanvo/libs/money"
	"github.com/tanvoxyz/tanvo/libs/pricing"
)

// ResourceBillableMetric is the resource of the not-found error of a
// report on one metric.
const ResourceBillableMetric = "billable_metric"

// subscriptionBatch is the number of external subscriptions loaded by one
// repository call.
const subscriptionBatch = 1000

// ErrUnavailable is a report on an event store without usage buckets
// (lago forbidden_failure: real-time usage not enabled).
var ErrUnavailable = errors.New("realtimeusage: real-time usage unavailable")

// ServedAggregations are the aggregation types the reports answer: those
// the usage buckets recompose ([metering.BucketAggregations]).
var ServedAggregations = []catalog.AggregationType{
	catalog.AggregationTypeCount, catalog.AggregationTypeSum, catalog.AggregationTypeMax, catalog.AggregationTypeLatest,
}

// Served reports whether the reports answer the metric: a served
// aggregation, not recurring (the buckets leave recurring metrics out).
//
// source: app/services/realtime_usage/reports/base_service.rb:19-22
func Served(m *catalog.BillableMetric) bool {
	return slices.Contains(ServedAggregations, m.AggregationType) && !m.Recurring
}

// Service answers the real-time usage reports. It uses d.Tx, d.Clock and
// d.Events, which must be a [metering.BucketReader]; a
// [kernel.BucketDefiner] gets the definitions the reports miss enqueued.
type Service struct {
	d *kernel.Deps
}

// New returns the service over d. It fails when a dependency the service
// uses is nil.
func New(d *kernel.Deps) (*Service, error) {
	switch {
	case d == nil, d.Tx == nil:
		return nil, fmt.Errorf("%w: Tx", kernel.ErrMissingDependency)
	case d.Clock == nil:
		return nil, fmt.Errorf("%w: Clock", kernel.ErrMissingDependency)
	case d.Events == nil:
		return nil, fmt.Errorf("%w: Events", kernel.ErrMissingDependency)
	}
	return &Service{d: d}, nil
}

// Filters are the filters every report shares.
type Filters struct {
	// ExternalCustomerID keeps the subscriptions of the customers with
	// that external ID, deleted or not: deleted customers keep their
	// buckets.
	ExternalCustomerID string
	// ExternalSubscriptionID keeps the subscriptions with that external
	// ID, of any status.
	ExternalSubscriptionID string
	// From and To bound the window (see [NewWindow]).
	From, To time.Time
}

// reader returns the bucket reader of the event store.
func (s *Service) reader() (metering.BucketReader, error) {
	r, ok := s.d.Events.(metering.BucketReader)
	if !ok {
		return nil, fmt.Errorf("event store without usage buckets: %w", ErrUnavailable)
	}
	return r, nil
}

// window returns the window of f in the organization's time zone, or the
// validation error of an invalid one.
func (s *Service) window(ctx context.Context, org core.OrganizationID, f Filters, longest bool) (Window, error) {
	var loc *time.Location
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		be, err := r.BillingEntities.GetDefault(ctx, org)
		if err != nil {
			return fmt.Errorf("load default billing entity: %w", err)
		}
		loc = be.Timezone
		return nil
	})
	if err != nil {
		return Window{}, err
	}
	now := s.d.Now()
	if longest && f.From.IsZero() {
		f.From = LongestFrom(f.To, now, loc)
	}
	w := NewWindow(f.From, f.To, now, loc)
	if field, code := w.Errors(); field != "" {
		var v core.Validator
		v.Add(field, code)
		return Window{}, v.Err()
	}
	return w, nil
}

// served returns the organization's metrics the reports answer, by name
// then ID.
//
// source: app/queries/realtime_usage/billable_metrics_query.rb:10-17
func (s *Service) served(ctx context.Context, org core.OrganizationID) ([]*catalog.BillableMetric, error) {
	var out []*catalog.BillableMetric
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		recurring := false
		var err error
		out, err = kernel.All(func(page core.PageRequest) (core.Page[*catalog.BillableMetric], error) {
			return r.Metrics.List(ctx, org, catalog.MetricListFilter{AggregationTypes: ServedAggregations, Recurring: &recurring}, page)
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list served metrics: %w", err)
	}
	slices.SortFunc(out, func(a, b *catalog.BillableMetric) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID.String(), b.ID.String()))
	})
	return out, nil
}

// metric returns the metric with code, served or not, or
// core.NotFound(ResourceBillableMetric).
func (s *Service) metric(ctx context.Context, org core.OrganizationID, code string) (*catalog.BillableMetric, error) {
	var m *catalog.BillableMetric
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		var err error
		m, err = r.Metrics.GetByCode(ctx, org, code)
		if errors.Is(err, core.ErrNotFound) {
			return core.NotFound(ResourceBillableMetric)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return m, nil
}

// checkServed returns the validation error of a report on a metric the
// buckets do not serve.
//
// source: app/services/realtime_usage/reports/base_service.rb:35-39
func checkServed(m *catalog.BillableMetric) error {
	if Served(m) {
		return nil
	}
	var v core.Validator
	v.Add("billable_metric_code", CodeUnsupportedAggregationType)
	return v.Err()
}

// checkKeys returns the validation error of dimension keys naming the
// folded series, which names no usage a filter could select.
//
// source: app/services/realtime_usage/reports/base_service.rb:41-46
func checkKeys(keys []string) error {
	if !slices.Contains(keys, OtherKey) {
		return nil
	}
	var v core.Validator
	v.Add("dimension_keys", CodeInvalidDimensionKey)
	return v.Err()
}

// readSeries is one charge filter (or the charge default) of the charge a
// metric is read on: the events it selects and the keys it groups them on.
type readSeries struct {
	part   string
	filter metering.Filter
	by     []string
}

// readCharge is the charge the usage of a metric is read on for some
// subscriptions.
type readCharge struct {
	charge *catalog.Charge
	series []readSeries
	subs   []string
}

// keys returns every key the series of the charge group on.
func (c *readCharge) keys() []string {
	var out []string
	for _, s := range c.series {
		out = append(out, s.by...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// metricScope is what the reports read of a metric: its query, and the
// charges its subscriptions with usage in the window are read on.
type metricScope struct {
	metric  *catalog.BillableMetric
	query   metering.Query
	charges []*readCharge
}

// subscriptions returns the external subscriptions of the read.
func (m *metricScope) subscriptions() []string {
	var out []string
	for _, c := range m.charges {
		out = append(out, c.subs...)
	}
	return out
}

// scope returns what the reports read of the metric m over w: the
// subscriptions with usage, filtered by f, each read on the charge of the
// plan of its latest record that the buckets serve and splits the usage
// the finest. A subscription whose plan has no such charge is left out, as
// lago's stream writes the buckets of served charges only. ok is false
// when no definition covers the metric yet, whose definition is then
// enqueued.
//
// source: app/services/realtime_usage/reports/base_service.rb:47-75, 159-176
func (s *Service) scope(ctx context.Context, org core.OrganizationID, w Window, f Filters, m *catalog.BillableMetric) (*metricScope, bool, error) {
	reader, err := s.reader()
	if err != nil {
		return nil, false, err
	}
	mm := kernel.MeteringMetric(m)
	metricF := kernel.MeteringMetricFilters(m)
	q := metering.Query{OrganizationID: org.String(), Code: m.Code}
	if m.AggregationType != catalog.AggregationTypeCount {
		q.Numeric, q.Property = true, mm.FieldName
	}
	read := metering.BucketRead{Query: metering.Query{OrganizationID: q.OrganizationID, Code: q.Code}, From: w.Start(), To: w.End(), BySubscription: true}
	if f.ExternalSubscriptionID != "" {
		read.Subscriptions = []string{f.ExternalSubscriptionID}
	} else {
		read.AllSubscriptions = true
	}
	totals, ok, err := reader.ReadBuckets(ctx, read)
	if err != nil {
		return nil, false, fmt.Errorf("read buckets of %s: %w", m.Code, err)
	}
	if !ok {
		return nil, false, s.define(ctx, org, metering.BucketDefinitionFor(org.String(), mm, metricF))
	}
	var external []string
	for _, t := range totals {
		external = append(external, t.SubscriptionID)
	}
	slices.Sort(external)
	external = slices.Compact(external)
	out := &metricScope{metric: m, query: q}
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		latest := map[string]*subscription.Subscription{}
		for batch := range slices.Chunk(external, subscriptionBatch) {
			subs, err := r.Subscriptions.ListByExternalIDs(ctx, org, batch, f.ExternalCustomerID)
			if err != nil {
				return err
			}
			for _, sub := range subs {
				if cur, ok := latest[sub.ExternalID]; !ok || sub.CreatedAt.After(cur.CreatedAt) ||
					sub.CreatedAt.Equal(cur.CreatedAt) && sub.ID.String() > cur.ID.String() {
					latest[sub.ExternalID] = sub
				}
			}
		}
		byPlan := map[core.PlanID]*readCharge{}
		byCharge := map[core.ChargeID]*readCharge{}
		for _, ext := range external {
			sub, ok := latest[ext]
			if !ok || sub.PlanID.IsZero() {
				continue
			}
			rc, seen := byPlan[sub.PlanID]
			if !seen {
				charges, err := r.Charges.ListByPlan(ctx, org, sub.PlanID)
				if err != nil {
					return fmt.Errorf("load charges of plan %s: %w", sub.PlanID, err)
				}
				if rc, err = readChargeOf(m, mm, metricF, charges); err != nil {
					return err
				}
				if rc != nil {
					if prev, ok := byCharge[rc.charge.ID]; ok {
						rc = prev
					} else {
						byCharge[rc.charge.ID] = rc
						out.charges = append(out.charges, rc)
					}
				}
				byPlan[sub.PlanID] = rc
			}
			if rc != nil {
				rc.subs = append(rc.subs, ext)
			}
		}
		return nil
	})
	if err != nil {
		return nil, false, fmt.Errorf("subscriptions of %s: %w", m.Code, err)
	}
	return out, true, nil
}

// readChargeOf returns the charge, among charges, the usage of the metric
// m is read on: a charge of m the buckets serve, with the most dimensions
// (filters with values, then pricing group keys), then the smallest ID;
// nil without one. Lago counts the distinct dimensions each charge wrote
// in the window; Tanvo's buckets are not per charge, so the charge's
// declared filters and keys rank it.
//
// source: app/services/realtime_usage/reports/base_service.rb:163-176
func readChargeOf(m *catalog.BillableMetric, mm metering.Metric, metricF []metering.MetricFilter, charges []*catalog.Charge) (*readCharge, error) {
	var (
		best         *readCharge
		bestF, bestK int
	)
	for _, c := range charges {
		if c.BillableMetricID != m.ID || !metering.BucketServable(mm, metering.BucketCharge{
			ChargeModel: string(c.ChargeModel), PayInAdvance: c.PayInAdvance, Prorated: c.Prorated, AcceptsTargetWallet: c.AcceptsTargetWallet,
		}) {
			continue
		}
		rc, err := seriesOf(c, metricF)
		if err != nil {
			return nil, err
		}
		nf, nk := len(rc.series)-1, len(rc.keys())
		if best == nil || cmp.Or(cmp.Compare(nf, bestF), cmp.Compare(nk, bestK), cmp.Compare(best.charge.ID.String(), c.ID.String())) > 0 {
			best, bestF, bestK = rc, nf, nk
		}
	}
	return best, nil
}

// seriesOf returns the charge c with its series: each filter with values,
// then the charge default, grouped on their pricing group keys.
func seriesOf(c *catalog.Charge, metricF []metering.MetricFilter) (*readCharge, error) {
	filters := kernel.MeteringChargeFilters(c)
	rc := &readCharge{charge: c}
	for i := range c.Filters {
		f := &c.Filters[i]
		if len(f.Values) == 0 {
			continue
		}
		scope, err := metering.ChargeFilterScope(filters, metricF, f.ID.String())
		if err != nil {
			return nil, fmt.Errorf("scope of charge filter %s: %w", f.ID, err)
		}
		by, err := groupKeys(c, f.Properties)
		if err != nil {
			return nil, err
		}
		part, err := filterPart(f)
		if err != nil {
			return nil, err
		}
		rc.series = append(rc.series, readSeries{part: part, filter: scope, by: by})
	}
	scope, err := metering.ChargeFilterScope(filters, metricF, "")
	if err != nil {
		return nil, fmt.Errorf("default scope of charge %s: %w", c.ID, err)
	}
	by, err := groupKeys(c, catalog.Properties{})
	if err != nil {
		return nil, err
	}
	rc.series = append(rc.series, readSeries{filter: scope, by: by})
	return rc, nil
}

// groupKeys returns the pricing group keys of the properties p of the
// charge c, its own when p is empty.
func groupKeys(c *catalog.Charge, p catalog.Properties) ([]string, error) {
	if p.IsZero() {
		p = c.Properties
	}
	props, err := pricing.DecodeProperties(pricing.ChargeModel(c.ChargeModel), p.Raw())
	if err != nil {
		return nil, fmt.Errorf("properties of charge %s: %w", c.ID, err)
	}
	return slices.Clone(props.Groups().PricingGroupKeys), nil
}

// define enqueues the job defining d, when the event store defines
// buckets. The report answers without the metric meanwhile.
func (s *Service) define(ctx context.Context, org core.OrganizationID, d metering.BucketDefinition) error {
	if _, ok := s.d.Events.(kernel.BucketDefiner); !ok {
		return nil
	}
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		return kernel.Enqueue(ctx, r, org, kernel.JobDefineUsageBuckets, kernel.DefineUsageBucketsArgs{Definition: d},
			kernel.UsageBucketsKey(d), time.Time{})
	})
	if err != nil {
		return fmt.Errorf("define usage buckets of %s: %w", d.Code, err)
	}
	return nil
}

// usage is the units of one dimension of a metric: over the window and per
// period.
type usage struct {
	units   money.Decimal
	periods map[time.Time]money.Decimal
}

// unitsOf returns the units of the metric's dimensions over w, keyed by
// dimension, read on the charges of sc; perPeriod reads the periods too.
// Each subscription aggregates as its metric does, then the subscriptions
// add up. Keys, when not nil, keeps those dimensions only. A charge no
// definition covers yet gets its definition enqueued and is left out.
//
// source: app/services/realtime_usage/reports/base_service.rb:120-157, 178-187
func (s *Service) unitsOf(ctx context.Context, w Window, sc *metricScope, perPeriod bool, keys []string) (map[string]*usage, error) {
	reader, err := s.reader()
	if err != nil {
		return nil, err
	}
	agg := sc.metric.AggregationType
	// A count or a sum adds up across subscriptions as within one: the
	// stores add the subscriptions themselves. The stores take the max of
	// the bucket maxima and the latest value of the latest bucket, as
	// lago reads a window.
	bySub := agg == catalog.AggregationTypeMax || agg == catalog.AggregationTypeLatest
	out := map[string]*usage{}
	for _, rc := range sc.charges {
		type cell struct {
			window  aggregate
			periods map[time.Time]*aggregate
		}
		cells := map[[2]string]*cell{}
		covered := true
		for _, se := range rc.series {
			q := sc.query
			q.Filter = se.filter
			totals, ok, err := reader.ReadBuckets(ctx, metering.BucketRead{
				Query: q, From: w.Start(), To: w.End(), By: se.by, PerBucket: perPeriod,
				Subscriptions: rc.subs, BySubscription: bySub,
			})
			if err != nil {
				return nil, fmt.Errorf("read buckets of %s: %w", sc.metric.Code, err)
			}
			if !ok {
				covered = false
				break
			}
			for _, t := range totals {
				g, err := groupPart(t.Groups)
				if err != nil {
					return nil, err
				}
				key := se.part + Separator + g
				if keys != nil && !slices.Contains(keys, key) {
					continue
				}
				id := [2]string{t.SubscriptionID, key}
				c, ok := cells[id]
				if !ok {
					c = &cell{window: aggregate{kind: agg}, periods: map[time.Time]*aggregate{}}
					cells[id] = c
				}
				c.window.add(t)
				if perPeriod {
					p := w.Period(t.Bucket)
					pa, ok := c.periods[p]
					if !ok {
						pa = &aggregate{kind: agg}
						c.periods[p] = pa
					}
					pa.add(t)
				}
			}
		}
		if !covered {
			m := sc.metric
			d := metering.BucketDefinitionFor(m.OrganizationID.String(), kernel.MeteringMetric(m), kernel.MeteringMetricFilters(m), rc.keys())
			if err := s.define(ctx, m.OrganizationID, d); err != nil {
				return nil, err
			}
			continue
		}
		for _, id := range slices.SortedFunc(maps.Keys(cells), func(a, b [2]string) int {
			return cmp.Or(cmp.Compare(a[1], b[1]), cmp.Compare(a[0], b[0]))
		}) {
			c := cells[id]
			u, ok := out[id[1]]
			if !ok {
				u = &usage{units: money.Zero, periods: map[time.Time]money.Decimal{}}
				out[id[1]] = u
			}
			u.units = u.units.Add(c.window.value())
			for p, pa := range c.periods {
				u.periods[p] = cmp.Or(u.periods[p], money.Zero).Add(pa.value())
			}
		}
	}
	return out, nil
}

// aggregate is the units of buckets as a metric aggregates them: the
// count or sum adds up, the max keeps the largest maximum, and the latest
// keeps the value of the bucket with the latest event.
type aggregate struct {
	kind   catalog.AggregationType
	units  money.Decimal
	set    bool
	lastAt time.Time
}

// add adds the total t of a bucket (or of buckets already aggregated by
// the store, for a count or a sum).
func (a *aggregate) add(t metering.BucketTotal) {
	switch a.kind {
	case catalog.AggregationTypeCount:
		a.units, a.set = a.value().Add(money.NewFromInt(t.Count)), true
	case catalog.AggregationTypeSum:
		a.units, a.set = a.value().Add(t.Sum), true
	case catalog.AggregationTypeMax:
		if t.Max != nil && (!a.set || t.Max.GreaterThan(a.units)) {
			a.units, a.set = *t.Max, true
		}
	case catalog.AggregationTypeLatest:
		if t.Latest != nil && (!a.set || t.LastEventAt.After(a.lastAt)) {
			a.units, a.set, a.lastAt = *t.Latest, true, t.LastEventAt
		}
	}
}

// value returns the units; zero without any.
func (a *aggregate) value() money.Decimal {
	if !a.set {
		return money.Zero
	}
	return a.units
}
