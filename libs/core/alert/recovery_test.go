package alert

import (
	"slices"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// optIn returns ths with every one-time threshold asking for resolved.
func optIn(ths []Threshold) []Threshold {
	for i := range ths {
		if !ths[i].Recurring {
			ths[i].NotifyOn = []NotifyOn{NotifyOnTriggered, NotifyOnResolved}
		}
	}
	return ths
}

func TestRecovered(t *testing.T) {
	tests := []struct {
		name, source      string
		dir               Direction
		thresholds        []string
		recurring         []string
		previous, current int64
		want              []string
	}{
		{"lines left behind on the way down", "spec/models/usage_monitoring/alert_spec.rb:257", DirectionIncreasing, []string{"10", "30", "50"}, nil, 55, 20, []string{"30", "50"}},
		{"landing exactly on a line keeps it", "spec/models/usage_monitoring/alert_spec.rb:261", DirectionIncreasing, []string{"10", "30", "50"}, nil, 55, 30, []string{"50"}},
		{"value did not fall", "spec/models/usage_monitoring/alert_spec.rb:268", DirectionIncreasing, []string{"10", "30", "50"}, nil, 20, 25, []string{}},
		{"recurring lines ignored", "spec/models/usage_monitoring/alert_spec.rb:276", DirectionIncreasing, []string{"10", "30", "50"}, []string{"20"}, 55, 5, []string{"10", "30", "50"}},
		{"lines left behind on the way up", "spec/models/usage_monitoring/alert_spec.rb:287", DirectionDecreasing, []string{"100", "500"}, nil, 0, 600, []string{"100", "500"}},
		{"balance landing exactly on a line keeps it", "spec/models/usage_monitoring/alert_spec.rb:291", DirectionDecreasing, []string{"100", "500"}, nil, 0, 500, []string{"100"}},
		{"balance did not rise", "spec/models/usage_monitoring/alert_spec.rb:298", DirectionDecreasing, []string{"100", "500"}, nil, 600, 550, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &Alert{Direction: tt.dir, Thresholds: thresholdsOf(t, tt.thresholds, tt.recurring...)}
			got := strs(a.recovered(money.NewFromInt(tt.previous), money.NewFromInt(tt.current)))
			if !slices.Equal(got, tt.want) {
				t.Errorf("recovered() got = %v, want = %v (%s)", got, tt.want, tt.source)
			}
		})
	}
}

func TestInAlarm(t *testing.T) {
	tests := []struct {
		name, source    string
		dir             Direction
		value, observed int64
		want            bool
	}{
		{"increasing at the line", "spec/models/usage_monitoring/alert_spec.rb:309", DirectionIncreasing, 10, 10, true},
		{"increasing above", "spec/models/usage_monitoring/alert_spec.rb:310", DirectionIncreasing, 10, 11, true},
		{"increasing below", "spec/models/usage_monitoring/alert_spec.rb:311", DirectionIncreasing, 10, 9, false},
		{"decreasing at the line", "spec/models/usage_monitoring/alert_spec.rb:319", DirectionDecreasing, 100, 100, true},
		{"decreasing below", "spec/models/usage_monitoring/alert_spec.rb:320", DirectionDecreasing, 100, 99, true},
		{"decreasing above", "spec/models/usage_monitoring/alert_spec.rb:321", DirectionDecreasing, 100, 101, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &Alert{Direction: tt.dir}
			if got := a.InAlarm(money.NewFromInt(tt.value), money.NewFromInt(tt.observed)); got != tt.want {
				t.Errorf("InAlarm(%d, %d) got = %v, want = %v (%s)", tt.value, tt.observed, got, tt.want, tt.source)
			}
		})
	}
}

