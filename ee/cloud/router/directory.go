// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package router

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/durationpb"

	cloudv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1"
	"github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/cloud/v1/cloudv1connect"
)

// Limits are an organization's rate and size limits; zero takes the
// router's default.
type Limits struct {
	// RequestsPerSecond is the sustained rate.
	RequestsPerSecond float64
	// Burst is the burst above the sustained rate.
	Burst int
	// MaxBodyBytes is the largest request body.
	MaxBodyBytes int64
}

// or returns l with each zero limit taken from d.
func (l Limits) or(d Limits) Limits {
	if l.RequestsPerSecond == 0 {
		l.RequestsPerSecond = d.RequestsPerSecond
	}
	if l.Burst == 0 {
		l.Burst = d.Burst
	}
	if l.MaxBodyBytes == 0 {
		l.MaxBodyBytes = d.MaxBodyBytes
	}
	return l
}

// Entry is an organization's directory entry.
type Entry struct {
	// Organization is the organization's ID.
	Organization string
	// Region is its region's code.
	Region string
	// Cell is the ID of its cell.
	Cell string
	// CellURL is the internal URL of its cell's API.
	CellURL string
	// State is its lifecycle state.
	State cloudv1.LifecycleState
	// Epoch is its placement epoch.
	Epoch int64
	// Version is the feed version of the entry.
	Version int64
	// Limits are its plan's limits.
	Limits Limits
}

func entryOf(e *cloudv1.DirectoryEntry) Entry {
	l := e.GetLimits()
	return Entry{
		Organization: e.GetOrganizationId(), Region: e.GetRegion(), Cell: e.GetCellId(), CellURL: e.GetCellUrl(),
		State: e.GetState(), Epoch: e.GetEpoch(), Version: e.GetVersion(),
		Limits: Limits{RequestsPerSecond: l.GetRequestsPerSecond(), Burst: int(l.GetBurst()), MaxBodyBytes: l.GetMaxBodyBytes()},
	}
}

// Timings of the directory.
const (
	// feedWait is how long a ListChanges waits for a change.
	feedWait = 25 * time.Second
	// missTTL is how long an organization the control plane does not know
	// is not asked about again.
	missTTL = 5 * time.Second
	// foreignTTL is how long the region of another region's organization
	// is kept.
	foreignTTL = time.Minute
	// maxBackoff bounds the wait between failed feed calls.
	maxBackoff = 30 * time.Second
)

// Directory is a region's organization directory in memory: a snapshot,
// then the control plane's change feed. When the feed stalls it keeps its
// last state, which fencing makes safe (cloud §5.2, §7.3).
type Directory struct {
	client cloudv1connect.DirectoryServiceClient
	region string
	log    *slog.Logger
	now    func() time.Time

	mu        sync.RWMutex
	loaded    bool
	version   int64
	entries   map[string]Entry
	endpoints map[string]string
	// misses and foreign remember, until the time they hold, the
	// organizations the control plane does not know and those of other
	// regions.
	misses  map[string]time.Time
	foreign map[string]foreignEntry

	lookups sync.Map // organization → *lookup
}

type foreignEntry struct {
	entry   Entry
	expires time.Time
}

// lookup is a LookupOrganization in flight, shared by the requests that
// wait for it.
type lookup struct {
	done  chan struct{}
	entry Entry
	found bool
	err   error
}

// NewDirectory returns the directory of region, read from the control
// plane through client.
func NewDirectory(client cloudv1connect.DirectoryServiceClient, region string, log *slog.Logger) *Directory {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Directory{
		client: client, region: region, log: log, now: time.Now,
		entries: map[string]Entry{}, endpoints: map[string]string{}, misses: map[string]time.Time{}, foreign: map[string]foreignEntry{},
	}
}

// Load reads the regions and the region's snapshot.
func (d *Directory) Load(ctx context.Context) error {
	regions, err := d.client.ListRegions(ctx, &cloudv1.ListRegionsRequest{})
	if err != nil {
		return fmt.Errorf("router: list regions: %w", err)
	}
	snap, err := d.client.GetSnapshot(ctx, cloudv1.GetSnapshotRequest_builder{Region: new(d.region)}.Build())
	if err != nil {
		return fmt.Errorf("router: snapshot: %w", err)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, r := range regions.GetRegions() {
		d.endpoints[r.GetCode()] = r.GetEndpoint()
	}
	d.entries = make(map[string]Entry, len(snap.GetEntries()))
	for _, e := range snap.GetEntries() {
		d.entries[e.GetOrganizationId()] = entryOf(e)
	}
	d.version, d.loaded = snap.GetVersion(), true
	return nil
}

// Loaded reports whether a snapshot has been loaded.
func (d *Directory) Loaded() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.loaded
}

