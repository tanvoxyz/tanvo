package usageattribution_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/attribution"
	"github.com/tanvoxyz/tanvo/libs/core/customer"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/core/subscription"
	"github.com/tanvoxyz/tanvo/libs/period"

	"github.com/tanvoxyz/tanvo/libs/billing/usageattribution"
)

const trackSpec = "spec/services/usage_attribution_values/track_service_spec.rb:"

// trackFixture is the tree department > team > user and the flat type
// model of track_service_spec.rb:8-18, with a customer's subscription.
type trackFixture struct {
	fixture
	cust                          *customer.Customer
	sub                           *subscription.Subscription
	department, team, user, model *attribution.Type
}

var seenAt = time.Date(2026, 9, 10, 10, 0, 0, 0, time.UTC)

func newTrackFixture(t *testing.T) *trackFixture {
	t.Helper()
	f := &trackFixture{fixture: setup(t)}
	f.cust = f.h.Customer()
	f.sub = f.h.Subscription(f.cust, f.h.Plan(period.Monthly, 0))
	f.department = f.create(t, "department", attribution.RoleHierarchical, none)
	f.team = f.create(t, "team", attribution.RoleHierarchical, f.department.ID)
	f.user = f.create(t, "user", attribution.RoleHierarchical, f.team.ID)
	f.model = f.create(t, "model", attribution.RoleFlat, none)
	f.h.Clock.Set(now)
	return f
}

func (f *trackFixture) entry(labels map[string]string, at time.Duration) usageattribution.TrackEntry {
	return usageattribution.TrackEntry{SubscriptionID: f.sub.ID, Labels: labels, Timestamp: seenAt.Add(at)}
}

func (f *trackFixture) track(t *testing.T, entries ...usageattribution.TrackEntry) {
	t.Helper()
	if err := f.s.Track(t.Context(), f.h.OrgID(), entries); err != nil {
		t.Fatalf("Track() error = %v", err)
	}
}

// value returns the value of the type, deleted or not; nil when none.
func (f *trackFixture) value(t *testing.T, typ *attribution.Type, v string) *attribution.Value {
	t.Helper()
	var out *attribution.Value
	f.h.Do(func(ctx context.Context, r port.Repos) error {
		got, err := r.UsageAttributionValues.GetByValue(ctx, f.h.OrgID(), f.cust.ID, typ.ID, v)
		if err != nil && !errors.Is(err, core.ErrNotFound) {
			return err
		}
		out = got
		return nil
	})
	return out
}

// stored returns the customer's values of the fixture's types, sorted.
func (f *trackFixture) stored(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, typ := range []*attribution.Type{f.department, f.team, f.user, f.model} {
		for _, v := range []string{"rnd", "sales", "eng", "data", "alice", "bob", "opus"} {
			if f.value(t, typ, v) != nil {
				out = append(out, typ.Code+":"+v)
			}
		}
	}
	slices.Sort(out)
	return out
}

// parent returns the "type:value" of v's parent; "" for a root.
func (f *trackFixture) parent(t *testing.T, v *attribution.Value) string {
	t.Helper()
	if v == nil {
		t.Fatal("value got = none, want = one")
	}
	if v.ParentID.IsZero() {
		return ""
	}
	var out string
	f.h.Do(func(ctx context.Context, r port.Repos) error {
		p, err := r.UsageAttributionValues.Get(ctx, f.h.OrgID(), v.ParentID)
		if err != nil {
			return err
		}
		for _, typ := range []*attribution.Type{f.department, f.team, f.user, f.model} {
			if typ.ID == p.TypeID {
				out = typ.Code + ":" + p.Value
			}
		}
		return nil
	})
	return out
}

var fullChain = map[string]string{"department": "rnd", "team": "eng", "user": "alice", "model": "opus"}

func with(labels map[string]string, k, v string) map[string]string {
	out := map[string]string{}
	for key, val := range labels {
		out[key] = val
	}
	out[k] = v
	return out
}

