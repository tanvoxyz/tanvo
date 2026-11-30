package realtimeusage

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/metering"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// Report limits.
const (
	// MaxDimensions is the number of dimensions a chart keeps as their own
	// series; the others fold into [OtherKey], which keeps every period
	// summing to its total. A stacked bar stays readable with a handful of
	// colors.
	MaxDimensions = 5
	// DefaultMetricsLimit and MaxMetricsLimit bound a page of metric
	// reports (lago BillableMetricsQuery).
	DefaultMetricsLimit, MaxMetricsLimit = 20, 100
	// DefaultDimensionsLimit and MaxDimensionsLimit bound a page of the
	// dimensions table.
	DefaultDimensionsLimit, MaxDimensionsLimit = 20, 100
	// DefaultDimensionNamesLimit and MaxDimensionNamesLimit bound the
	// dimension names.
	DefaultDimensionNamesLimit, MaxDimensionNamesLimit = 100, 100
)

// clamp returns limit within [1, maxLimit], def when zero.
func clamp(limit, def, maxLimit int) int {
	if limit == 0 {
		limit = def
	}
	return min(max(limit, 1), maxLimit)
}

// Span is the window a report read and how it cut it.
type Span struct {
	// From and To are the bucket walls the report read between.
	From, To time.Time
	// Location is the time zone of the periods: the organization's.
	Location *time.Location
	// Granularity is the length of the periods.
	Granularity Granularity
}

// spanOf returns the span of w.
func spanOf(w Window) Span {
	return Span{From: w.Start(), To: w.End(), Location: w.Location(), Granularity: w.Granularity()}
}

// EventsReport is the number of events ingested over a window, per period.
type EventsReport struct {
	Span
	// LastIngestedAt is the latest ingestion time of the events counted;
	// nil without any.
	LastIngestedAt *time.Time
	// EventsCount is the number of events of the window.
	EventsCount int64
	// Points are the events of each period.
	Points []EventsPoint
}

// EventsPoint is the number of events of one period.
type EventsPoint struct {
	// Time is the start of the period.
	Time time.Time
	// EventsCount is its number of events.
	EventsCount int64
}

// Events returns the number of events ingested per period, counting the
// events of the metrics the reports answer on the subscriptions read for
// them, once per bucket.
//
// source: app/services/realtime_usage/reports/events_service.rb
func (s *Service) Events(ctx context.Context, org core.OrganizationID, f Filters) (*EventsReport, error) {
	reader, err := s.reader()
	if err != nil {
		return nil, err
	}
	w, err := s.window(ctx, org, f, false)
	if err != nil {
		return nil, err
	}
	metrics, err := s.served(ctx, org)
	if err != nil {
		return nil, err
	}
	counts := map[time.Time]int64{}
	out := &EventsReport{Span: spanOf(w)}
	for _, m := range metrics {
		sc, ok, err := s.scope(ctx, org, w, f, m)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		totals, ok, err := reader.ReadBuckets(ctx, metering.BucketRead{
			Query: metering.Query{OrganizationID: org.String(), Code: m.Code}, From: w.Start(), To: w.End(),
			PerBucket: true, Subscriptions: sc.subscriptions(),
		})
		if err != nil {
			return nil, fmt.Errorf("read buckets of %s: %w", m.Code, err)
		}
		if !ok {
			continue
		}
		for _, t := range totals {
			counts[w.Period(t.Bucket)] += t.EventsCount
			out.EventsCount += t.EventsCount
			if !t.LastIngestedAt.IsZero() && (out.LastIngestedAt == nil || t.LastIngestedAt.After(*out.LastIngestedAt)) {
				out.LastIngestedAt = new(t.LastIngestedAt)
			}
		}
	}
	for _, p := range w.Periods() {
		out.Points = append(out.Points, EventsPoint{Time: p, EventsCount: counts[p]})
	}
	return out, nil
}

// DimensionUsage is a dimension with its units over a window.
type DimensionUsage struct {
	Dimension
	// Units are its units of the window.
	Units money.Decimal
	// Other marks the series folding the dimensions past the biggest ones
	// ([OtherKey]).
	Other bool
}

// PointUsage is the units of one series in one period.
type PointUsage struct {
	// DimensionKey is the series: a dimension key or [OtherKey].
	DimensionKey string
	// Units are its units of the period.
	Units money.Decimal
}

// Point is the units of one period, by series.
type Point struct {
	// Time is the start of the period.
	Time time.Time
	// Units are the units of the period: the sum of the breakdown.
	Units money.Decimal
	// Breakdown is the units of each series, in the order of the
	// dimensions.
	Breakdown []PointUsage
}