// Version returns the feed version the directory reflects.
func (d *Directory) Version() int64 {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.version
}

// Follow loads the directory when it is not, then follows the feed until
// ctx ends, waiting longer after each failure.
func (d *Directory) Follow(ctx context.Context) {
	backoff := time.Second
	fail := func(msg string, err error) {
		d.log.WarnContext(ctx, msg, "error", err, "retry_in", backoff)
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
		backoff = min(2*backoff, maxBackoff)
	}
	for ctx.Err() == nil {
		if !d.Loaded() {
			if err := d.Load(ctx); err != nil {
				fail("router: loading the directory failed", err)
				continue
			}
		}
		if err := d.next(ctx); err != nil {
			if ctx.Err() == nil {
				fail("router: following the directory feed failed; routing on the last state", err)
			}
			continue
		}
		backoff = time.Second
	}
}

// next applies one ListChanges.
func (d *Directory) next(ctx context.Context) error {
	res, err := d.client.ListChanges(ctx, cloudv1.ListChangesRequest_builder{
		Region: new(d.region), AfterVersion: new(d.Version()), Wait: durationpb.New(feedWait),
	}.Build())
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range res.GetChanges() {
		e := entryOf(c)
		if c.GetState() == cloudv1.LifecycleState_LIFECYCLE_STATE_UNSPECIFIED || e.Region != d.region {
			delete(d.entries, e.Organization)
			continue
		}
		d.putLocked(e)
	}
	d.version = max(d.version, res.GetVersion())
	return nil
}

// putLocked keeps e unless the directory holds a later version.
func (d *Directory) putLocked(e Entry) {
	if old, ok := d.entries[e.Organization]; ok && old.Version > e.Version {
		return
	}
	d.entries[e.Organization] = e
	delete(d.misses, e.Organization)
}

// Get returns the entry of org: from memory, or else from one lookup at
// the control plane, as for an organization created a moment ago. found
// is false for an organization the control plane does not know. The entry
// of another region's organization is returned, for the caller to refuse.
func (d *Directory) Get(ctx context.Context, org string) (e Entry, found bool, err error) {
	now := d.now()
	d.mu.RLock()
	e, ok := d.entries[org]
	miss, missed := d.misses[org]
	f, isForeign := d.foreign[org]
	d.mu.RUnlock()
	switch {
	case ok:
		return e, true, nil
	case isForeign && now.Before(f.expires):
		return f.entry, true, nil
	case missed && now.Before(miss):
		return Entry{}, false, nil
	}
	return d.Refresh(ctx, org)
}

// Refresh looks org up at the control plane and keeps what it answers;
// concurrent refreshes of one organization share one call.
func (d *Directory) Refresh(ctx context.Context, org string) (Entry, bool, error) {
	l := &lookup{done: make(chan struct{})}
	if v, loaded := d.lookups.LoadOrStore(org, l); loaded {
		other, _ := v.(*lookup)
		select {
		case <-other.done:
			return other.entry, other.found, other.err
		case <-ctx.Done():
			return Entry{}, false, ctx.Err()
		}
	}
	defer func() {
		d.lookups.Delete(org)
		close(l.done)
	}()
	res, err := d.client.LookupOrganization(context.WithoutCancel(ctx), cloudv1.LookupOrganizationRequest_builder{OrganizationId: new(org)}.Build())
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case connect.CodeOf(err) == connect.CodeNotFound:
		delete(d.entries, org)
		d.misses[org] = now.Add(missTTL)
		return l.entry, l.found, nil
	case err != nil:
		l.err = fmt.Errorf("router: lookup %s: %w", org, err)
		return l.entry, l.found, l.err
	}
	e := entryOf(res.GetEntry())
	if e.Region == d.region {
		d.putLocked(e)
		e = d.entries[org]
		delete(d.foreign, org)
	} else {
		delete(d.entries, org)
		d.foreign[org] = foreignEntry{entry: e, expires: now.Add(foreignTTL)}
	}
	l.entry, l.found = e, true
	return e, true, nil
}

// Endpoint returns the public endpoint of region, or "".
func (d *Directory) Endpoint(region string) string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.endpoints[region]
}

// errNotLoaded reports a request before the first snapshot.
var errNotLoaded = errors.New("router: the directory is not loaded yet")