func TestInAlarmLabels(t *testing.T) {
	labels := &Alert{Direction: DirectionIncreasing, Thresholds: []Threshold{
		{Code: ptr("rec"), Value: money.NewFromInt(50), Recurring: true},
		{Code: ptr("warn"), Value: money.NewFromInt(10)},
		{Value: money.NewFromInt(20)},
	}}
	tests := []struct {
		name, source string
		alert        *Alert
		observed     int64
		want         []string
	}{
		{"a line in alarm of any threshold", "spec/models/usage_monitoring/alert_spec.rb:329", &Alert{Direction: DirectionIncreasing, Thresholds: thresholdsOf(t, []string{"10", "30"})}, 15, []string{"warn10"}},
		{"every line clear", "spec/models/usage_monitoring/alert_spec.rb:333", &Alert{Direction: DirectionIncreasing, Thresholds: thresholdsOf(t, []string{"10", "30"})}, 5, []string{}},
		{"recurring step from the last one-time threshold, clear", "spec/models/usage_monitoring/alert_spec.rb:341", &Alert{Direction: DirectionIncreasing, Thresholds: thresholdsOf(t, []string{"10"}, "5")}, 7, []string{}},
		{"recurring step from the last one-time threshold, in alarm", "spec/models/usage_monitoring/alert_spec.rb:342", &Alert{Direction: DirectionIncreasing, Thresholds: thresholdsOf(t, []string{"10"}, "5")}, 15, []string{"warn10", "rec"}},
		{"decreasing recurring step from the first threshold, clear", "spec/models/usage_monitoring/alert_spec.rb:350", &Alert{Direction: DirectionDecreasing, Thresholds: thresholdsOf(t, []string{"100"}, "30")}, 120, []string{}},
		{"decreasing recurring step from the first threshold, in alarm", "spec/models/usage_monitoring/alert_spec.rb:351", &Alert{Direction: DirectionDecreasing, Thresholds: thresholdsOf(t, []string{"100"}, "30")}, 70, []string{"warn100", "rec"}},
		{"named by code, or by value without one", "spec/models/usage_monitoring/alert_spec.rb:365", labels, 25, []string{"warn", "20"}},
		{"includes the first recurring line", "spec/models/usage_monitoring/alert_spec.rb:369", labels, 75, []string{"warn", "20", "rec"}},
		{"empty once every line is clear", "spec/models/usage_monitoring/alert_spec.rb:373", labels, 5, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.alert.InAlarmLabels(money.NewFromInt(tt.observed)); !slices.Equal(got, tt.want) {
				t.Errorf("InAlarmLabels(%d) got = %v, want = %v (%s)", tt.observed, got, tt.want, tt.source)
			}
		})
	}
}

func TestNormalizeNotifyOn(t *testing.T) {
	tests := []struct {
		name, source string
		in           []NotifyOn
		want         []NotifyOn
		resolved     bool
	}{
		{"triggered only by default", "spec/models/usage_monitoring/alert_threshold_spec.rb:15", nil, []NotifyOn{NotifyOnTriggered}, false},
		{"duplicates dropped, one order", "spec/models/usage_monitoring/alert_threshold_spec.rb:19", []NotifyOn{NotifyOnResolved, NotifyOnTriggered, NotifyOnResolved}, []NotifyOn{NotifyOnTriggered, NotifyOnResolved}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NormalizeNotifyOn(tt.in)
			if !slices.Equal(got, tt.want) {
				t.Errorf("NormalizeNotifyOn(%v) got = %v, want = %v (%s)", tt.in, got, tt.want, tt.source)
			}
			if r := (Threshold{NotifyOn: got}).NotifiesResolved(); r != tt.resolved {
				t.Errorf("NotifiesResolved() got = %v, want = %v (%s)", r, tt.resolved, tt.source)
			}
		})
	}
}

