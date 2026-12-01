package postgres

import (
	"context"
	"time"

	"github.com/tanvoxyz/tanvo/libs/eventstore"
)

var _ eventstore.IngestionCounter = (*Store)(nil)

// IngestedEvents implements [eventstore.IngestionCounter] over the
// deduplication ledger, one row per key with the ingestion instant of
// its stored copy.
func (s *Store) IngestedEvents(ctx context.Context, from, to time.Time) (map[string]int64, error) {
	rows, err := s.db.Query(ctx, `SELECT organization_id, count(*) FROM __schema__.event_transactions
		WHERE ingested_at >= $1 AND ingested_at < $2 GROUP BY organization_id`, from.UTC(), to.UTC())
	if err != nil {
		return nil, wrap("ingested events", err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var (
			org string
			n   int64
		)
		if err := rows.Scan(&org, &n); err != nil {
			return nil, wrap("ingested events", err)
		}
		out[org] = n
	}
	return out, wrap("ingested events", rows.Err())
}
