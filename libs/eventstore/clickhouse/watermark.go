package clickhouse

import (
	"context"
	"strings"
	"time"

	"github.com/tanvoxyz/tanvo/libs/eventstore/internal/calc"
	"github.com/tanvoxyz/tanvo/libs/metering"
)

var _ metering.IngestionWatermarks = (*Store)(nil)

// LastIngestedAt implements [metering.IngestionWatermarks]: the latest
// instant a selected event was ingested or its enriched copy written, so
// that a copy written again (a replacement, a re-enrichment) advances it
// even when it keeps the event's ingestion instant (lago reads
// MAX(enriched_at), app/services/events/stores/clickhouse_store.rb:160);
// or an event of the selection's scope and period deleted ([Store.Delete],
// a Tanvo addition).
func (s *Store) LastIngestedAt(ctx context.Context, q metering.Query) (time.Time, error) {
	sel, err := newSelection(q)
	if err != nil {
		return time.Time{}, wrap("last ingested at", err)
	}
	var at, deleted *time.Time
	err = s.each(ctx, sel.with("SELECT greatest(maxOrNull(ingested_at), maxOrNull(enriched_at)) FROM sel"), sel.args, []any{&at}, func() error { return nil })
	if err != nil {
		return time.Time{}, wrap("last ingested at", err)
	}
	sql, a := deletionsSQL(q)
	if err := s.each(ctx, sql, a, []any{&deleted}, func() error { return nil }); err != nil {
		return time.Time{}, wrap("last ingested at", err)
	}
	switch {
	case at == nil && deleted == nil:
		return time.Time{}, nil
	case at == nil || (deleted != nil && deleted.After(*at)):
		return deleted.UTC(), nil
	}
	return at.UTC(), nil
}

// deletionsSQL selects the latest deletion of the events of q's scope and
// period, ignoring its property filters: a deletion outside them only
// advances the watermark needlessly.
func deletionsSQL(q metering.Query) (string, args) {
	var a args
	where := []string{"organization_id = " + a.add(q.OrganizationID)}
	if q.SubscriptionID != "" {
		where = append(where, "subscription_id = "+a.add(q.SubscriptionID))
	}
	if q.Code != "" {
		where = append(where, "code = "+a.add(q.Code))
	}
	if !q.IncludeHistory {
		where = append(where, "timestamp >= "+a.time(calc.From(q)))
	}
	where = append(where, "timestamp <= "+a.time(calc.Until(q)))
	return "SELECT maxOrNull(deleted_at) FROM event_deletions WHERE " + strings.Join(where, " AND "), a
}
