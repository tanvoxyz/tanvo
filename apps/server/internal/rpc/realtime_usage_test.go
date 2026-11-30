package rpc_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/apps/server/internal/rpctest"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
)

// TestRealtimeUsageRefusals checks the refusals of the real-time usage
// reports over REST; the reports themselves are read from usage buckets,
// which the test API's event store keeps none of (libs/billing/realtimeusage
// tests them).
func TestRealtimeUsageRefusals(t *testing.T) {
	t.Parallel()
	s := rpctest.New(t)
	s.Fixtures.Metric("calls", catalog.AggregationTypeCount, "")
	ts := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
	const base = "/v1/analytics/realtime_usage/"
	for _, tc := range []struct {
		name, source, path string
		status             int
		reason             string
	}{
		{
			name: "events without usage buckets", source: "spec/services/realtime_usage/reports/billable_metrics_service_spec.rb:326",
			path: base + "events", status: http.StatusForbidden, reason: "feature_unavailable",
		},
		{
			name: "metrics without usage buckets", source: "spec/services/realtime_usage/reports/billable_metrics_service_spec.rb:326",
			path: base + "billable_metrics", status: http.StatusForbidden, reason: "feature_unavailable",
		},
		{
			name: "metric without usage buckets", source: "spec/services/realtime_usage/reports/billable_metrics_service_spec.rb:326",
			path: base + "billable_metrics/calls", status: http.StatusForbidden, reason: "feature_unavailable",
		},
		{
			name: "dimensions without usage buckets", path: base + "billable_metrics/calls/dimensions",
			status: http.StatusForbidden, reason: "feature_unavailable",
		},
		{
			name: "dimension names without usage buckets", path: base + "billable_metrics/calls/dimension_names",
			status: http.StatusForbidden, reason: "feature_unavailable",
		},
		{
			name: "unknown metric", path: base + "billable_metrics/unknown", status: http.StatusNotFound, reason: "billable_metric_not_found",
		},
		{
			name: "window ending before it starts", source: "spec/services/realtime_usage/reports/window_spec.rb:87",
			path:   base + "events?" + url.Values{"scope.from": {ts(rpctest.Now)}, "scope.to": {ts(rpctest.Now.Add(-time.Hour))}}.Encode(),
			status: http.StatusBadRequest, reason: "range.order",
		},
		{
			name: "invalid page token", path: base + "billable_metrics?page_token=nope", status: http.StatusBadRequest, reason: "page_token",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, body := s.REST(t, s.APIKey, http.MethodGet, tc.path, nil)
			if code != tc.status || !strings.Contains(string(body), tc.reason) {
				t.Errorf("%s: got = %d %s, want = %d with %s", tc.source, code, body, tc.status, tc.reason)
			}
		})
	}
}
