package clickhouse_test

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/eventstore/clickhouse"
	"github.com/tanvoxyz/tanvo/libs/metering"
)

func TestIngestedEvents(t *testing.T) {
	ctx := context.Background()
	store := clickhouse.New(database(t))
	ts := time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)
	from := time.Date(2026, 3, 6, 10, 0, 0, 0, time.UTC)
	at := func(e metering.Event, ingested time.Time) metering.Event {
		e.IngestedAt = ingested
		return e
	}
	other := at(event("x", ts), from.Add(time.Minute))
	other.OrganizationID = "other"
	if _, err := store.Write(ctx, []metering.Event{
		at(event("a", ts), from),
		at(event("b", ts), from.Add(59*time.Minute)),
		at(event("before", ts), from.Add(-time.Second)),
		at(event("after", ts), from.Add(time.Hour)),
		other,
	}); err != nil {
		t.Fatal(err)
	}
	// A duplicate of a key counts once.
	if _, err := store.Write(ctx, []metering.Event{at(event("a", ts.Add(time.Hour)), from.Add(time.Minute))}); err != nil {
		t.Fatal(err)
	}
	got, err := store.IngestedEvents(ctx, from, from.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]int64{"org": 2, "other": 1}; !maps.Equal(got, want) {
		t.Errorf("ingested events got = %v, want = %v", got, want)
	}
	got, err = store.IngestedEvents(ctx, from.Add(2*time.Hour), from.Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("ingested events of an empty window got = %v, want = none", got)
	}
}
