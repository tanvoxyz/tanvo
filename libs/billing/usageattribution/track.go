package usageattribution

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tanvoxyz/tanvo/libs/billing/kernel"
	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/attribution"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// TrackEntry is the attribution labels of an event of a subscription.
type TrackEntry struct {
	// SubscriptionID is the event's subscription.
	SubscriptionID core.SubscriptionID
	// Labels are the event's values by attribution type code.
	Labels map[string]string
	// Timestamp is the event's time; the zero time skips the entry.
	Timestamp time.Time
}

// Track records the attribution values carried by events, for their
// subscription's customer: each entry's values are saved from the root
// type down, and a value's parent is the value of its parent type in the
// same entry. A value is seen at its event's time, now at the latest; it
// takes the parent of its most recent event, an event without the parent
// level keeping the current one, and a deleted value is restored.
//
// Entries of an unknown subscription, a deleted customer or no labels are
// skipped, as are labels of an unknown or deleted type and values the API
// would not store (empty, blank, longer than [attribution.MaxLength]
// characters or holding a NUL). Tracking is idempotent: entries may be
// reported more than once.
//
// lago gates it on account_tree and the ClickHouse store; neither is a
// Tanvo gate, as only labelled events carry values.
//
// source: app/services/usage_attribution_values/track_service.rb:46-67
func (s *Service) Track(ctx context.Context, org core.OrganizationID, entries []TrackEntry) error {
	now := s.d.Now()
	err := s.d.Tx.InTx(ctx, func(ctx context.Context, r port.Repos) error {
		resolved, err := resolveEntries(ctx, r, org, entries, now)
		if err != nil || len(resolved) == 0 {
			return err
		}
		types, err := kernel.All(func(p core.PageRequest) (core.Page[*attribution.Type], error) {
			return r.UsageAttributionTypes.List(ctx, org, attribution.TypeFilter{}, p)
		})
		if err != nil {
			return fmt.Errorf("list usage attribution types: %w", err)
		}
		ordered := treeOrder(types)
		// Newest first, so that an older entry of a value already saved
		// would change nothing and is not saved again.
		slices.SortStableFunc(resolved, func(a, b resolvedEntry) int { return b.seenAt.Compare(a.seenAt) })
		type key struct {
			customer core.CustomerID
			typ      core.UsageAttributionTypeID
			value    string
		}
		saved := map[key]core.UsageAttributionValueID{}
		for _, e := range resolved {
			byType := map[core.UsageAttributionTypeID]core.UsageAttributionValueID{}
			for _, t := range ordered {
				value, ok := e.labels[t.Code]
				if !ok || !storable(value) {
					continue
				}
				k := key{e.customer, t.ID, value}
				id, ok := saved[k]
				if !ok {
					id, err = r.UsageAttributionValues.Track(ctx, &attribution.Value{
						ID: core.NewID[core.UsageAttributionValueID](s.d.IDs), OrganizationID: org, TypeID: t.ID,
						CustomerID: e.customer, ParentID: byType[t.ParentID], Value: value,
						LastSeenAt: new(e.seenAt), CreatedAt: now, UpdatedAt: now,
					})
					if err != nil {
						return err
					}
					saved[k] = id
				}
				byType[t.ID] = id
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("track usage attribution values: %w", err)
	}
	return nil
}

// resolvedEntry is an entry with its customer and the time its values
// are seen at.
type resolvedEntry struct {
	customer core.CustomerID
	labels   map[string]string
	seenAt   time.Time
}

// resolveEntries returns the entries of the organization's subscriptions
// of kept customers that carry labels and a time, seen at now at the
// latest.
//
// source: app/services/usage_attribution_values/track_service.rb:122-143
func resolveEntries(ctx context.Context, r port.Repos, org core.OrganizationID, entries []TrackEntry, now time.Time) ([]resolvedEntry, error) {
	customers := map[core.SubscriptionID]core.CustomerID{}
	var out []resolvedEntry
	for _, e := range entries {
		if len(e.Labels) == 0 || e.Timestamp.IsZero() || e.SubscriptionID.IsZero() {
			continue
		}
		c, ok := customers[e.SubscriptionID]
		if !ok {
			var err error
			if c, err = customerOf(ctx, r, org, e.SubscriptionID); err != nil {
				return nil, err
			}
			customers[e.SubscriptionID] = c
		}
		if c.IsZero() {
			continue
		}
		seen := e.Timestamp.UTC()
		if seen.After(now) {
			seen = now
		}
		out = append(out, resolvedEntry{customer: c, labels: e.Labels, seenAt: seen})
	}
	return out, nil
}

// customerOf returns the kept customer of the subscription id, whatever
// its status, or the zero ID when there is none.
func customerOf(ctx context.Context, r port.Repos, org core.OrganizationID, id core.SubscriptionID) (core.CustomerID, error) {
	sub, err := r.Subscriptions.Get(ctx, org, id)
	if errors.Is(err, core.ErrNotFound) {
		return core.CustomerID{}, nil
	}
	if err != nil {
		return core.CustomerID{}, fmt.Errorf("load subscription %s: %w", id, err)
	}
	c, err := r.Customers.Get(ctx, org, sub.CustomerID)
	if errors.Is(err, core.ErrNotFound) {
		return core.CustomerID{}, nil
	}
	if err != nil {
		return core.CustomerID{}, fmt.Errorf("load customer %s: %w", sub.CustomerID, err)
	}
	if c.Deleted() {
		return core.CustomerID{}, nil
	}
	return c.ID, nil
}

// storable reports whether the API would store value.
//
// source: app/services/usage_attribution_values/track_service.rb:71-73
func storable(value string) bool {
	return strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= attribution.MaxLength && !strings.ContainsRune(value, 0)
}

// treeOrder returns the types by their depth in the tree, roots first; a
// type whose parent is deleted is a root, and a cycle ends the walk.
//
// source: app/services/usage_attribution_values/track_service.rb:105-120
func treeOrder(types []*attribution.Type) []*attribution.Type {
	byID := map[core.UsageAttributionTypeID]*attribution.Type{}
	for _, t := range types {
		byID[t.ID] = t
	}
	depth := func(t *attribution.Type) int {
		level := 0
		for p := byID[t.ParentID]; p != nil && level < len(types); p = byID[p.ParentID] {
			level++
		}
		return level
	}
	out := slices.Clone(types)
	slices.SortStableFunc(out, func(a, b *attribution.Type) int { return cmp.Compare(depth(a), depth(b)) })
	return out
}
