package alert

import (
	"fmt"
	"slices"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/money"
)

// MaxThresholds bounds the thresholds of an alert (lago
// AlertThreshold::SOFT_LIMIT).
const MaxThresholds = 20

// Field error codes of alerts (lago's names).
const (
	// CodeTooManyThresholds: more than [MaxThresholds] thresholds.
	CodeTooManyThresholds = "too_many_thresholds"
	// CodeDuplicateThresholdValues: two thresholds share a value.
	CodeDuplicateThresholdValues = "duplicate_threshold_values"
	// CodeRecurringValueIsNegative: the recurring step is not positive.
	CodeRecurringValueIsNegative = "recurring_value_is_negative"
	// CodeMustBeBlank: the field must be empty for the alert type.
	CodeMustBeBlank = "value_must_be_blank"
	// CodeInvalidType: the alert type does not fit the alerted object.
	CodeInvalidType = "invalid_type"
	// CodeTriggeredIsMandatory: a threshold's notifications leave out
	// triggered.
	CodeTriggeredIsMandatory = "triggered_is_mandatory"
	// CodeRecurringNotSupported: the recurring threshold asks for
	// resolved.
	CodeRecurringNotSupported = "recurring_not_supported"
	// CodeDuplicateThresholdCodes: a threshold that asks for resolved
	// shares its code with another threshold.
	CodeDuplicateThresholdCodes = "duplicate_threshold_codes"
)

// IsWalletType reports whether alerts of type t watch a wallet.
func (t Type) IsWalletType() bool {
	switch t {
	case TypeWalletBalanceAmount, TypeWalletCreditsBalance, TypeWalletOngoingBalanceAmount, TypeWalletCreditsOngoingBalance:
		return true
	default:
		return false
	}
}

// UsesBillableMetric reports whether alerts of type t watch one billable
// metric.
func (t Type) UsesBillableMetric() bool {
	switch t {
	case TypeBillableMetricCurrentUsageAmount, TypeBillableMetricCurrentUsageUnits, TypeBillableMetricLifetimeUsageUnits:
		return true
	default:
		return false
	}
}

// IsCurrentUsage reports whether alerts of type t watch the current
// period's usage, which resets at each period start.
func (t Type) IsCurrentUsage() bool {
	switch t {
	case TypeCurrentUsageAmount, TypeBillableMetricCurrentUsageAmount, TypeBillableMetricCurrentUsageUnits:
		return true
	default:
		return false
	}
}

// IsLifetimeUsage reports whether alerts of type t watch lifetime usage,
// which never resets.
func (t Type) IsLifetimeUsage() bool {
	return t == TypeLifetimeUsageAmount || t == TypeBillableMetricLifetimeUsageUnits
}

// DefaultDirection returns the direction of a new alert of type t:
// decreasing for wallet balances, increasing for usage.
func (t Type) DefaultDirection() Direction {
	if t.IsWalletType() {
		return DirectionDecreasing
	}
	return DirectionIncreasing
}

// Threshold is one threshold of an alert. At most one threshold is
// recurring: it repeats every Value beyond the last one-time threshold.
type Threshold struct {
	// ID identifies the threshold.
	ID core.AlertThresholdID
	// Code is an optional label sent in alert.triggered.
	Code *string
	// Value is the threshold, or the step of a recurring threshold.
	Value money.Decimal
	// Recurring marks the recurring threshold.
	Recurring bool
	// NotifyOn are the threshold's notifications, a set always holding
	// [NotifyOnTriggered]; [NotifyOnResolved] also announces its recovery
	// (domain §19.3). Empty means triggered only.
	NotifyOn []NotifyOn
}

// NormalizeNotifyOn returns the notifications ns as a set in declaration
// order, [NotifyOnTriggered] alone when ns is empty (lago normalizes
// :notify_on).
//
// source: app/models/usage_monitoring/alert_threshold.rb:9-15
func NormalizeNotifyOn(ns []NotifyOn) []NotifyOn {
	if len(ns) == 0 {
		return []NotifyOn{NotifyOnTriggered}
	}
	out := []NotifyOn{}
	for _, v := range NotifyOnValues() {
		if slices.Contains(ns, v) {
			out = append(out, v)
		}
	}
	return out
}