func TestTrackPlacesValues(t *testing.T) {
	partial := map[string]string{"department": "rnd", "user": "alice"}
	tests := []struct {
		source string
		name   string
		// before are tracked first, one call each; entries then.
		before   [][]map[string]string
		beforeAt []time.Duration
		labels   []map[string]string
		at       []time.Duration
		// want is the parent of user:alice.
		want string
	}{
		{source: trackSpec + "35", name: "links the values of the chain to their parents", labels: []map[string]string{fullChain}, at: []time.Duration{0}, want: "team:eng"},
		{source: trackSpec + "67", name: "creates the values of a partial chain without the missing parent", labels: []map[string]string{partial}, at: []time.Duration{0}, want: ""},
		{
			source: trackSpec + "109", name: "moves a value under the parent of a more recent event",
			before: [][]map[string]string{{fullChain}}, beforeAt: []time.Duration{0},
			labels: []map[string]string{with(fullChain, "team", "data")}, at: []time.Duration{time.Hour}, want: "team:data",
		},
		{
			source: trackSpec + "121", name: "keeps the parent on an older event",
			before: [][]map[string]string{{fullChain}}, beforeAt: []time.Duration{0},
			labels: []map[string]string{with(fullChain, "team", "data")}, at: []time.Duration{-time.Hour}, want: "team:eng",
		},
		{
			source: trackSpec + "133", name: "keeps the parent on a more recent event without the parent level",
			before: [][]map[string]string{{fullChain}}, beforeAt: []time.Duration{0},
			labels: []map[string]string{partial}, at: []time.Duration{time.Hour}, want: "team:eng",
		},
		{
			source: trackSpec + "143", name: "places a value under the parent of the most recent of several entries",
			labels: []map[string]string{with(fullChain, "team", "data"), fullChain}, at: []time.Duration{time.Hour, 0}, want: "team:data",
		},
		{
			source: trackSpec + "317", name: "keeps the parent on a delayed event after one without the parent level",
			before: [][]map[string]string{{fullChain}, {partial}}, beforeAt: []time.Duration{0, time.Hour},
			labels: []map[string]string{with(fullChain, "team", "data")}, at: []time.Duration{30 * time.Minute}, want: "team:eng",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Log("source:", tt.source)
			f := newTrackFixture(t)
			for i, labels := range tt.before {
				var entries []usageattribution.TrackEntry
				for _, l := range labels {
					entries = append(entries, f.entry(l, tt.beforeAt[i]))
				}
				f.track(t, entries...)
			}
			var entries []usageattribution.TrackEntry
			for i, l := range tt.labels {
				entries = append(entries, f.entry(l, tt.at[i]))
			}
			f.track(t, entries...)
			if got := f.parent(t, f.value(t, f.user, "alice")); got != tt.want {
				t.Errorf("parent of alice got = %q, want = %q", got, tt.want)
			}
		})
	}

	t.Run("links the chain and keeps the flat values as roots, seen at the event", func(t *testing.T) {
		t.Log("source:", trackSpec+"35")
		f := newTrackFixture(t)
		f.track(t, f.entry(fullChain, 0))
		for _, c := range []struct {
			typ         *attribution.Type
			value, want string
		}{{f.department, "rnd", ""}, {f.team, "eng", "department:rnd"}, {f.user, "alice", "team:eng"}, {f.model, "opus", ""}} {
			v := f.value(t, c.typ, c.value)
			if got := f.parent(t, v); got != c.want {
				t.Errorf("parent of %s got = %q, want = %q", c.value, got, c.want)
			}
			if v.LastSeenAt == nil || !v.LastSeenAt.Equal(seenAt) || v.OrganizationID != f.h.OrgID() {
				t.Errorf("%s got = seen %v in %s, want = seen %v in %s", c.value, v.LastSeenAt, v.OrganizationID, seenAt, f.h.OrgID())
			}
		}
		if got, want := f.stored(t), []string{"department:rnd", "model:opus", "team:eng", "user:alice"}; !slices.Equal(got, want) {
			t.Errorf("values got = %v, want = %v", got, want)
		}
	})
}

