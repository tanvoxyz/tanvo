package alerts_test

import (
	"context"
	"slices"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/alerts"
	"github.com/tanvoxyz/tanvo/libs/billing/billingtest"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/alert"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/webhook"
	"github.com/tanvoxyz/tanvo/libs/money"
)

var both = []alert.NotifyOn{alert.NotifyOnTriggered, alert.NotifyOnResolved}

// coded returns a one-time threshold with code and notifications ns.
func coded(code, value string, ns ...alert.NotifyOn) alert.Threshold {
	return alert.Threshold{Code: ptr(code), Value: money.MustParse(value), NotifyOn: ns}
}

// records returns the triggered, resolved and seeded records of the alert
// id, oldest first.
func (f fixture) records(id core.AlertID) []*alert.TriggeredAlert {
	return billingtest.Read(f.h, func(ctx context.Context, r port.Repos) ([]*alert.TriggeredAlert, error) {
		p, err := r.TriggeredAlerts.List(ctx, f.h.OrgID(), alert.TriggeredFilter{AlertID: id}, core.PageRequest{})
		return p.Items, err
	})
}

// record stores a record of the alert a of kind k for code at value.
func (f fixture) record(a *alerts.View, k alert.Kind, code, value string) {
	t := &alert.TriggeredAlert{
		ID: core.NewID[core.TriggeredAlertID](f.h.IDs), OrganizationID: f.h.OrgID(), AlertID: a.ID, WalletID: a.WalletID,
		SubscriptionID: a.SubscriptionID, Kind: k, CurrentValue: a.PreviousValue, PreviousValue: a.PreviousValue,
		CrossedThresholds: []alert.CrossedThreshold{{Code: ptr(code), Value: money.MustParse(value)}},
		TriggeredAt:       f.h.Now(), CreatedAt: f.h.Now(), UpdatedAt: f.h.Now(),
	}
	f.h.Do(func(ctx context.Context, r port.Repos) error { return r.TriggeredAlerts.Create(ctx, t) })
}

// summary renders records as kind[/reason]:codes.
func summary(ts []*alert.TriggeredAlert) []string {
	out := []string{}
	for _, t := range ts {
		s := string(t.Kind)
		if t.ResolutionReason != "" {
			s += "/" + string(t.ResolutionReason)
		}
		for _, c := range t.CrossedThresholds {
			s += ":" + *c.Code
		}
		out = append(out, s)
	}
	return out
}

func walletAlert(code string, ths ...alert.Threshold) alerts.CreateInput {
	return alerts.CreateInput{Type: alert.TypeWalletCreditsBalance, Code: code, Thresholds: ths}
}

func TestCreateSeeds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, source string
		credits      string
		ths          []alert.Threshold
		want         []string
	}{
		{
			name: "a watched line already past", source: "spec/services/usage_monitoring/create_alert_service_spec.rb:533",
			credits: "0", ths: []alert.Threshold{coded("critical", "0", both...), coded("warn", "1")}, want: []string{"seeded:critical"},
		},
		{
			name: "a watched line not yet past", source: "spec/services/usage_monitoring/create_alert_service_spec.rb:547",
			credits: "50", ths: []alert.Threshold{coded("critical", "0", both...)}, want: []string{},
		},
		{
			name: "a usage alert starts from zero", source: "spec/services/usage_monitoring/create_alert_service_spec.rb:495",
			ths: []alert.Threshold{coded("warning", "80", both...)}, want: []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			owner, in := f.subOwner(), usageInput("first", tt.ths...)
			if tt.credits != "" {
				f.w = f.h.Wallet(f.h.Customer(), tt.credits)
				owner, in = f.walletOwner(), walletAlert("w", tt.ths...)
			}
			v, err := f.s.Create(context.Background(), f.h.OrgID(), owner, in)
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}
			if got := summary(f.records(v.ID)); !slices.Equal(got, tt.want) {
				t.Errorf("records got = %v, want = %v (%s)", got, tt.want, tt.source)
			}
			if got := v.Thresholds[0].NotifyOn; !slices.Equal(got, both) {
				t.Errorf("notify_on got = %v, want = %v (%s)", got, both, tt.source)
			}
			if n := len(f.h.Webhooks()); n != 0 {
				t.Errorf("webhooks got = %v, want = none (%s)", f.h.Webhooks(), tt.source)
			}
		})
	}
}

