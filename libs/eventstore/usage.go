package eventstore

import (
	"context"
	"time"
)

// IngestionCounter counts the events each organization ingested, the
// usage Tanvo Cloud bills (cloud §11).
type IngestionCounter interface {
	// IngestedEvents counts by organization ID the events whose
	// ingestion instant is in [from, to): each deduplication key once,
	// at the instant of the copy stored, so that a replacement carrying
	// a new instant counts again in its window. Organizations without
	// any are absent.
	IngestedEvents(ctx context.Context, from, to time.Time) (map[string]int64, error)
}
