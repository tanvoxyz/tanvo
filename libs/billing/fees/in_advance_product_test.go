package fees

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/metering"
)

func str(s string) *string { return &s }

// testFilter returns a product filter of id created at created with values
// by key, a nil value left open.
func testFilter(id string, created time.Time, values ...catalog.ProductFilterValue) *catalog.ProductFilter {
	return &catalog.ProductFilter{ID: core.MustParseID[core.ProductFilterID](id), CreatedAt: created, Values: values}
}

func values(key string, vs ...string) []catalog.ProductFilterValue {
	if len(vs) == 0 {
		return []catalog.ProductFilterValue{{Key: key}}
	}
	out := make([]catalog.ProductFilterValue, 0, len(vs))
	for _, v := range vs {
		out = append(out, catalog.ProductFilterValue{Key: key, Value: str(v)})
	}
	return out
}

// An event is billed on the product filter taking precedence among those
// it matches: one the contract prices, then the one with the most keys,
// then the one allowing the fewest values, then the oldest, then the
// lowest ID; a value left open matches every value of the metric filter,
// and a filter without values matches nothing.
//
// source: spec/services/events/billing_period_filters/event_matching_service_spec.rb:85-205
func TestMatchProductFilter(t *testing.T) {
	t.Parallel()
	metric := []metering.MetricFilter{
		{Key: "payment_method", Values: []string{"card", "transfer"}},
		{Key: "card_type", Values: []string{"credit", "debit"}},
	}
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	open := testFilter("00000000-0000-0000-0000-000000000001", day, values("payment_method")...)
	card := testFilter("00000000-0000-0000-0000-000000000002", day.AddDate(0, 0, 1), values("payment_method", "card")...)
	sameDayCard := testFilter("00000000-0000-0000-0000-000000000004", day, values("payment_method", "card")...)
	earlyCard := testFilter("00000000-0000-0000-0000-000000000003", day, values("payment_method", "card")...)
	credit := testFilter("00000000-0000-0000-0000-000000000005", day.AddDate(0, 0, 2),
		append(values("payment_method", "card"), values("card_type", "credit")...)...)
	empty := testFilter("00000000-0000-0000-0000-000000000006", day)
	for _, tc := range []struct {
		name    string
		source  string
		filters []*catalog.ProductFilter
		priced  []*catalog.ProductFilter
		props   metering.Properties
		want    *catalog.ProductFilter
	}{
		{"an open value matches a configured value", "116", []*catalog.ProductFilter{open}, nil, metering.Properties{"payment_method": "card"}, open},
		{"the filter allowing fewer values wins", "121-132", []*catalog.ProductFilter{open, card}, nil, metering.Properties{"payment_method": "card"}, card},
		{"equal filters created together go by ID", "134-150", []*catalog.ProductFilter{sameDayCard, earlyCard}, nil, metering.Properties{"payment_method": "card"}, earlyCard},
		{"a filter the contract prices wins", "152-165", []*catalog.ProductFilter{open, card}, []*catalog.ProductFilter{open}, metering.Properties{"payment_method": "card"}, open},
		{"a filter without values matches nothing", "167-175", []*catalog.ProductFilter{open, empty}, nil, metering.Properties{"payment_method": "card"}, open},
		{"an unknown value matches nothing", "177-187", []*catalog.ProductFilter{open}, nil, metering.Properties{"payment_method": "virtual_card"}, nil},
		{"an empty value matches nothing", "177-187", []*catalog.ProductFilter{open}, nil, metering.Properties{"payment_method": ""}, nil},
		{"a missing key matches nothing", "189-203", []*catalog.ProductFilter{open}, nil, metering.Properties{"card_type": "credit"}, nil},
		{"the filter with more keys wins", "32-35", []*catalog.ProductFilter{card, credit}, nil, metering.Properties{"payment_method": "card", "card_type": "credit"}, credit},
		{"no filters match nothing", "32-35", nil, nil, metering.Properties{"payment_method": "card"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			t.Logf("source: spec/services/events/billing_period_filters/event_matching_service_spec.rb:%s", tc.source)
			priced := map[core.ProductFilterID]bool{}
			for _, f := range tc.priced {
				priced[f.ID] = true
			}
			if got := MatchProductFilter(tc.filters, metric, tc.props, priced); got != tc.want {
				t.Errorf("MatchProductFilter() got = %v, want = %v", got, tc.want)
			}
		})
	}
}