func TestUpdateResolves(t *testing.T) {
	t.Parallel()
	const src = "spec/services/usage_monitoring/update_alert_service_spec.rb:"
	tests := []struct {
		name, source string
		announced    string
		update       []alert.Threshold
		want         []string
		fully        bool
	}{
		{name: "an edit moves an announced line out of alarm", source: src + "188", announced: "low", update: []alert.Threshold{coded("low", "30", both...)}, want: []string{"resolved/threshold_updated:low"}, fully: true},
		{name: "the edit removes the line", source: src + "199", announced: "low", update: []alert.Threshold{coded("empty", "10", both...)}, want: []string{"resolved/threshold_removed:low"}, fully: true},
		{name: "the edit keeps the line in alarm", source: src + "218", announced: "low", update: []alert.Threshold{coded("low", "80", both...)}},
		{name: "the edit opts the line out", source: src + "227", announced: "low", update: []alert.Threshold{coded("low", "30", alert.NotifyOnTriggered)}},
		{name: "the edit leaves notify_on out", source: src + "236", announced: "low", update: []alert.Threshold{coded("low", "30")}, want: []string{"resolved/threshold_updated:low"}, fully: true},
		{name: "no alarm was announced for the line", source: src + "247", announced: "other", update: []alert.Threshold{coded("low", "30", both...)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			f.w = f.h.Wallet(f.h.Customer(), "50")
			ctx := context.Background()
			v, err := f.s.Create(ctx, f.h.OrgID(), f.walletOwner(), walletAlert("w", coded("high", "1000")))
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}
			// The line at 100 is opted in and in alarm at 50, announced
			// under tt.announced.
			f.h.Do(func(ctx context.Context, r port.Repos) error {
				a, err := r.Alerts.Get(ctx, f.h.OrgID(), v.ID)
				if err != nil {
					return err
				}
				a.Thresholds = []alert.Threshold{coded("low", "100", both...)}
				a.Thresholds[0].ID = core.NewID[core.AlertThresholdID](f.h.IDs)
				return r.Alerts.Update(ctx, a)
			})
			f.record(v, alert.KindTriggered, tt.announced, "100")
			before := len(f.h.Webhooks())
			if _, err := f.s.Update(ctx, f.h.OrgID(), f.walletOwner(), alerts.Ref{ID: v.ID}, alerts.UpdateInput{Thresholds: core.Some(tt.update)}); err != nil {
				t.Fatalf("Update() error = %v", err)
			}
			var resolved []*alert.TriggeredAlert
			for _, r := range f.records(v.ID) {
				if r.Kind == alert.KindResolved {
					resolved = append(resolved, r)
				}
			}
			want := tt.want
			if want == nil {
				want = []string{}
			}
			if got := summary(resolved); !slices.Equal(got, want) {
				t.Fatalf("resolutions got = %v, want = %v (%s)", got, want, tt.source)
			}
			if n := slices.Index(f.h.Webhooks()[before:], webhook.EventTypeAlertResolved) >= 0; n != (len(want) > 0) {
				t.Errorf("alert.resolved sent got = %v, want = %v (%s)", n, len(want) > 0, tt.source)
			}
			for _, r := range resolved {
				if r.FullyResolved != tt.fully || len(r.InAlarmThresholds) != 0 {
					t.Errorf("resolution got = fully %v, in alarm %v, want = fully %v, none (%s)", r.FullyResolved, r.InAlarmThresholds, tt.fully, tt.source)
				}
			}
		})
	}
}

