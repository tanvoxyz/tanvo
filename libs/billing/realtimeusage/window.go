package realtimeusage

import (
	"time"

	"github.com/tanvoxyz/tanvo/libs/metering"
)

// Window limits (lago RealtimeUsage::Reports::Window).
const (
	// HourlyLimit is the longest window read by the hour; longer ones are
	// read by the day.
	HourlyLimit = 48 * time.Hour
	// MaxDuration is the longest window.
	MaxDuration = 31 * 24 * time.Hour
	// DefaultDuration is the length of a window without a start.
	DefaultDuration = 24 * time.Hour
)

// Granularity is the length of the periods of a window.
type Granularity string

// The granularities of a window.
const (
	// GranularityHour cuts a window of at most [HourlyLimit] into hours.
	GranularityHour Granularity = "hour"
	// GranularityDay cuts a longer window into days.
	GranularityDay Granularity = "day"
)

// The field error codes of the reports (lago validation_failure).
const (
	// CodeInvalidWindow: the window does not end after it starts (on
	// "from").
	CodeInvalidWindow = "invalid_window"
	// CodeWindowTooLong: the window spans more than [MaxDuration] (on
	// "to").
	CodeWindowTooLong = "window_too_long"
	// CodeUnsupportedAggregationType: the metric is not served by the
	// buckets (on "billable_metric_code").
	CodeUnsupportedAggregationType = "unsupported_aggregation_type"
	// CodeInvalidDimensionKey: the folded series named as a dimension (on
	// "dimension_keys").
	CodeInvalidDimensionKey = "invalid_dimension_key"
)

// Window is the span a report reads and the periods it is cut into: short
// spans by the hour, longer ones by the day, so that a chart never carries
// more than a few dozen bars.
//
// source: app/services/realtime_usage/reports/window.rb
type Window struct {
	from, to time.Time
	loc      *time.Location
}

// NewWindow returns the window [from, to) in loc: to defaults to now and
// from to [DefaultDuration] before to.
func NewWindow(from, to, now time.Time, loc *time.Location) Window {
	if to.IsZero() {
		to = now
	}
	if from.IsZero() {
		from = to.Add(-DefaultDuration)
	}
	if loc == nil {
		loc = time.UTC
	}
	return Window{from: from.UTC(), to: to.UTC(), loc: loc}
}

// LongestFrom returns the start of the longest window ending at to (now
// when zero): the day wall in loc [MaxDuration] less a day before to's
// day, unless a DST change makes those days longer than the maximum.
//
// source: app/services/realtime_usage/reports/window.rb:17-24
func LongestFrom(to, now time.Time, loc *time.Location) time.Time {
	if to.IsZero() {
		to = now
	}
	if loc == nil {
		loc = time.UTC
	}
	l := to.In(loc)
	wall := time.Date(l.Year(), l.Month(), l.Day()-int(MaxDuration/(24*time.Hour))+1, 0, 0, 0, 0, loc)
	if floor := to.Add(-MaxDuration); floor.After(wall) {
		return floor.UTC()
	}
	return wall.UTC()
}

// Errors returns the field and code of an invalid window, or "" and "".
//
// source: app/services/realtime_usage/reports/window.rb:32-37
func (w Window) Errors() (field, code string) {
	switch {
	case !w.from.Before(w.to):
		return "from", CodeInvalidWindow
	case w.to.Sub(w.from) > MaxDuration:
		return "to", CodeWindowTooLong
	}
	return "", ""
}

// Granularity returns the length of the periods.
func (w Window) Granularity() Granularity {
	if w.to.Sub(w.from) > HourlyLimit {
		return GranularityDay
	}
	return GranularityHour
}

// Location returns the time zone of the periods.
func (w Window) Location() *time.Location { return w.loc }

// Start returns the start of the read: the bucket wall at or before from.
// A day read from 18:00 thus does not count the morning, even though its
// first period opens at midnight.
func (w Window) Start() time.Time { return metering.BucketFloor(w.from) }

// End returns the end of the read: the bucket wall at or after to, as a
// bucket is summed whole.
func (w Window) End() time.Time { return metering.BucketCeil(w.to) }

// Period returns the start of the period holding t: its hour or its day
// in the window's time zone, in UTC.
func (w Window) Period(t time.Time) time.Time {
	l := t.In(w.loc)
	if w.Granularity() == GranularityDay {
		// A midnight repeated by a DST change resolves to either one:
		// keep the one at or before t.
		p := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, w.loc)
		for p.After(t) {
			p = p.Add(-time.Hour)
		}
		return p.UTC()
	}
	// The hour is cut in absolute time, as a repeated hour would resolve
	// to either occurrence: every offset in use is whole minutes.
	into := time.Duration(l.Minute())*time.Minute + time.Duration(l.Second())*time.Second + time.Duration(l.Nanosecond())
	return t.Add(-into).UTC()
}

// Periods returns the start of every period of the window, from the one
// holding from up to the end, so that a period without usage still gets
// its point. Day walls follow DST.
//
// source: app/services/realtime_usage/reports/window.rb:52-66
func (w Window) Periods() []time.Time {
	var out []time.Time
	end := w.End()
	for p := w.Period(w.from); p.Before(end); p = w.next(p) {
		out = append(out, p)
	}
	return out
}

// next returns the period after the period p.
func (w Window) next(p time.Time) time.Time {
	l := p.In(w.loc)
	if w.Granularity() == GranularityDay {
		return time.Date(l.Year(), l.Month(), l.Day()+1, 0, 0, 0, 0, w.loc).UTC()
	}
	return p.Add(time.Hour)
}