// Evaluations record a recovery of opted-in thresholds whose alarm was
// recorded, except across a period reset.
//
// source: spec/services/usage_monitoring/process_alert_service_spec.rb
func TestEvaluateResolution(t *testing.T) {
	id := core.MustParseID[core.TriggeredAlertID]("0190a0a0-0000-7000-8000-000000000004")
	tests := []struct {
		name        string
		optIn       bool
		previous    int64
		current     int64
		rebaselined bool
		recorded    []string
		kind        Kind
		crossed     []string
		inAlarm     []string
		fully       bool
	}{
		{name: "recovery of announced lines", optIn: true, previous: 55, current: 20, recorded: []string{"warn30", "warn50"}, kind: KindResolved, crossed: []string{"warn30", "warn50"}, inAlarm: []string{"warn10"}},
		{name: "fully resolved", optIn: true, previous: 55, current: 5, recorded: []string{"warn10", "warn30", "warn50"}, kind: KindResolved, crossed: []string{"warn10", "warn30", "warn50"}, inAlarm: []string{}, fully: true},
		{name: "only recorded codes are announced", optIn: true, previous: 55, current: 20, recorded: []string{"warn50"}, kind: KindResolved, crossed: []string{"warn50"}, inAlarm: []string{"warn10"}},
		{name: "nothing recorded", optIn: true, previous: 55, current: 20},
		{name: "not opted in", previous: 55, current: 20, recorded: []string{"warn30", "warn50"}},
		{name: "rebaselined", optIn: true, previous: 55, current: 20, rebaselined: true, recorded: []string{"warn30", "warn50"}},
		{name: "a crossing wins", optIn: true, previous: 20, current: 35, recorded: []string{"warn10"}, kind: KindTriggered, crossed: []string{"warn30"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ths := thresholdsOf(t, []string{"10", "30", "50"})
			if tt.optIn {
				ths = optIn(ths)
			}
			a := &Alert{Direction: DirectionIncreasing, Type: TypeCurrentUsageAmount, Thresholds: ths, PreviousValue: money.NewFromInt(tt.previous)}
			got := a.Evaluate(id, core.SubscriptionID{}, money.NewFromInt(tt.current), testNow, tt.rebaselined, tt.recorded)
			if !a.PreviousValue.Equal(money.NewFromInt(tt.current)) {
				t.Errorf("PreviousValue got = %v, want = %d", a.PreviousValue, tt.current)
			}
			if tt.kind == "" {
				if got != nil {
					t.Fatalf("Evaluate() got = %+v, want = nil", got)
				}
				return
			}
			if got == nil || got.Kind != tt.kind {
				t.Fatalf("Evaluate() got = %+v, want = kind %s", got, tt.kind)
			}
			var codes []string
			for _, c := range got.CrossedThresholds {
				codes = append(codes, *c.Code)
			}
			if !slices.Equal(codes, tt.crossed) {
				t.Errorf("thresholds got = %v, want = %v", codes, tt.crossed)
			}
			if tt.kind != KindResolved {
				return
			}
			if got.ResolutionReason != ResolutionReasonRecovered || !slices.Equal(got.InAlarmThresholds, tt.inAlarm) || got.FullyResolved != tt.fully {
				t.Errorf("resolution got = %s, %v, %v, want = recovered, %v, %v", got.ResolutionReason, got.InAlarmThresholds, got.FullyResolved, tt.inAlarm, tt.fully)
			}
		})
	}
}

// Opted-in thresholds already in alarm are seeded unless recorded.
//
// source: spec/services/usage_monitoring/create_alert_service_spec.rb
func TestSeed(t *testing.T) {
	id := core.MustParseID[core.TriggeredAlertID]("0190a0a0-0000-7000-8000-000000000004")
	tests := []struct {
		name     string
		dir      Direction
		previous int64
		recorded []string
		want     []string
	}{
		{name: "decreasing alert below lines", dir: DirectionDecreasing, previous: 20, want: []string{"warn30", "warn50"}},
		{name: "recorded codes skipped", dir: DirectionDecreasing, previous: 20, recorded: []string{"warn30"}, want: []string{"warn50"}},
		{name: "nothing in alarm", dir: DirectionDecreasing, previous: 100},
		{name: "increasing alert above lines", dir: DirectionIncreasing, previous: 35, want: []string{"warn10", "warn30"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &Alert{Direction: tt.dir, Thresholds: optIn(thresholdsOf(t, []string{"10", "30", "50"})), PreviousValue: money.NewFromInt(tt.previous)}
			got := a.Seed(id, core.SubscriptionID{}, tt.recorded, testNow)
			if tt.want == nil {
				if got != nil {
					t.Fatalf("Seed() got = %+v, want = nil", got)
				}
				return
			}
			var codes []string
			for _, c := range got.CrossedThresholds {
				codes = append(codes, *c.Code)
			}
			if got.Kind != KindSeeded || !slices.Equal(codes, tt.want) || !got.CurrentValue.Equal(a.PreviousValue) {
				t.Errorf("Seed() got = %s %v at %v, want = seeded %v at %d", got.Kind, codes, got.CurrentValue, tt.want, tt.previous)
			}
		})
	}
}