func TestTrackLastSeen(t *testing.T) {
	tests := []struct {
		source string
		name   string
		first  time.Duration
		then   time.Duration
		want   time.Time
	}{
		{trackSpec + "87", "keeps the latest last seen time", 24 * time.Hour, 0, seenAt.Add(24 * time.Hour)},
		{trackSpec + "97", "moves the last seen time forward", -24 * time.Hour, 0, seenAt},
		{trackSpec + "257", "counts an event dated in the future as seen now", 0, 365 * 24 * time.Hour, now},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Log("source:", tt.source)
			f := newTrackFixture(t)
			f.track(t, f.entry(fullChain, tt.first))
			f.track(t, f.entry(fullChain, tt.then))
			if got := f.value(t, f.user, "alice").LastSeenAt; got == nil || !got.Equal(tt.want) {
				t.Errorf("last seen got = %v, want = %v", got, tt.want)
			}
			if got := f.stored(t); len(got) != 4 {
				t.Errorf("values got = %v, want = the 4 of the chain once", got)
			}
		})
	}

	t.Run("saves a value shared by several entries once, with the latest last seen time", func(t *testing.T) {
		t.Log("source:", trackSpec+"171")
		f := newTrackFixture(t)
		f.track(t,
			f.entry(map[string]string{"department": "rnd", "team": "eng"}, 0),
			f.entry(map[string]string{"department": "rnd", "team": "data"}, time.Hour),
		)
		if got := f.value(t, f.department, "rnd").LastSeenAt; got == nil || !got.Equal(seenAt.Add(time.Hour)) {
			t.Errorf("last seen of rnd got = %v, want = %v", got, seenAt.Add(time.Hour))
		}
		if got := f.parent(t, f.value(t, f.team, "data")); got != "department:rnd" {
			t.Errorf("parent of data got = %q, want = department:rnd", got)
		}
	})

	t.Run("saves the values shared by several entries under one parent", func(t *testing.T) {
		t.Log("source:", trackSpec+"299")
		f := newTrackFixture(t)
		f.track(t,
			f.entry(map[string]string{"department": "rnd", "team": "eng", "user": "alice"}, 0),
			f.entry(map[string]string{"department": "rnd", "team": "eng", "user": "bob"}, time.Hour),
		)
		if got := f.value(t, f.team, "eng").LastSeenAt; got == nil || !got.Equal(seenAt.Add(time.Hour)) {
			t.Errorf("last seen of eng got = %v, want = %v", got, seenAt.Add(time.Hour))
		}
		for _, u := range []string{"alice", "bob"} {
			if got := f.parent(t, f.value(t, f.user, u)); got != "team:eng" {
				t.Errorf("parent of %s got = %q, want = team:eng", u, got)
			}
		}
	})

	t.Run("restores a deleted value", func(t *testing.T) {
		t.Log("source:", trackSpec+"156")
		f := newTrackFixture(t)
		f.track(t, f.entry(fullChain, 0))
		f.h.Do(func(ctx context.Context, r port.Repos) error {
			_, err := r.UsageAttributionValues.DeleteForType(ctx, f.h.OrgID(), f.user.ID, now)
			return err
		})
		f.track(t, f.entry(fullChain, 0))
		if v := f.value(t, f.user, "alice"); v.DeletedAt != nil {
			t.Errorf("deleted at got = %v, want = nil", v.DeletedAt)
		}
	})
}

