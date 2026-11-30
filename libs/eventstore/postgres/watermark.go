package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/tanvoxyz/tanvo/libs/eventstore/internal/calc"
	"github.com/tanvoxyz/tanvo/libs/metering"
)

var _ metering.IngestionWatermarks = (*Store)(nil)

// LastIngestedAt implements [metering.IngestionWatermarks]: the latest
// write of the selected events: the later of their ingestion instants and
// of the instants their rows were written, so that a replacement keeping
// the ingestion instant (a re-enrichment) advances it too, and of the
// deletions of events of the selection's scope and period ([Store.Delete]).
func (s *Store) LastIngestedAt(ctx context.Context, q metering.Query) (time.Time, error) {
	sel, err := newSelection(q)
	if err != nil {
		return time.Time{}, wrap("last ingested at", err)
	}
	var at, deleted *time.Time
	if err := s.db.QueryRow(ctx, sel.with("SELECT greatest(max(ingested_at), max(written_at)) FROM sel"), sel.args...).Scan(&at); err != nil {
		return time.Time{}, wrap("last ingested at", err)
	}
	sql, a := deletionsSQL(q)
	if err := s.db.QueryRow(ctx, sql, a...).Scan(&deleted); err != nil {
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
		where = append(where, `"timestamp" >= `+a.add(calc.From(q))+"::timestamptz")
	}
	where = append(where, `"timestamp" <= `+a.add(calc.Until(q))+"::timestamptz")
	return "SELECT max(deleted_at) FROM __schema__.event_deletions WHERE " + strings.Join(where, " AND "), a
}