// MetricReport is the units of a metric over a window, per period and
// stacked by dimension.
type MetricReport struct {
	Span
	// Metric is the metric.
	Metric *catalog.BillableMetric
	// Units are the units of the window: the sum of the dimensions. A max
	// or latest metric reads them on the whole window, so its periods do
	// not add up to them.
	Units money.Decimal
	// Dimensions are the biggest dimensions, biggest first, then the
	// folded series when there are more than [MaxDimensions].
	Dimensions []DimensionUsage
	// Points are the units of each period.
	Points []Point
}

// MetricsPage is a page of metric reports.
type MetricsPage struct {
	// Reports are the reports of the page's metrics, by name then ID.
	Reports []*MetricReport
	// TotalCount is the number of metrics the reports answer.
	TotalCount int
	// Offset and Limit are the page.
	Offset, Limit int
}

// Metrics returns the reports of a page of the metrics the buckets serve,
// by name then ID, from offset; limit is clamped to [1, MaxMetricsLimit]
// and defaults to [DefaultMetricsLimit].
//
// source: app/graphql/resolvers/realtime_usage/billable_metrics_resolver.rb, app/services/realtime_usage/reports/billable_metrics_service.rb
func (s *Service) Metrics(ctx context.Context, org core.OrganizationID, f Filters, offset, limit int) (*MetricsPage, error) {
	if _, err := s.reader(); err != nil {
		return nil, err
	}
	w, err := s.window(ctx, org, f, false)
	if err != nil {
		return nil, err
	}
	metrics, err := s.served(ctx, org)
	if err != nil {
		return nil, err
	}
	out := &MetricsPage{TotalCount: len(metrics), Offset: max(offset, 0), Limit: clamp(limit, DefaultMetricsLimit, MaxMetricsLimit)}
	for _, m := range metrics[min(out.Offset, len(metrics)):min(out.Offset+out.Limit, len(metrics))] {
		r, err := s.report(ctx, org, w, f, m, nil)
		if err != nil {
			return nil, err
		}
		out.Reports = append(out.Reports, r)
	}
	return out, nil
}

// Metric returns the report of the metric with code, restricted to the
// dimensions keys when not empty.
//
// source: app/graphql/resolvers/realtime_usage/billable_metric_resolver.rb, app/services/realtime_usage/reports/billable_metrics_service.rb
func (s *Service) Metric(ctx context.Context, org core.OrganizationID, code string, f Filters, keys []string) (*MetricReport, error) {
	m, err := s.metric(ctx, org, code)
	if err != nil {
		return nil, err
	}
	if _, err := s.reader(); err != nil {
		return nil, err
	}
	w, err := s.window(ctx, org, f, false)
	if err != nil {
		return nil, err
	}
	if err := checkServed(m); err != nil {
		return nil, err
	}
	if err := checkKeys(keys); err != nil {
		return nil, err
	}
	return s.report(ctx, org, w, f, m, keys)
}

// report returns the report of the metric m.
//
// source: app/services/realtime_usage/reports/billable_metrics_service.rb:46-113
func (s *Service) report(ctx context.Context, org core.OrganizationID, w Window, f Filters, m *catalog.BillableMetric, keys []string) (*MetricReport, error) {
	out := &MetricReport{Span: spanOf(w), Metric: m, Units: money.Zero}
	ranked, err := s.ranked(ctx, org, w, f, m, true, keys)
	if err != nil {
		return nil, err
	}
	kept := ranked[:min(len(ranked), MaxDimensions)]
	for _, r := range kept {
		out.Dimensions = append(out.Dimensions, DimensionUsage{Dimension: r.Dimension, Units: r.units})
	}
	var other *usage
	if len(ranked) > MaxDimensions {
		other = &usage{units: money.Zero, periods: map[time.Time]money.Decimal{}}
		for _, r := range ranked[MaxDimensions:] {
			other.units = other.units.Add(r.units)
			for p, u := range r.periods {
				other.periods[p] = cmp.Or(other.periods[p], money.Zero).Add(u)
			}
		}
		out.Dimensions = append(out.Dimensions, DimensionUsage{Dimension: Dimension{Key: OtherKey, Values: map[string][]string{}}, Units: other.units, Other: true})
	}
	for _, d := range out.Dimensions {
		out.Units = out.Units.Add(d.Units)
	}
	for _, p := range w.Periods() {
		pt := Point{Time: p, Units: money.Zero}
		for _, r := range kept {
			pt.Breakdown = append(pt.Breakdown, PointUsage{DimensionKey: r.Key, Units: cmp.Or(r.periods[p], money.Zero)})
		}
		if other != nil {
			pt.Breakdown = append(pt.Breakdown, PointUsage{DimensionKey: OtherKey, Units: cmp.Or(other.periods[p], money.Zero)})
		}
		for _, b := range pt.Breakdown {
			pt.Units = pt.Units.Add(b.Units)
		}
		out.Points = append(out.Points, pt)
	}
	return out, nil
}