func TestUpdateNotifyOn(t *testing.T) {
	t.Parallel()
	const src = "spec/services/usage_monitoring/update_alert_service_spec.rb:"
	triggered := []alert.NotifyOn{alert.NotifyOnTriggered}
	tests := []struct {
		name, source string
		update       []alert.Threshold
		want         [][]alert.NotifyOn
	}{
		{name: "left out keeps the opt-in", source: src + "262", update: []alert.Threshold{coded("warn", "20")}, want: [][]alert.NotifyOn{both}},
		{name: "explicit opt-out honored", source: src + "270", update: []alert.Threshold{coded("warn", "20", alert.NotifyOnTriggered)}, want: [][]alert.NotifyOn{triggered}},
		{name: "renamed falls back to the default", source: src + "279", update: []alert.Threshold{coded("renamed", "20")}, want: [][]alert.NotifyOn{triggered}},
		{name: "recurring falls back to the default", source: src + "288", update: []alert.Threshold{{Code: ptr("warn"), Value: money.MustParse("20"), Recurring: true}}, want: [][]alert.NotifyOn{triggered}},
		{name: "code sent twice keeps the default", source: src + "297", update: []alert.Threshold{coded("warn", "10"), coded("warn", "20")}, want: [][]alert.NotifyOn{triggered, triggered}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			ctx := context.Background()
			v, err := f.s.Create(ctx, f.h.OrgID(), f.subOwner(), usageInput("u", coded("warn", "10", both...)))
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}
			got, err := f.s.Update(ctx, f.h.OrgID(), f.subOwner(), alerts.Ref{ID: v.ID}, alerts.UpdateInput{Thresholds: core.Some(tt.update)})
			if err != nil {
				t.Fatalf("Update() error = %v (%s)", err, tt.source)
			}
			reloaded, err := f.s.Get(ctx, f.h.OrgID(), f.subOwner(), alerts.Ref{ID: got.ID})
			if err != nil {
				t.Fatal(err)
			}
			for i, th := range reloaded.Thresholds {
				if !slices.Equal(th.NotifyOn, tt.want[i]) {
					t.Errorf("thresholds[%d].notify_on got = %v, want = %v (%s)", i, th.NotifyOn, tt.want[i], tt.source)
				}
			}
		})
	}
}

// Opting in a line already past, or keeping an opt-in through its code,
// records a silent alarm; an alarm on record is not seeded again.
func TestUpdateSeeds(t *testing.T) {
	t.Parallel()
	const src = "spec/services/usage_monitoring/update_alert_service_spec.rb:"
	tests := []struct {
		name, source string
		old          alert.Threshold
		recorded     bool
		update       alert.Threshold
		want         []string
	}{
		{name: "opted in while already past", source: src + "133", old: coded("other", "100"), update: coded("critical", "100", both...), want: []string{"seeded:critical"}},
		{name: "an alarm already on record", source: src + "146", old: coded("other", "100"), recorded: true, update: coded("critical", "100", both...), want: []string{"triggered:critical"}},
		{name: "inherited opt-in", source: src + "312", old: coded("critical", "100", both...), update: coded("critical", "150"), want: []string{"seeded:critical"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			f.w = f.h.Wallet(f.h.Customer(), "0")
			ctx := context.Background()
			v, err := f.s.Create(ctx, f.h.OrgID(), f.walletOwner(), walletAlert("w", tt.old))
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}
			if tt.recorded {
				f.record(v, alert.KindTriggered, "critical", "100")
			}
			before := len(f.h.Webhooks())
			if _, err := f.s.Update(ctx, f.h.OrgID(), f.walletOwner(), alerts.Ref{ID: v.ID}, alerts.UpdateInput{Thresholds: core.Some([]alert.Threshold{tt.update})}); err != nil {
				t.Fatalf("Update() error = %v", err)
			}
			if got := summary(f.records(v.ID)); !slices.Equal(got, tt.want) {
				t.Errorf("records got = %v, want = %v (%s)", got, tt.want, tt.source)
			}
			if slices.Contains(f.h.Webhooks()[before:], webhook.EventTypeAlertResolved) {
				t.Errorf("webhooks got = %v, want = no alert.resolved (%s)", f.h.Webhooks()[before:], tt.source)
			}
		})
	}
}