// NotifiesResolved reports whether t announces its recovery.
func (t Threshold) NotifiesResolved() bool {
	return slices.Contains(t.NotifyOn, NotifyOnResolved)
}

// optedIn reports whether t's recovery is announced: a one-time threshold
// with a code asking for resolved.
func (t Threshold) optedIn() bool {
	return !t.Recurring && t.NotifiesResolved() && t.Code != nil && *t.Code != ""
}

// Alert watches a value of a subscription or wallet (domain §19.1). Its
// code is unique per subscription (or wallet).
type Alert struct {
	// ID identifies the alert.
	ID core.AlertID
	// OrganizationID is the owning organization.
	OrganizationID core.OrganizationID
	// Code is unique per subscription or wallet, ≤ 255 characters.
	Code string
	// Name is an optional label.
	Name *string
	// Type is what the alert watches.
	Type Type
	// SubscriptionExternalID is the watched subscription (usage types).
	SubscriptionExternalID string
	// WalletID is the watched wallet (wallet types).
	WalletID core.WalletID
	// BillableMetricID is the watched metric (billable_metric_* types).
	BillableMetricID core.BillableMetricID
	// Direction is the direction in which thresholds are crossed.
	Direction Direction
	// Thresholds are the 1–[MaxThresholds] thresholds.
	Thresholds []Threshold
	// PreviousValue is the value of the last evaluation.
	PreviousValue money.Decimal
	// LastProcessedAt is the instant of the last evaluation.
	LastProcessedAt *time.Time
	// CreatedAt is the creation instant.
	CreatedAt time.Time
	// UpdatedAt is the instant of the last change.
	UpdatedAt time.Time
	// DeletedAt is the instant the alert was discarded; repositories
	// return only alerts not discarded, so it is nil on every read.
	DeletedAt *time.Time
}

// Validate checks the invariants of domain §19.1.
func (a *Alert) Validate() error {
	var v core.Validator
	v.Code("code", a.Code, 255)
	v.OptionalString("name", a.Name, 255)
	if v.Enum("alert_type", a.Type) {
		if a.Type.IsWalletType() {
			v.Check(!a.WalletID.IsZero(), "wallet_id", core.CodeRequired)
			v.Check(a.SubscriptionExternalID == "", "subscription_external_id", CodeMustBeBlank)
		} else {
			v.Required("subscription_external_id", a.SubscriptionExternalID)
			v.Check(a.WalletID.IsZero(), "wallet_id", CodeMustBeBlank)
		}
		if a.Type.UsesBillableMetric() {
			v.Check(!a.BillableMetricID.IsZero(), "billable_metric_id", core.CodeRequired)
		} else {
			v.Check(a.BillableMetricID.IsZero(), "billable_metric_id", CodeMustBeBlank)
		}
		if v.Enum("direction", a.Direction) && a.Direction == DirectionDecreasing {
			v.Check(a.Type.IsWalletType(), "direction", core.CodeForbidden)
		}
	} else {
		v.Enum("direction", a.Direction)
	}
	validateThresholds(&v, a.Thresholds)
	return v.Err()
}

func validateThresholds(v *core.Validator, ths []Threshold) {
	if !v.Check(len(ths) > 0, "thresholds", core.CodeRequired) || !v.Check(len(ths) <= MaxThresholds, "thresholds", CodeTooManyThresholds) {
		return
	}
	recurring := 0
	var values []money.Decimal
	for i, th := range ths {
		if th.Recurring {
			recurring++
			v.Check(th.Value.IsPositive(), indexPath("thresholds", i, "value"), CodeRecurringValueIsNegative)
			continue
		}
		if slices.ContainsFunc(values, th.Value.Equal) {
			v.Add("thresholds", CodeDuplicateThresholdValues)
		}
		values = append(values, th.Value)
		if th.Code != nil {
			v.MaxLen(indexPath("thresholds", i, "code"), *th.Code, 255)
		}
	}
	v.Check(recurring <= 1, "thresholds", core.CodeTooMany)
	validateNotifyOn(v, ths)
}