// An edit closes the announced alarms it takes out of alarm.
//
// source: spec/services/usage_monitoring/update_alert_service_spec.rb
func TestCloseEdited(t *testing.T) {
	ids := func() core.TriggeredAlertID {
		return core.MustParseID[core.TriggeredAlertID]("0190a0a0-0000-7000-8000-000000000004")
	}
	before := optIn(thresholdsOf(t, []string{"10", "30"}))
	tests := []struct {
		name     string
		after    []Threshold
		recorded []string
		want     []string
	}{
		{name: "threshold moved above the value", after: optIn([]Threshold{{Code: ptr("warn10"), Value: money.NewFromInt(10)}, {Code: ptr("warn30"), Value: money.NewFromInt(60)}}), recorded: []string{"warn10", "warn30"}, want: []string{"threshold_updated:warn30:30"}},
		{name: "threshold removed", after: optIn(thresholdsOf(t, []string{"10"})), recorded: []string{"warn10", "warn30"}, want: []string{"threshold_removed:warn30:30"}},
		{name: "opted out", after: []Threshold{{Code: ptr("warn10"), Value: money.NewFromInt(10)}, {Code: ptr("warn30"), Value: money.NewFromInt(60)}}, recorded: []string{"warn10", "warn30"}},
		{name: "not recorded", after: optIn(thresholdsOf(t, []string{"10"})), recorded: []string{"warn10"}},
		{name: "still in alarm", after: optIn(thresholdsOf(t, []string{"10", "30"})), recorded: []string{"warn10", "warn30"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &Alert{Direction: DirectionIncreasing, Thresholds: tt.after, PreviousValue: money.NewFromInt(40)}
			got := []string{}
			for _, r := range a.CloseEdited(ids, core.SubscriptionID{}, before, tt.recorded, testNow) {
				if r.Kind != KindResolved {
					t.Errorf("kind got = %s, want = resolved", r.Kind)
				}
				for _, c := range r.CrossedThresholds {
					got = append(got, string(r.ResolutionReason)+":"+*c.Code+":"+c.Value.String())
				}
			}
			if tt.want == nil {
				tt.want = []string{}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("CloseEdited() got = %v, want = %v", got, tt.want)
			}
		})
	}
}

func TestValidateNotifyOn(t *testing.T) {
	both := []NotifyOn{NotifyOnTriggered, NotifyOnResolved}
	tests := []struct {
		name, source string
		thresholds   []Threshold
		want         []string
	}{
		{"coded threshold opted in", "spec/services/usage_monitoring/create_alert_service_spec.rb:159", []Threshold{{Code: ptr("warn"), Value: money.NewFromInt(10), NotifyOn: both}}, []string{}},
		{"default", "spec/services/usage_monitoring/create_alert_service_spec.rb:167", []Threshold{{Code: ptr("warn"), Value: money.NewFromInt(10)}}, []string{}},
		{"unknown value", "spec/services/usage_monitoring/create_alert_service_spec.rb:175", []Threshold{{Code: ptr("warn"), Value: money.NewFromInt(10), NotifyOn: []NotifyOn{NotifyOnTriggered, "exploded"}}}, []string{"thresholds[0].notify_on: invalid_value"}},
		{"triggered dropped", "spec/services/usage_monitoring/create_alert_service_spec.rb:183", []Threshold{{Code: ptr("warn"), Value: money.NewFromInt(10), NotifyOn: []NotifyOn{NotifyOnResolved}}}, []string{"thresholds[0].notify_on: triggered_is_mandatory"}},
		{"opted in without a code", "spec/services/usage_monitoring/create_alert_service_spec.rb:191", []Threshold{{Value: money.NewFromInt(10), NotifyOn: both}}, []string{"thresholds[0].code: value_is_mandatory"}},
		{"code reused within the alert", "spec/services/usage_monitoring/create_alert_service_spec.rb:199", []Threshold{{Code: ptr("warn"), Value: money.NewFromInt(10), NotifyOn: both}, {Code: ptr("warn"), Value: money.NewFromInt(20)}}, []string{"thresholds: duplicate_threshold_codes"}},
		{"code shared without opting in", "spec/services/usage_monitoring/create_alert_service_spec.rb:210", []Threshold{{Code: ptr("final"), Value: money.NewFromInt(30), NotifyOn: both}, {Code: ptr("warn"), Value: money.NewFromInt(10)}, {Code: ptr("warn"), Value: money.NewFromInt(20)}}, []string{}},
		{"recurring opted in", "spec/services/usage_monitoring/create_alert_service_spec.rb:269", []Threshold{{Code: ptr("warn"), Value: money.NewFromInt(10), Recurring: true, NotifyOn: both}}, []string{"thresholds[0].notify_on: recurring_not_supported"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &Alert{Code: "c", Type: TypeCurrentUsageAmount, SubscriptionExternalID: "sub", Direction: DirectionIncreasing, Thresholds: tt.thresholds}
			got := []string{}
			for _, fe := range core.FieldErrors(a.Validate()) {
				got = append(got, fe.String())
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("Validate() got = %v, want = %v (%s)", got, tt.want, tt.source)
			}
		})
	}
}
