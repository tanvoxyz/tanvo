package store_test

import (
	"strings"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core/webhook"
)

// Every event type the domain emits is accepted by the check constraints
// of the tables that store endpoint subscriptions, events and deliveries,
// so that adding a type without a migration fails here rather than in
// production.
//
// source: tanvo
func TestEventTypeConstraints(t *testing.T) {
	s := open(t, false)
	for _, c := range []string{"webhook_endpoints_event_types_check", "domain_events_event_type_check", "webhook_deliveries_event_type_check"} {
		var def string
		if err := s.Pool().QueryRow(t.Context(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1`, c).Scan(&def); err != nil {
			t.Fatalf("%s: %v", c, err)
		}
		for _, et := range webhook.EventTypeValues() {
			if !strings.Contains(def, "'"+string(et)+"'") {
				t.Errorf("%s accepts %q: got = false, want = true", c, et)
			}
		}
	}
}