// validateNotifyOn checks the notifications of ths: known values that
// include triggered; resolved only on a one-time threshold with a code no
// other threshold has.
//
// source: app/services/usage_monitoring/concerns/create_or_update_concern.rb:95-115
func validateNotifyOn(v *core.Validator, ths []Threshold) {
	codes := map[string]int{}
	for _, th := range ths {
		if th.Code != nil && *th.Code != "" {
			codes[*th.Code]++
		}
	}
	duplicate := false
	for i, th := range ths {
		field := indexPath("thresholds", i, "notify_on")
		if !v.Check(!slices.ContainsFunc(th.NotifyOn, func(n NotifyOn) bool { return !n.Valid() }), field, core.CodeInvalid) {
			continue
		}
		if len(th.NotifyOn) > 0 && !v.Check(slices.Contains(th.NotifyOn, NotifyOnTriggered), field, CodeTriggeredIsMandatory) {
			continue
		}
		if !th.NotifiesResolved() {
			continue
		}
		switch {
		case th.Recurring:
			v.Add(field, CodeRecurringNotSupported)
		case th.Code == nil || *th.Code == "":
			v.Add(indexPath("thresholds", i, "code"), core.CodeRequired)
		case codes[*th.Code] > 1:
			duplicate = true
		}
	}
	if duplicate {
		v.Add("thresholds", CodeDuplicateThresholdCodes)
	}
}

// RecurringThreshold returns the recurring threshold, if any.
func (a *Alert) RecurringThreshold() (Threshold, bool) {
	i := slices.IndexFunc(a.Thresholds, func(t Threshold) bool { return t.Recurring })
	if i < 0 {
		return Threshold{}, false
	}
	return a.Thresholds[i], true
}

// OneTimeValues returns the sorted, de-duplicated values of the one-time
// thresholds.
func (a *Alert) OneTimeValues() []money.Decimal {
	var out []money.Decimal
	for _, t := range a.Thresholds {
		if !t.Recurring && !slices.ContainsFunc(out, t.Value.Equal) {
			out = append(out, t.Value)
		}
	}
	slices.SortFunc(out, money.Decimal.Cmp)
	return out
}

// Evaluate compares current with PreviousValue at now (domain §19.2,
// §19.3): it returns the record to keep, or nil, and in every case stores
// current as PreviousValue and now as LastProcessedAt. Crossed thresholds
// give a [KindTriggered] record. Otherwise, unless rebaselined (the
// previous value was reset at a period start, which discards the evidence
// of a recovery), opted-in thresholds that left alarm and whose codes are
// among recorded, the codes of earlier triggered and seeded records, give
// a [KindResolved] record.
//
// source: app/services/usage_monitoring/process_alert_service.rb:45-58,96-118
func (a *Alert) Evaluate(id core.TriggeredAlertID, subscription core.SubscriptionID, current money.Decimal, now time.Time, rebaselined bool, recorded []string) *TriggeredAlert {
	previous := a.PreviousValue
	crossed := Crossed(a, previous, current)
	var out *TriggeredAlert
	switch {
	case len(crossed) > 0:
		out = a.record(id, subscription, KindTriggered, current, previous, a.Format(crossed), now)
	case !rebaselined:
		recovered := a.recovered(previous, current)
		var announced []money.Decimal
		for _, t := range a.Thresholds {
			if t.optedIn() && slices.ContainsFunc(recovered, t.Value.Equal) && slices.Contains(recorded, *t.Code) {
				announced = append(announced, t.Value)
			}
		}
		if len(announced) > 0 {
			out = a.resolution(id, subscription, ResolutionReasonRecovered, current, previous, a.Format(announced), now)
		}
	}
	a.PreviousValue = current
	a.LastProcessedAt = &now
	a.UpdatedAt = now
	return out
}

