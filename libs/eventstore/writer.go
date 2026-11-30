package eventstore

import (
	"context"
	"errors"

	"github.com/tanvoxyz/tanvo/libs/metering"
)

// Writer stores batches of ingested events.
type Writer interface {
	// Write stores the events of a batch that are not duplicates and
	// returns the positions, in events, of the duplicates: the events whose
	// deduplication key, (organization, external subscription, transaction
	// ID), is already stored or appears earlier in the batch, whatever
	// their code and timestamp. The first accepted event of a key wins;
	// one transaction ID under two subscriptions is two events.
	//
	// Events are ingested in the order of their IngestedAt, then of the
	// batch; a zero IngestedAt is set to the time of the write. That order
	// ranks events sharing a timestamp.
	Write(ctx context.Context, events []metering.Event) (duplicates []int, err error)
}

// Replacer stores events regardless of ingestion deduplication.
type Replacer interface {
	// Replace stores each event as the latest copy of its deduplication
	// key (organization, external subscription, transaction ID), replacing
	// the stored copy whatever its code and timestamp: an event replaced
	// with another code or timestamp moves. Re-enrichment and the event
	// replacement API use it; the conformance cases load their events with
	// it, as they hold re-sent copies the queries must collapse. Within the
	// batch, a later copy of a key replaces an earlier one.
	Replace(ctx context.Context, events []metering.Event) error
}

// Key is the deduplication key of a stored event.
type Key struct {
	OrganizationID, SubscriptionID, TransactionID string
}

// Deleter deletes stored events (the event deletion API, a Tanvo
// addition).
type Deleter interface {
	// Delete deletes the events of the keys: the queries and the usage
	// buckets no longer count them, and the raw readers no longer return
	// them. The keys stay known, so that a later [Writer.Write] of one is
	// a duplicate; [Replacer.Replace] stores it again. Unknown keys are
	// ignored.
	Delete(ctx context.Context, keys []Key) error
}

// ErrMissingOrganization is returned for a query or an event without an
// organization ID: every read and write is scoped to one organization.
var ErrMissingOrganization = errors.New("eventstore: missing organization ID")
