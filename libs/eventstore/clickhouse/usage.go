package clickhouse

import (
	"context"
	"time"

	"github.com/tanvoxyz/tanvo/libs/eventstore"
)

var _ eventstore.IngestionCounter = (*Store)(nil)

// ingestedEventsSQL counts the keys whose winning copy in events_raw, the
// highest version, was ingested in the window and is not a deletion; it
// reads only the keys with a copy ingested in the window.
const ingestedEventsSQL = `SELECT organization_id, toInt64(count()) FROM (
	SELECT organization_id, argMax(ingested_at, version) AS at, argMax(deleted, version) AS gone
	FROM events_raw
	WHERE (organization_id, subscription_id, transaction_id) IN (
		SELECT organization_id, subscription_id, transaction_id FROM events_raw WHERE ingested_at >= ? AND ingested_at < ?)
	GROUP BY organization_id, subscription_id, transaction_id)
WHERE at >= ? AND at < ? AND gone = 0
GROUP BY organization_id`

// IngestedEvents implements [eventstore.IngestionCounter] over events_raw.
func (s *Store) IngestedEvents(ctx context.Context, from, to time.Time) (map[string]int64, error) {
	from, to = from.UTC(), to.UTC()
	out := map[string]int64{}
	var (
		org string
		n   int64
	)
	err := s.each(ctx, ingestedEventsSQL, []any{from, to, from, to}, []any{&org, &n}, func() error {
		out[org] = n
		return nil
	})
	if err != nil {
		return nil, wrap("ingested events", err)
	}
	return out, nil
}