// rankedUsage is a dimension with its usage.
type rankedUsage struct {
	Dimension
	*usage
}

// ranked returns the dimensions of the metric m over w with their usage,
// biggest first, then by key.
func (s *Service) ranked(ctx context.Context, org core.OrganizationID, w Window, f Filters, m *catalog.BillableMetric, perPeriod bool, keys []string) ([]rankedUsage, error) {
	sc, ok, err := s.scope(ctx, org, w, f, m)
	if err != nil || !ok {
		return nil, err
	}
	units, err := s.unitsOf(ctx, w, sc, perPeriod, keys)
	if err != nil {
		return nil, err
	}
	out := make([]rankedUsage, 0, len(units))
	for key, u := range units {
		d, err := ParseDimension(key)
		if err != nil {
			return nil, err
		}
		out = append(out, rankedUsage{Dimension: d, usage: u})
	}
	slices.SortFunc(out, func(a, b rankedUsage) int {
		return cmp.Or(b.units.Cmp(a.units), cmp.Compare(a.Key, b.Key))
	})
	return out, nil
}

// DimensionRow is a dimension of the dimensions table, with its units per
// period.
type DimensionRow struct {
	Dimension
	// Units are its units of the window.
	Units money.Decimal
	// Points are its units of each period.
	Points []DimensionPoint
}

// DimensionPoint is the units of a dimension in one period.
type DimensionPoint struct {
	// Time is the start of the period.
	Time time.Time
	// Units are the units of the period.
	Units money.Decimal
}

// DimensionsPage is a page of the dimensions table of a metric.
type DimensionsPage struct {
	Span
	// Rows are the page's dimensions, biggest first.
	Rows []DimensionRow
	// TotalCount is the number of dimensions.
	TotalCount int
	// Offset and Limit are the page.
	Offset, Limit int
}

// Dimensions returns a page of every dimension of the metric with code,
// biggest first, with its units per period, restricted to the dimensions
// keys when not empty. Nothing folds: the table pages through the tail.
// limit is clamped to [1, MaxDimensionsLimit] and defaults to
// [DefaultDimensionsLimit].
//
// source: app/services/realtime_usage/reports/dimensions_service.rb
func (s *Service) Dimensions(ctx context.Context, org core.OrganizationID, code string, f Filters, keys []string, offset, limit int) (*DimensionsPage, error) {
	m, err := s.metric(ctx, org, code)
	if err != nil {
		return nil, err
	}
	if _, err := s.reader(); err != nil {
		return nil, err
	}
	w, err := s.window(ctx, org, f, false)
	if err != nil {
		return nil, err
	}
	if err := checkServed(m); err != nil {
		return nil, err
	}
	if err := checkKeys(keys); err != nil {
		return nil, err
	}
	ranked, err := s.ranked(ctx, org, w, f, m, true, keys)
	if err != nil {
		return nil, err
	}
	out := &DimensionsPage{Span: spanOf(w), TotalCount: len(ranked), Offset: max(offset, 0), Limit: clamp(limit, DefaultDimensionsLimit, MaxDimensionsLimit)}
	periods := w.Periods()
	for _, r := range ranked[min(out.Offset, len(ranked)):min(out.Offset+out.Limit, len(ranked))] {
		row := DimensionRow{Dimension: r.Dimension, Units: r.units}
		for _, p := range periods {
			row.Points = append(row.Points, DimensionPoint{Time: p, Units: cmp.Or(r.periods[p], money.Zero)})
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// DimensionNames returns the dimensions of the metric with code, biggest
// first, without their periods: what a dimension filter lists. Without a
// start, it reads the longest window the reports allow ([LongestFrom]),
// so that the list does not move with the range a page picked. limit is
// clamped to [1, MaxDimensionNamesLimit] and defaults to
// [DefaultDimensionNamesLimit].
//
// source: app/services/realtime_usage/reports/dimension_names_service.rb
func (s *Service) DimensionNames(ctx context.Context, org core.OrganizationID, code string, f Filters, limit int) ([]Dimension, error) {
	m, err := s.metric(ctx, org, code)
	if err != nil {
		return nil, err
	}
	if _, err := s.reader(); err != nil {
		return nil, err
	}
	w, err := s.window(ctx, org, f, true)
	if err != nil {
		return nil, err
	}
	if err := checkServed(m); err != nil {
		return nil, err
	}
	ranked, err := s.ranked(ctx, org, w, f, m, false, nil)
	if err != nil {
		return nil, err
	}
	ranked = ranked[:min(len(ranked), clamp(limit, DefaultDimensionNamesLimit, MaxDimensionNamesLimit))]
	out := make([]Dimension, 0, len(ranked))
	for _, r := range ranked {
		out = append(out, r.Dimension)
	}
	return out, nil
}