// record returns a record of a of kind k.
func (a *Alert) record(id core.TriggeredAlertID, subscription core.SubscriptionID, k Kind, current, previous money.Decimal, ths []CrossedThreshold, now time.Time) *TriggeredAlert {
	return &TriggeredAlert{
		ID:                id,
		OrganizationID:    a.OrganizationID,
		AlertID:           a.ID,
		SubscriptionID:    subscription,
		WalletID:          a.WalletID,
		Kind:              k,
		CurrentValue:      current,
		PreviousValue:     previous,
		CrossedThresholds: ths,
		TriggeredAt:       now,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
}

// resolution returns a [KindResolved] record of a closing the alarms of
// ths for reason, with the lines still in alarm at current.
func (a *Alert) resolution(id core.TriggeredAlertID, subscription core.SubscriptionID, reason ResolutionReason, current, previous money.Decimal, ths []CrossedThreshold, now time.Time) *TriggeredAlert {
	t := a.record(id, subscription, KindResolved, current, previous, ths, now)
	t.ResolutionReason = reason
	t.InAlarmThresholds = a.InAlarmLabels(current)
	t.FullyResolved = len(t.InAlarmThresholds) == 0
	return t
}

// Seed returns the [KindSeeded] record of the opted-in thresholds of a
// already in alarm at its PreviousValue whose codes are not among
// recorded, so that their recovery is announced although their crossing
// never was; nil when there are none. subscription is the watched
// subscription (zero for a wallet alert).
//
// source: app/services/usage_monitoring/concerns/create_or_update_concern.rb:44-63
func (a *Alert) Seed(id core.TriggeredAlertID, subscription core.SubscriptionID, recorded []string, now time.Time) *TriggeredAlert {
	var past []money.Decimal
	for _, t := range a.ThresholdsInAlarm(a.PreviousValue) {
		if !slices.Contains(recorded, *t.Code) {
			past = append(past, t.Value)
		}
	}
	if len(past) == 0 {
		return nil
	}
	return a.record(id, subscription, KindSeeded, a.PreviousValue, a.PreviousValue, a.Format(past), now)
}

// CloseEdited returns the [KindResolved] records closing the alarms an
// edit of the thresholds of a closed: before are the opted-in thresholds
// in alarm before the edit ([Alert.ThresholdsInAlarm] of the old alert),
// recorded the codes of the triggered and seeded records. A recorded code
// of before that is no longer in alarm is closed with
// [ResolutionReasonThresholdRemoved] when no threshold has it any more,
// [ResolutionReasonThresholdUpdated] when its threshold still asks for
// resolved, and silently otherwise. ids gives the records' IDs.
//
// source: app/services/usage_monitoring/concerns/create_or_update_concern.rb:65-104
func (a *Alert) CloseEdited(ids func() core.TriggeredAlertID, subscription core.SubscriptionID, before []Threshold, recorded []string, now time.Time) []*TriggeredAlert {
	var still, optedIn, present []string
	for _, t := range a.ThresholdsInAlarm(a.PreviousValue) {
		still = append(still, *t.Code)
	}
	for _, t := range a.Thresholds {
		if t.Code == nil || *t.Code == "" {
			continue
		}
		present = append(present, *t.Code)
		if t.optedIn() {
			optedIn = append(optedIn, *t.Code)
		}
	}
	var updated, removed []CrossedThreshold
	for _, t := range before {
		if !slices.Contains(recorded, *t.Code) || slices.Contains(still, *t.Code) {
			continue
		}
		line := CrossedThreshold{Code: t.Code, Value: t.Value}
		switch {
		case !slices.Contains(present, *t.Code):
			removed = append(removed, line)
		case slices.Contains(optedIn, *t.Code):
			updated = append(updated, line)
		}
	}
	var out []*TriggeredAlert
	for _, g := range []struct {
		reason ResolutionReason
		lines  []CrossedThreshold
	}{{ResolutionReasonThresholdUpdated, updated}, {ResolutionReasonThresholdRemoved, removed}} {
		if len(g.lines) > 0 {
			out = append(out, a.resolution(ids(), subscription, g.reason, a.PreviousValue, a.PreviousValue, g.lines, now))
		}
	}
	return out
}

// InAlarm reports whether the line at value is in alarm when the watched
// value is observed: at or below it for an increasing alert, at or above
// it for a decreasing one.
//
// source: app/models/usage_monitoring/alert.rb:115-121
func (a *Alert) InAlarm(value, observed money.Decimal) bool {
	if a.Direction == DirectionDecreasing {
		return value.Cmp(observed) >= 0
	}
	return value.Cmp(observed) <= 0
}

// recovered returns the one-time values in alarm at previous and not at
// current.
//
// source: app/models/usage_monitoring/alert.rb:111-113
func (a *Alert) recovered(previous, current money.Decimal) []money.Decimal {
	var out []money.Decimal
	for _, v := range a.OneTimeValues() {
		if a.InAlarm(v, previous) && !a.InAlarm(v, current) {
			out = append(out, v)
		}
	}
	return out
}

// ThresholdsInAlarm returns the thresholds of a whose recovery is
// announced (one-time, with a code, asking for resolved) and that are in
// alarm at observed.
//
// source: app/models/usage_monitoring/alert.rb:123-129
func (a *Alert) ThresholdsInAlarm(observed money.Decimal) []Threshold {
	var out []Threshold
	for _, t := range a.Thresholds {
		if t.optedIn() && a.InAlarm(t.Value, observed) {
			out = append(out, t)
		}
	}
	return out
}

// AlarmLines returns the lines of a: the one-time values, then the first
// line of the recurring threshold, one step past the last one-time value
// (before the first for a decreasing alert).
//
// source: app/models/usage_monitoring/alert.rb:141-151
func (a *Alert) AlarmLines() []money.Decimal {
	lines := a.OneTimeValues()
	rec, ok := a.RecurringThreshold()
	if !ok {
		return lines
	}
	var base money.Decimal
	if a.Direction == DirectionDecreasing {
		if len(lines) > 0 {
			base = lines[0]
		}
		return append(lines, base.Sub(rec.Value))
	}
	if len(lines) > 0 {
		base = lines[len(lines)-1]
	}
	return append(lines, base.Add(rec.Value))
}

// InAlarmLabels returns the lines of a in alarm at observed, opted in or
// not, each named by its threshold's code, or by its value when the code
// is empty. No label means the alert is fully resolved.
//
// source: app/models/usage_monitoring/alert.rb:131-139,207-215
func (a *Alert) InAlarmLabels(observed money.Decimal) []string {
	oneTime := a.OneTimeValues()
	rec, _ := a.RecurringThreshold()
	out := []string{}
	for _, v := range a.AlarmLines() {
		if !a.InAlarm(v, observed) {
			continue
		}
		code := rec.Code
		if slices.ContainsFunc(oneTime, v.Equal) {
			i := slices.IndexFunc(a.Thresholds, func(t Threshold) bool { return !t.Recurring && t.Value.Equal(v) })
			code = a.Thresholds[i].Code
		}
		if code != nil && *code != "" {
			out = append(out, *code)
		} else {
			out = append(out, v.String())
		}
	}
	return out
}

// ResetForPeriod sets PreviousValue to zero at the start of a billing
// period for current-usage alerts; other alerts are unchanged.
func (a *Alert) ResetForPeriod(now time.Time) {
	if a.Type.IsCurrentUsage() {
		a.PreviousValue = money.Decimal{}
		a.UpdatedAt = now
	}
}

// RolledOver reports whether the current-usage alert a was last evaluated
// before the usage period starting at from, so the usage it compares
// against belongs to an earlier period; false for other alerts, a zero
// from or an alert never evaluated.
//
// source: app/services/usage_monitoring/process_alert_service.rb:62-68
func (a *Alert) RolledOver(from time.Time) bool {
	return a.Type.IsCurrentUsage() && !from.IsZero() && a.LastProcessedAt != nil && a.LastProcessedAt.Before(from)
}

// ProcessedAt returns the time an evaluation at now of a's usage measured
// over a period ending (exclusive) at to is dated: for a current-usage
// alert, the last instant of that period at the latest, so usage measured
// before a renewal and processed after it still belongs to the old period;
// now otherwise, or when to is zero.
//
// source: app/services/usage_monitoring/process_alert_service.rb:70-77
func (a *Alert) ProcessedAt(now, to time.Time) time.Time {
	if !a.Type.IsCurrentUsage() || to.IsZero() {
		return now
	}
	if last := to.Add(-time.Nanosecond); last.Before(now) {
		return last
	}
	return now
}

// CrossedThreshold is one threshold reported by a triggered alert.
type CrossedThreshold struct {
	// Code is the threshold's code.
	Code *string
	// Value is the crossed value (a multiple of the step for a recurring
	// threshold).
	Value money.Decimal
	// Recurring reports whether the value comes from the recurring
	// threshold.
	Recurring bool
}

// Format describes crossed values (lago formatted_crossed_thresholds):
// values of one-time thresholds first, with their codes, then the other
// values as occurrences of the recurring threshold.
func (a *Alert) Format(values []money.Decimal) []CrossedThreshold {
	oneTime := a.OneTimeValues()
	var regular, recurring []money.Decimal
	for _, v := range values {
		if slices.ContainsFunc(oneTime, v.Equal) {
			regular = append(regular, v)
		} else {
			recurring = append(recurring, v)
		}
	}
	out := []CrossedThreshold{}
	for _, t := range a.Thresholds {
		if !t.Recurring && slices.ContainsFunc(regular, t.Value.Equal) {
			out = append(out, CrossedThreshold{Code: t.Code, Value: t.Value})
		}
	}
	rec, _ := a.RecurringThreshold()
	for _, v := range recurring {
		out = append(out, CrossedThreshold{Code: rec.Code, Value: v, Recurring: true})
	}
	return out
}

// TriggeredAlert records one evaluation that crossed thresholds, an alarm
// that closed, or opted-in thresholds already in alarm when they were set
// (domain §19.2, §19.3).
type TriggeredAlert struct {
	// ID identifies the record.
	ID core.TriggeredAlertID
	// OrganizationID is the owning organization.
	OrganizationID core.OrganizationID
	// AlertID is the alert.
	AlertID core.AlertID
	// SubscriptionID is the watched subscription (usage alerts).
	SubscriptionID core.SubscriptionID
	// WalletID is the watched wallet (wallet alerts).
	WalletID core.WalletID
	// CurrentValue is the evaluated value.
	CurrentValue money.Decimal
	// PreviousValue is the value of the previous evaluation.
	PreviousValue money.Decimal
	// Kind is triggered, resolved or seeded; empty reads as triggered.
	Kind Kind
	// CrossedThresholds are the thresholds crossed (triggered), recovered
	// (resolved) or already in alarm (seeded).
	CrossedThresholds []CrossedThreshold
	// InAlarmThresholds are the labels of the lines still in alarm
	// ([Alert.InAlarmLabels]) of a resolved record.
	InAlarmThresholds []string
	// FullyResolved reports, for a resolved record, that no line is in
	// alarm any more.
	FullyResolved bool
	// ResolutionReason is why a resolved record's alarms closed.
	ResolutionReason ResolutionReason
	// TriggeredAt is the evaluation instant.
	TriggeredAt time.Time
	// CreatedAt is the creation instant.
	CreatedAt time.Time
	// UpdatedAt is the instant of the last change.
	UpdatedAt time.Time
}

func indexPath(list string, i int, field string) string {
	return fmt.Sprintf("%s[%d].%s", list, i, field)
}
