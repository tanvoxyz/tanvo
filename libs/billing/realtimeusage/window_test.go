package realtimeusage_test

import (
	"slices"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/billing/realtimeusage"
)

// utc parses a "2006-01-02 15:04" instant in UTC.
func utc(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

func paris(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatalf("load Europe/Paris: %v", err)
	}
	return loc
}

func TestWindow(t *testing.T) {
	t.Parallel()
	const src = "spec/services/realtime_usage/reports/window_spec.rb:"
	tests := []struct {
		name, source     string
		from, to, now    string
		zone             bool
		start, end       string
		granularity      realtimeusage.Granularity
		periods          []string
		field, code      string
		periodsInZoneFmt bool
	}{
		{
			name: "reads short spans by the hour, widened to whole buckets", source: src + "13",
			from: "2026-08-24 09:20", to: "2026-08-24 12:05",
			start: "2026-08-24 09:15", end: "2026-08-24 12:15", granularity: realtimeusage.GranularityHour,
			periods: []string{"2026-08-24 09:00", "2026-08-24 10:00", "2026-08-24 11:00", "2026-08-24 12:00"},
		},
		{
			name: "keeps an end on a bucket wall", source: src + "29",
			from: "2026-08-24 09:20", to: "2026-08-24 12:00",
			start: "2026-08-24 09:15", end: "2026-08-24 12:00", granularity: realtimeusage.GranularityHour,
			periods: []string{"2026-08-24 09:00", "2026-08-24 10:00", "2026-08-24 11:00"},
		},
		{
			name: "reads by the day, from the bucket of the start rather than its midnight", source: src + "38",
			from: "2026-08-24 09:20", to: "2026-08-27 10:00",
			start: "2026-08-24 09:15", end: "2026-08-27 10:00", granularity: realtimeusage.GranularityDay,
			periods: []string{"2026-08-24 00:00", "2026-08-25 00:00", "2026-08-26 00:00", "2026-08-27 00:00"},
		},
		{
			name: "cuts the days on the midnights of the time zone, across a DST change", source: src + "50",
			from: "2026-10-23 12:00", to: "2026-10-27 12:00", zone: true,
			start: "2026-10-23 12:00", end: "2026-10-27 12:00", granularity: realtimeusage.GranularityDay,
			periods: []string{"2026-10-22 22:00", "2026-10-23 22:00", "2026-10-24 22:00", "2026-10-25 23:00", "2026-10-26 23:00"},
		},
		{
			name: "cuts the hours of the time zone across a DST change", source: src + "50",
			from: "2026-10-25 00:00", to: "2026-10-25 02:00", zone: true,
			start: "2026-10-25 00:00", end: "2026-10-25 02:00", granularity: realtimeusage.GranularityHour,
			periods: []string{"2026-10-25 00:00", "2026-10-25 01:00"},
		},
		{
			name: "reads the last 24 hours without bounds", source: src + "61",
			now:   "2026-08-24 12:00",
			start: "2026-08-23 12:00", end: "2026-08-24 12:00", granularity: realtimeusage.GranularityHour,
		},
		{
			name: "fails on an inverted window", source: src + "87",
			from: "2026-08-24 09:20", to: "2026-08-24 08:20", field: "from", code: realtimeusage.CodeInvalidWindow,
		},
		{
			name: "fails on a window longer than the maximum", source: src + "93",
			from: "2026-08-24 09:20", to: "2026-09-25 09:20", field: "to", code: realtimeusage.CodeWindowTooLong,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var from, to, now time.Time
			if tt.from != "" {
				from, to = utc(t, tt.from), utc(t, tt.to)
			}
			if tt.now != "" {
				now = utc(t, tt.now)
			}
			loc := time.UTC
			if tt.zone {
				loc = paris(t)
			}
			w := realtimeusage.NewWindow(from, to, now, loc)
			field, code := w.Errors()
			if field != tt.field || code != tt.code {
				t.Fatalf("%s: errors got = %s %s, want = %s %s", tt.source, field, code, tt.field, tt.code)
			}
			if tt.field != "" {
				return
			}
			if got, want := w.Start(), utc(t, tt.start); !got.Equal(want) {
				t.Errorf("%s: start got = %s, want = %s", tt.source, got, want)
			}
			if got, want := w.End(), utc(t, tt.end); !got.Equal(want) {
				t.Errorf("%s: end got = %s, want = %s", tt.source, got, want)
			}
			if got := w.Granularity(); got != tt.granularity {
				t.Errorf("%s: granularity got = %s, want = %s", tt.source, got, tt.granularity)
			}
			if tt.periods == nil {
				return
			}
			var got []string
			for _, p := range w.Periods() {
				got = append(got, p.UTC().Format("2006-01-02 15:04"))
			}
			if !slices.Equal(got, tt.periods) {
				t.Errorf("%s: periods got = %v, want = %v", tt.source, got, tt.periods)
			}
		})
	}
}

func TestLongestFrom(t *testing.T) {
	t.Parallel()
	const src = "spec/services/realtime_usage/reports/window_spec.rb:"
	tests := []struct {
		name, source, to, now, want string
	}{
		{"starts on the midnight 30 days before the end, in the time zone", src + "70", "", "2026-08-24 12:00", "2026-07-24 22:00"},
		{"stays within the maximum when a DST change lengthens the days", src + "78", "2026-11-20 22:30", "", "2026-10-20 22:30"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var to, now time.Time
			if tt.to != "" {
				to = utc(t, tt.to)
			}
			if tt.now != "" {
				now = utc(t, tt.now)
			}
			got := realtimeusage.LongestFrom(to, now, paris(t))
			if want := utc(t, tt.want); !got.Equal(want) {
				t.Errorf("%s: got = %s, want = %s", tt.source, got, want)
			}
			if field, code := realtimeusage.NewWindow(got, to, now, paris(t)).Errors(); field != "" {
				t.Errorf("%s: window errors got = %s %s, want = none", tt.source, field, code)
			}
		})
	}
}
