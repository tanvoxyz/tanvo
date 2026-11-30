package rpc

import (
	"context"
	"errors"
	"slices"

	"connectrpc.com/connect/v2"

	"github.com/tanvoxyz/tanvo/libs/billing/realtimeusage"
	analyticsv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/analytics/v1"
)

// WithRealtimeUsage returns s answering the real-time usage reports with
// svc; without it they are PermissionDenied feature_unavailable.
func (s *Analytics) WithRealtimeUsage(svc *realtimeusage.Service) *Analytics {
	s.realtime = svc
	return s
}

// realtimeScope is the interface of the request scope of a report.
type realtimeScope interface {
	GetScope() *analyticsv1.RealtimeUsageScope
}

// realtimeFilters returns the filters of a report request.
func realtimeFilters(req realtimeScope) realtimeusage.Filters {
	sc := req.GetScope()
	f := realtimeusage.Filters{ExternalCustomerID: sc.GetExternalCustomerId(), ExternalSubscriptionID: sc.GetExternalSubscriptionId()}
	if sc.HasFrom() {
		f.From = sc.GetFrom().AsTime()
	}
	if sc.HasTo() {
		f.To = sc.GetTo().AsTime()
	}
	return f
}

// realtimeError maps an error of the reports: an event store without
// usage buckets is PermissionDenied feature_unavailable, as lago's
// forbidden failure without the realtime_usage flag.
func realtimeError(ctx context.Context, err error) error {
	if errors.Is(err, realtimeusage.ErrUnavailable) {
		return newError(connect.CodePermissionDenied, ReasonFeatureUnavailable, "the real-time usage reports need the usage buckets of the events store")
	}
	return Error(ctx, err)
}

// realtimeService returns the reports' service, or the error of a server
// without it.
func (s *Analytics) realtimeService(ctx context.Context) (*realtimeusage.Service, error) {
	if s.realtime == nil {
		return nil, realtimeError(ctx, realtimeusage.ErrUnavailable)
	}
	return s.realtime, nil
}

// GetRealtimeUsageEvents implements AnalyticsService.GetRealtimeUsageEvents
// (lago realtimeUsageEvents query).
//
// source: app/graphql/resolvers/realtime_usage/events_resolver.rb
func (s *Analytics) GetRealtimeUsageEvents(ctx context.Context, req *analyticsv1.GetRealtimeUsageEventsRequest) (*analyticsv1.GetRealtimeUsageEventsResponse, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	svc, err := s.realtimeService(ctx)
	if err != nil {
		return nil, err
	}
	r, err := svc.Events(ctx, p.OrganizationID, realtimeFilters(req))
	if err != nil {
		return nil, realtimeError(ctx, err)
	}
	b := analyticsv1.GetRealtimeUsageEventsResponse_builder{
		Span: realtimeSpan(r.Span), EventsCount: new(r.EventsCount), LastIngestedAt: TimestampPtr(r.LastIngestedAt),
	}
	for _, pt := range r.Points {
		b.Points = append(b.Points, analyticsv1.RealtimeUsageEventsPoint_builder{Time: Timestamp(pt.Time), EventsCount: new(pt.EventsCount)}.Build())
	}
	return b.Build(), nil
}

// ListRealtimeUsageMetrics implements
// AnalyticsService.ListRealtimeUsageMetrics (lago
// realtimeUsageBillableMetrics query), paged by offset.
//
// source: app/graphql/resolvers/realtime_usage/billable_metrics_resolver.rb
func (s *Analytics) ListRealtimeUsageMetrics(ctx context.Context, req *analyticsv1.ListRealtimeUsageMetricsRequest) (*analyticsv1.ListRealtimeUsageMetricsResponse, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	offset, err := attributedOffset(req.GetPageToken())
	if err != nil {
		return nil, err
	}
	svc, err := s.realtimeService(ctx)
	if err != nil {
		return nil, err
	}
	f := realtimeFilters(req)
	page, err := svc.Metrics(ctx, p.OrganizationID, f, offset, int(req.GetPageSize()))
	if err != nil {
		return nil, realtimeError(ctx, err)
	}
	b := analyticsv1.ListRealtimeUsageMetricsResponse_builder{TotalCount: new(int32(page.TotalCount))}
	for _, r := range page.Reports {
		b.Reports = append(b.Reports, realtimeMetricReport(r))
		b.Span = realtimeSpan(r.Span)
	}
	if page.Offset+page.Limit < page.TotalCount {
		b.NextPageToken = new(attributedPageToken(page.Offset + page.Limit))
	}
	return b.Build(), nil
}

// GetRealtimeUsageMetric implements AnalyticsService.GetRealtimeUsageMetric
// (lago realtimeUsageBillableMetric query).
//
// source: app/graphql/resolvers/realtime_usage/billable_metric_resolver.rb
func (s *Analytics) GetRealtimeUsageMetric(ctx context.Context, req *analyticsv1.GetRealtimeUsageMetricRequest) (*analyticsv1.GetRealtimeUsageMetricResponse, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	svc, err := s.realtimeService(ctx)
	if err != nil {
		return nil, err
	}
	r, err := svc.Metric(ctx, p.OrganizationID, req.GetBillableMetricCode(), realtimeFilters(req), req.GetDimensionKeys())
	if err != nil {
		return nil, realtimeError(ctx, err)
	}
	return analyticsv1.GetRealtimeUsageMetricResponse_builder{Span: realtimeSpan(r.Span), Report: realtimeMetricReport(r)}.Build(), nil
}