func TestTrackSkips(t *testing.T) {
	long := strings.Repeat("a", 256)
	tests := []struct {
		source string
		name   string
		setup  func(t *testing.T, f *trackFixture) []usageattribution.TrackEntry
		want   []string
	}{
		{trackSpec + "185", "skips a label of a deleted or unknown type", func(t *testing.T, f *trackFixture) []usageattribution.TrackEntry {
			if _, err := f.s.Delete(t.Context(), f.h.OrgID(), f.model.ID); err != nil {
				t.Fatalf("Delete() error = %v", err)
			}
			return []usageattribution.TrackEntry{f.entry(map[string]string{"model": "opus", "region": "eu"}, 0)}
		}, nil},
		{trackSpec + "195", "creates the child of a deleted parent type as a root", func(t *testing.T, f *trackFixture) []usageattribution.TrackEntry {
			f.h.Do(func(ctx context.Context, r port.Repos) error {
				return r.UsageAttributionTypes.Delete(ctx, f.h.OrgID(), f.department.ID, now)
			})
			return []usageattribution.TrackEntry{f.entry(map[string]string{"department": "rnd", "team": "eng"}, 0)}
		}, []string{"team:eng"}},
		{trackSpec + "209", "tracks the values of types forming a cycle", func(t *testing.T, f *trackFixture) []usageattribution.TrackEntry {
			f.h.Do(func(ctx context.Context, r port.Repos) error {
				d := *f.department
				d.ParentID = f.team.ID
				return r.UsageAttributionTypes.Update(ctx, &d)
			})
			return []usageattribution.TrackEntry{f.entry(map[string]string{"department": "rnd", "team": "eng"}, 0)}
		}, []string{"department:rnd", "team:eng"}},
		{trackSpec + "219", "skips an unknown subscription", func(_ *testing.T, f *trackFixture) []usageattribution.TrackEntry {
			e := f.entry(fullChain, 0)
			e.SubscriptionID = core.NewID[core.SubscriptionID](core.UUIDv7Generator{})
			return []usageattribution.TrackEntry{e}
		}, nil},
		{trackSpec + "237", "tracks the values of a terminated subscription", func(t *testing.T, f *trackFixture) []usageattribution.TrackEntry {
			f.h.UpdateSubscription(f.sub, func(s *subscription.Subscription) {
				if err := s.Terminate(now); err != nil {
					t.Fatal(err)
				}
			})
			return []usageattribution.TrackEntry{f.entry(fullChain, 0)}
		}, []string{"department:rnd", "model:opus", "team:eng", "user:alice"}},
		{trackSpec + "247", "skips an entry without labels", func(_ *testing.T, f *trackFixture) []usageattribution.TrackEntry {
			return []usageattribution.TrackEntry{f.entry(nil, 0)}
		}, nil},
		{trackSpec + "273", "skips an entry without a time", func(_ *testing.T, f *trackFixture) []usageattribution.TrackEntry {
			e := f.entry(fullChain, 0)
			e.Timestamp = time.Time{}
			return []usageattribution.TrackEntry{e}
		}, nil},
		{trackSpec + "282", "skips the values the API does not store", func(_ *testing.T, f *trackFixture) []usageattribution.TrackEntry {
			return []usageattribution.TrackEntry{
				f.entry(map[string]string{"department": "rnd", "team": long, "user": "al\x00ice", "model": " "}, 0),
				f.entry(map[string]string{"department": "sales", "team": ""}, 0),
			}
		}, []string{"department:rnd", "department:sales"}},
		{trackSpec + "327", "skips the entry of a deleted customer", func(_ *testing.T, f *trackFixture) []usageattribution.TrackEntry {
			f.h.UpdateCustomer(f.cust, func(c *customer.Customer) { c.DeletedAt = new(now) })
			return []usageattribution.TrackEntry{f.entry(fullChain, 0)}
		}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Log("source:", tt.source)
			f := newTrackFixture(t)
			f.track(t, tt.setup(t, f)...)
			if got := f.stored(t); !slices.Equal(got, tt.want) {
				t.Errorf("values got = %v, want = %v", got, tt.want)
			}
		})
	}

	t.Run("skips the subscription of another organization", func(t *testing.T) {
		t.Log("source:", trackSpec+"228")
		f := newTrackFixture(t)
		other := f.otherOrgType(t, "team", "team_id")
		if err := f.s.Track(t.Context(), other.OrganizationID, []usageattribution.TrackEntry{f.entry(map[string]string{"team": "eng"}, 0)}); err != nil {
			t.Fatalf("Track() error = %v", err)
		}
		if got := f.stored(t); len(got) != 0 {
			t.Errorf("values got = %v, want = none", got)
		}
	})
}

// Deleting a type makes the values under its values roots, deleted ones
// included (here every user value), and leaves the values under other
// parents.
//
// source: spec/services/usage_attribution_types/destroy_service_spec.rb:34-51
func TestDeleteDetachesChildValues(t *testing.T) {
	f := newTrackFixture(t)
	f.track(t, f.entry(fullChain, 0), f.entry(map[string]string{"department": "sales", "team": "data", "user": "bob"}, 0))
	f.h.Do(func(ctx context.Context, r port.Repos) error {
		_, err := r.UsageAttributionValues.DeleteForType(ctx, f.h.OrgID(), f.user.ID, now)
		return err
	})
	if _, err := f.s.Delete(t.Context(), f.h.OrgID(), f.team.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	for _, u := range []string{"alice", "bob"} {
		if got := f.parent(t, f.value(t, f.user, u)); got != "" {
			t.Errorf("parent of %s got = %q, want = none", u, got)
		}
	}
	if got := f.parent(t, f.value(t, f.team, "data")); got != "department:sales" {
		t.Errorf("parent of data got = %q, want = department:sales", got)
	}
}