// A product filter's scope matches its values and ignores every
// overlapping filter taking precedence over it.
//
// source: spec/services/events/billing_period_filters/matching_and_ignored_service_spec.rb:445-587
func TestProductFilterScope(t *testing.T) {
	t.Parallel()
	metric := []metering.MetricFilter{
		{Key: "size", Values: []string{"512", "1024"}},
		{Key: "steps", Values: []string{"25", "50", "75", "100"}},
		{Key: "model", Values: []string{"llama-1", "llama-2", "llama-3", "llama-4"}},
	}
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	emptyA := testFilter("00000000-0000-0000-0000-00000000000a", day.AddDate(0, 0, -2))
	emptyB := testFilter("00000000-0000-0000-0000-00000000000b", day.AddDate(0, 0, -1))
	size512 := testFilter("00000000-0000-0000-0000-00000000000c", day, values("size", "512")...)
	wide := testFilter("00000000-0000-0000-0000-00000000000d", day, append(values("size", "512", "1024"), values("steps", "25", "50")...)...)
	mixed := testFilter("00000000-0000-0000-0000-00000000000e", day, append(values("size", "512"), values("steps", "25", "75")...)...)
	older := testFilter("00000000-0000-0000-0000-00000000000f", day.AddDate(0, 0, -2), values("steps", "25", "50")...)
	newer := testFilter("00000000-0000-0000-0000-000000000010", day.AddDate(0, 0, -1), values("steps", "50", "75")...)
	for _, tc := range []struct {
		name     string
		source   string
		filters  []*catalog.ProductFilter
		selected *catalog.ProductFilter
		priced   []*catalog.ProductFilter
		want     metering.Filter
	}{
		{
			"the older empty filter ignores the explicit one", "492-499",
			[]*catalog.ProductFilter{emptyA, emptyB, size512},
			emptyA, nil,
			metering.Filter{Ignored: []map[string][]string{{"size": {"512"}}}},
		},
		{
			"the newer empty filter ignores the explicit one", "502-513",
			[]*catalog.ProductFilter{emptyA, emptyB, size512},
			emptyB, nil,
			metering.Filter{Ignored: []map[string][]string{{"size": {"512"}}}},
		},
		{
			"empty filters are no children", "515-522",
			[]*catalog.ProductFilter{emptyA, emptyB, size512},
			size512, nil,
			metering.Filter{Matching: map[string][]string{"size": {"512"}}},
		},
		{
			"a higher-ranked overlapping filter is ignored whole", "549-565",
			[]*catalog.ProductFilter{wide, mixed},
			wide, nil,
			metering.Filter{
				Matching: map[string][]string{"size": {"512", "1024"}, "steps": {"25", "50"}},
				Ignored:  []map[string][]string{{"size": {"512"}, "steps": {"25", "75"}}},
			},
		},
		{
			"same-key filters overlapping in part", "568-583",
			[]*catalog.ProductFilter{older, newer},
			newer, nil,
			metering.Filter{
				Matching: map[string][]string{"steps": {"50", "75"}},
				Ignored:  []map[string][]string{{"steps": {"25", "50"}}},
			},
		},
		{
			"the older filter yields to a newer one the contract prices", "",
			[]*catalog.ProductFilter{older, newer},
			older,
			[]*catalog.ProductFilter{newer},
			metering.Filter{
				Matching: map[string][]string{"steps": {"25", "50"}},
				Ignored:  []map[string][]string{{"steps": {"50", "75"}}},
			},
		},
		{
			"the default bucket ignores every filter", "",
			[]*catalog.ProductFilter{older, size512},
			nil,
			[]*catalog.ProductFilter{older},
			metering.Filter{Ignored: []map[string][]string{{"steps": {"25", "50"}}, {"size": {"512"}}}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.source != "" {
				t.Logf("source: spec/services/events/billing_period_filters/matching_and_ignored_service_spec.rb:%s", tc.source)
			}
			priced := map[core.ProductFilterID]bool{}
			for _, f := range tc.priced {
				priced[f.ID] = true
			}
			got := ProductFilterScope(tc.filters, metric, tc.selected, priced)
			sorted := cmpopts.SortSlices(func(a, b string) bool { return a < b })
			if diff := cmp.Diff(tc.want, got, sorted, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("ProductFilterScope() (-want +got):\n%s", diff)
			}
		})
	}
}

// A fee billed on a product filter stores its values by key, a value left
// open as nil; nil without a filter.
//
// source: spec/services/fees/charge_service_billing_segment_spec.rb:368-392
func TestProductFilterValues(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		filter *catalog.ProductFilter
		want   map[string][]*string
	}{
		{"no filter", nil, nil},
		{"a value", testFilter("00000000-0000-0000-0000-000000000001", day, values("region", "eu")...), map[string][]*string{"region": {str("eu")}}},
		{"an open value", testFilter("00000000-0000-0000-0000-000000000002", day, values("region")...), map[string][]*string{"region": {nil}}},
		{
			"values of two keys", testFilter("00000000-0000-0000-0000-000000000003", day, append(values("region", "eu", "us"), values("tier")...)...),
			map[string][]*string{"region": {str("eu"), str("us")}, "tier": {nil}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tc.want, ProductFilterValues(tc.filter)); diff != "" {
				t.Errorf("ProductFilterValues() (-want +got):\n%s", diff)
			}
		})
	}
}