// ListRealtimeUsageDimensions implements
// AnalyticsService.ListRealtimeUsageDimensions (lago
// realtimeUsageDimensions query), paged by offset.
//
// source: app/graphql/resolvers/realtime_usage/dimensions_resolver.rb
func (s *Analytics) ListRealtimeUsageDimensions(ctx context.Context, req *analyticsv1.ListRealtimeUsageDimensionsRequest) (*analyticsv1.ListRealtimeUsageDimensionsResponse, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	offset, err := attributedOffset(req.GetPageToken())
	if err != nil {
		return nil, err
	}
	svc, err := s.realtimeService(ctx)
	if err != nil {
		return nil, err
	}
	page, err := svc.Dimensions(ctx, p.OrganizationID, req.GetBillableMetricCode(), realtimeFilters(req), req.GetDimensionKeys(), offset, int(req.GetPageSize()))
	if err != nil {
		return nil, realtimeError(ctx, err)
	}
	b := analyticsv1.ListRealtimeUsageDimensionsResponse_builder{Span: realtimeSpan(page.Span), TotalCount: new(int32(page.TotalCount))}
	for _, row := range page.Rows {
		rb := analyticsv1.RealtimeUsageDimensionRow_builder{Dimension: realtimeDimension(row.Dimension, Decimal(row.Units), false)}
		for _, pt := range row.Points {
			rb.Points = append(rb.Points, analyticsv1.RealtimeUsageDimensionPoint_builder{Time: Timestamp(pt.Time), Units: new(Decimal(pt.Units))}.Build())
		}
		b.Dimensions = append(b.Dimensions, rb.Build())
	}
	if page.Offset+page.Limit < page.TotalCount {
		b.NextPageToken = new(attributedPageToken(page.Offset + page.Limit))
	}
	return b.Build(), nil
}

// ListRealtimeUsageDimensionNames implements
// AnalyticsService.ListRealtimeUsageDimensionNames (lago
// realtimeUsageDimensionNames query).
//
// source: app/graphql/resolvers/realtime_usage/dimension_names_resolver.rb
func (s *Analytics) ListRealtimeUsageDimensionNames(ctx context.Context, req *analyticsv1.ListRealtimeUsageDimensionNamesRequest) (*analyticsv1.ListRealtimeUsageDimensionNamesResponse, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	svc, err := s.realtimeService(ctx)
	if err != nil {
		return nil, err
	}
	names, err := svc.DimensionNames(ctx, p.OrganizationID, req.GetBillableMetricCode(), realtimeFilters(req), int(req.GetLimit()))
	if err != nil {
		return nil, realtimeError(ctx, err)
	}
	b := analyticsv1.ListRealtimeUsageDimensionNamesResponse_builder{}
	for _, d := range names {
		b.Dimensions = append(b.Dimensions, realtimeDimension(d, "", false))
	}
	return b.Build(), nil
}

// realtimeGranularities maps the period lengths.
var realtimeGranularities = map[realtimeusage.Granularity]analyticsv1.RealtimeUsageGranularity{
	realtimeusage.GranularityHour: analyticsv1.RealtimeUsageGranularity_REALTIME_USAGE_GRANULARITY_HOUR,
	realtimeusage.GranularityDay:  analyticsv1.RealtimeUsageGranularity_REALTIME_USAGE_GRANULARITY_DAY,
}

// realtimeSpan converts the window of a report.
func realtimeSpan(sp realtimeusage.Span) *analyticsv1.RealtimeUsageSpan {
	b := analyticsv1.RealtimeUsageSpan_builder{
		From: Timestamp(sp.From), To: Timestamp(sp.To), TimeGranularity: new(realtimeGranularities[sp.Granularity]),
	}
	if sp.Location != nil {
		b.Timezone = new(sp.Location.String())
	}
	return b.Build()
}

// realtimeDimension converts a dimension with its units ("" leaves them
// out); the values come by key.
func realtimeDimension(d realtimeusage.Dimension, units string, other bool) *analyticsv1.RealtimeUsageDimension {
	b := analyticsv1.RealtimeUsageDimension_builder{Key: new(d.Key), Name: new(d.Name), Other: new(other)}
	if units != "" {
		b.Units = new(units)
	}
	keys := make([]string, 0, len(d.Values))
	for k := range d.Values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		b.Values = append(b.Values, analyticsv1.RealtimeUsageDimensionValues_builder{Key: new(k), Values: d.Values[k]}.Build())
	}
	return b.Build()
}

// realtimeMetricReport converts the report of a metric (lago
// Types::RealtimeUsage::BillableMetricObject).
func realtimeMetricReport(r *realtimeusage.MetricReport) *analyticsv1.RealtimeUsageMetricReport {
	b := analyticsv1.RealtimeUsageMetricReport_builder{
		BillableMetricId: new(r.Metric.ID.String()), BillableMetricCode: new(r.Metric.Code), BillableMetricName: new(r.Metric.Name),
		AggregationType: new(aggregationTypes.Proto(r.Metric.AggregationType)), Units: new(Decimal(r.Units)),
	}
	for _, d := range r.Dimensions {
		b.Dimensions = append(b.Dimensions, realtimeDimension(d.Dimension, Decimal(d.Units), d.Other))
	}
	for _, pt := range r.Points {
		pb := analyticsv1.RealtimeUsagePoint_builder{Time: Timestamp(pt.Time), Units: new(Decimal(pt.Units))}
		for _, u := range pt.Breakdown {
			pb.Breakdown = append(pb.Breakdown, analyticsv1.RealtimeUsagePointBreakdown_builder{DimensionKey: new(u.DimensionKey), Units: new(Decimal(u.Units))}.Build())
		}
		b.Points = append(b.Points, pb.Build())
	}
	return b.Build()
}
