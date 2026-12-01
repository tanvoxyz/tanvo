// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package directory stores the control plane's global state in its own
// PostgreSQL schema, cloud (cloud §3): the organization directory with
// its change feed, the global claims, and the index of memberships, which
// cells keep as claims of kind membership.
//
// Every change of a directory entry takes the next feed version under one
// advisory lock, so that versions commit in order: a reader that has seen
// version n has seen every version below it, and a feed that follows
// versions misses no change.
package directory

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// versionLockKey is the advisory lock ordering the feed's writers
// ("clouddir" as a 64-bit key).
const versionLockKey int64 = 0x636c6f7564646972

// State is an organization's state in the directory.
type State string

// The states of [State].
const (
	// StateCreating is an organization its cell does not hold yet; the
	// feed leaves it out.
	StateCreating State = "creating"
	// StateActive serves reads and writes.
	StateActive State = "active"
	// StateReadOnly serves reads only, as during a move's cut-over.
	StateReadOnly State = "read_only"
)

// ClaimMembership is the kind of the claims cells make for active
// memberships, keyed "<user id>:<organization id>".
const ClaimMembership = "membership"

// ClaimOrganizationSlug is the kind of an organization's slug claim.
const ClaimOrganizationSlug = "organization_slug"

// Errors of the store.
var (
	// ErrNotFound reports an organization the directory does not hold.
	ErrNotFound = errors.New("directory: not found")
	// ErrStaleEpoch reports an epoch below the stored one.
	ErrStaleEpoch = errors.New("directory: epoch below the stored one")
)

// ConflictError reports a claim another owner holds.
type ConflictError struct {
	// Claim is the claim refused.
	Claim Claim
}

// Error implements error.
func (e *ConflictError) Error() string {
	return fmt.Sprintf("directory: %s:%s is held by another owner", e.Claim.Kind, e.Claim.Key)
}

// Claim is a key unique across every organization.
type Claim struct {
	// Kind is the key's kind.
	Kind string
	// Key is the unique value.
	Key string
	// Owner is the ID of the organization or user holding it.
	Owner string
}

// Limits are the per-organization limits of a plan; zero is the
// region's default.
type Limits struct {
	// RequestsPerSecond is the sustained request rate.
	RequestsPerSecond float64
	// Burst is the burst above it.
	Burst int32
	// MaxBodyBytes is the largest request body.
	MaxBodyBytes int64
}

// Entry is an organization's directory entry.
type Entry struct {
	// ID is the organization's ID.
	ID string
	// Name is its name.
	Name string
	// Slug is its slug.
	Slug string
	// Region is its region's code.
	Region string
	// Cell is the ID of its cell.
	Cell string
	// State is its state.
	State State
	// Epoch is its placement epoch.
	Epoch int64
	// Version is the feed version of its last change.
	Version int64
	// Limits are its plan's limits.
	Limits Limits
	// Creator is the user ID of the member who created it.
	Creator string
	// CreatedAt is when it was created.
	CreatedAt time.Time
}

// Store is the directory over a pool.
type Store struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// New returns the store over pool, whose schema [Migrate] created; now is
// the clock.
func New(pool *pgxpool.Pool, now func() time.Time) *Store {
	return &Store{pool: pool, now: now}
}

const entryColumns = `id::text, name, slug, region, cell_id, state, epoch, version,
	requests_per_second, burst, max_body_bytes, creator_user_id, created_at`

func scanEntry(row pgx.Row) (Entry, error) {
	var e Entry
	err := row.Scan(&e.ID, &e.Name, &e.Slug, &e.Region, &e.Cell, &e.State, &e.Epoch, &e.Version,
		&e.Limits.RequestsPerSecond, &e.Limits.Burst, &e.Limits.MaxBodyBytes, &e.Creator, &e.CreatedAt)
	return e, err
}

func collectEntries(rows pgx.Rows) ([]Entry, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Entry, error) { return scanEntry(r) })
}

// nextVersion takes the feed's lock for the transaction and returns the
// next version.
func nextVersion(ctx context.Context, tx pgx.Tx) (int64, error) {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", versionLockKey); err != nil {
		return 0, fmt.Errorf("directory: lock the feed: %w", err)
	}
	var v int64
	if err := tx.QueryRow(ctx, "SELECT nextval('cloud.directory_versions')").Scan(&v); err != nil {
		return 0, fmt.Errorf("directory: next version: %w", err)
	}
	return v, nil
}

// NewOrganization is an organization to create.
type NewOrganization struct {
	// ID is its ID.
	ID string
	// Name is its name.
	Name string
	// Region is its region.
	Region string
	// Cell is the cell placed for it.
	Cell string
	// Creator is the creating member's user ID.
	Creator string
	// RequestID is the ID the member chose for the request.
	RequestID string
}

// maxSlugAttempts bounds the suffixes tried for a held slug.
const maxSlugAttempts = 100

// Begin records n in state creating with the first free slug derived
// from its name, claimed for it; a request the creator made before
// returns that organization, with created false.
func (s *Store) Begin(ctx context.Context, n NewOrganization) (e Entry, created bool, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		e, err = scanEntry(tx.QueryRow(ctx, `SELECT `+entryColumns+` FROM cloud.organizations
			WHERE creator_user_id = $1 AND request_id = $2`, n.Creator, n.RequestID))
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("directory: get request: %w", err)
		}
		now := s.now().UTC()
		base := Slugify(n.Name)
		slug := ""
		for i := 1; i <= maxSlugAttempts && slug == ""; i++ {
			cand := base
			if i > 1 {
				cand = suffixed(base, i)
			}
			tag, err := tx.Exec(ctx, `INSERT INTO cloud.claims (kind, key, owner, claimed_at) VALUES ($1, $2, $3, $4)
				ON CONFLICT (kind, key) DO NOTHING`, ClaimOrganizationSlug, cand, n.ID, now)
			if err != nil {
				return fmt.Errorf("directory: claim slug: %w", err)
			}
			if tag.RowsAffected() == 1 {
				slug = cand
			}
		}
		if slug == "" {
			return &ConflictError{Claim: Claim{Kind: ClaimOrganizationSlug, Key: base, Owner: n.ID}}
		}
		v, err := nextVersion(ctx, tx)
		if err != nil {
			return err
		}
		e, err = scanEntry(tx.QueryRow(ctx, `INSERT INTO cloud.organizations
			(id, name, slug, region, cell_id, state, epoch, version, creator_user_id, request_id, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, 'creating', 1, $6, $7, $8, $9, $9) RETURNING `+entryColumns,
			n.ID, n.Name, slug, n.Region, n.Cell, v, n.Creator, n.RequestID, now))
		if err != nil {
			return fmt.Errorf("directory: insert organization: %w", err)
		}
		created = true
		return nil
	})
	return e, created, err
}

// ByRequest returns the organization creator created with requestID, or
// [ErrNotFound].
func (s *Store) ByRequest(ctx context.Context, creator, requestID string) (Entry, error) {
	e, err := scanEntry(s.pool.QueryRow(ctx, `SELECT `+entryColumns+` FROM cloud.organizations
		WHERE creator_user_id = $1 AND request_id = $2`, creator, requestID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("directory: get request: %w", err)
	}
	return e, nil
}

// Activate marks the organization id active once its cell holds it; an
// organization past creating is left as it is.
func (s *Store) Activate(ctx context.Context, id string) (Entry, error) {
	var e Entry
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		v, err := nextVersion(ctx, tx)
		if err != nil {
			return err
		}
		e, err = scanEntry(tx.QueryRow(ctx, `UPDATE cloud.organizations SET state = 'active', version = $2, updated_at = $3
			WHERE id = $1 AND state = 'creating' RETURNING `+entryColumns, id, v, s.now().UTC()))
		if errors.Is(err, pgx.ErrNoRows) {
			e, err = s.get(ctx, tx, id)
		}
		return err
	})
	return e, err
}

// Placement is an organization's placement, as a move changes it.
type Placement struct {
	// Cell is the ID of its cell.
	Cell string
	// State is its state, active or read_only.
	State State
	// Epoch is its epoch, never below the stored one.
	Epoch int64
}

// SetPlacement sets the organization id's cell, state and epoch; an epoch
// below the stored one fails with [ErrStaleEpoch].
func (s *Store) SetPlacement(ctx context.Context, id string, p Placement) (Entry, error) {
	if p.State != StateActive && p.State != StateReadOnly {
		return Entry{}, fmt.Errorf("directory: state %q: want active or read_only", p.State)
	}
	var e Entry
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		v, err := nextVersion(ctx, tx)
		if err != nil {
			return err
		}
		cur, err := s.get(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.Epoch < cur.Epoch {
			return ErrStaleEpoch
		}
		e, err = scanEntry(tx.QueryRow(ctx, `UPDATE cloud.organizations SET cell_id = $2, state = $3, epoch = $4, version = $5, updated_at = $6
			WHERE id = $1 RETURNING `+entryColumns, id, p.Cell, p.State, p.Epoch, v, s.now().UTC()))
		return err
	})
	return e, err
}

// SetLimits sets the organization id's limits (cloud §11).
func (s *Store) SetLimits(ctx context.Context, id string, l Limits) (Entry, error) {
	var e Entry
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		v, err := nextVersion(ctx, tx)
		if err != nil {
			return err
		}
		e, err = scanEntry(tx.QueryRow(ctx, `UPDATE cloud.organizations
			SET requests_per_second = $2, burst = $3, max_body_bytes = $4, version = $5, updated_at = $6
			WHERE id = $1 RETURNING `+entryColumns, id, l.RequestsPerSecond, l.Burst, l.MaxBodyBytes, v, s.now().UTC()))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	return e, err
}

// Get returns the organization id, or [ErrNotFound].
func (s *Store) Get(ctx context.Context, id string) (Entry, error) {
	return s.get(ctx, s.pool, id)
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Store) get(ctx context.Context, q querier, id string) (Entry, error) {
	e, err := scanEntry(q.QueryRow(ctx, `SELECT `+entryColumns+` FROM cloud.organizations WHERE id::text = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("directory: get organization: %w", err)
	}
	return e, nil
}

// Snapshot returns the region's entries past creating and the feed
// version they reflect, read in one snapshot.
func (s *Store) Snapshot(ctx context.Context, region string) ([]Entry, int64, error) {
	var (
		out []Entry
		ver int64
	)
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT coalesce(max(version), 0) FROM cloud.organizations").Scan(&ver); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+entryColumns+` FROM cloud.organizations
			WHERE region = $1 AND state <> 'creating' ORDER BY id`, region)
		if err != nil {
			return err
		}
		out, err = collectEntries(rows)
		return err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("directory: snapshot: %w", err)
	}
	return out, ver, nil
}

// Changes returns at most limit entries of the region past creating
// changed after version, in version order, and the version to ask after
// next: the last change's, or with fewer than limit changes the feed's
// latest version.
func (s *Store) Changes(ctx context.Context, region string, after int64, limit int) ([]Entry, int64, error) {
	var (
		out []Entry
		ver int64
	)
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT coalesce(max(version), 0) FROM cloud.organizations").Scan(&ver); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+entryColumns+` FROM cloud.organizations
			WHERE region = $1 AND version > $2 AND state <> 'creating' ORDER BY version LIMIT $3`, region, after, limit)
		if err != nil {
			return err
		}
		out, err = collectEntries(rows)
		return err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("directory: changes: %w", err)
	}
	if len(out) == limit {
		ver = out[len(out)-1].Version
	}
	return out, max(ver, after), nil
}

// MemberOrganizations returns the organizations past creating whose
// membership claim names user, by name.
func (s *Store) MemberOrganizations(ctx context.Context, user string) ([]Entry, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+prefixed("o", entryColumns)+` FROM cloud.claims c
		JOIN cloud.organizations o ON o.id::text = c.owner
		WHERE c.kind = $1 AND c.key >= $2 AND c.key < $3 AND o.state <> 'creating'
		ORDER BY o.name, o.id`, ClaimMembership, user+":", user+";")
	if err != nil {
		return nil, fmt.Errorf("directory: member organizations: %w", err)
	}
	out, err := collectEntries(rows)
	if err != nil {
		return nil, fmt.Errorf("directory: member organizations: %w", err)
	}
	return out, nil
}

// prefixed qualifies each column of cols with table.
func prefixed(table, cols string) string {
	parts := strings.Split(cols, ",")
	for i, p := range parts {
		parts[i] = table + "." + strings.TrimSpace(p)
	}
	return strings.Join(parts, ", ")
}

// Claim claims every claim for its owner, all or none: a key its owner
// holds is claimed again, a key another owner holds fails with
// [ConflictError].
func (s *Store) Claim(ctx context.Context, claims ...Claim) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		now := s.now().UTC()
		for _, c := range claims {
			var owner string
			err := tx.QueryRow(ctx, `INSERT INTO cloud.claims (kind, key, owner, claimed_at) VALUES ($1, $2, $3, $4)
				ON CONFLICT (kind, key) DO UPDATE SET kind = excluded.kind RETURNING owner`, c.Kind, c.Key, c.Owner, now).Scan(&owner)
			if err != nil {
				return fmt.Errorf("directory: claim: %w", err)
			}
			if owner != c.Owner {
				return &ConflictError{Claim: c}
			}
		}
		return nil
	})
}

// Release frees the claims their owners hold; a key the owner does not
// hold is ignored.
func (s *Store) Release(ctx context.Context, claims ...Claim) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, c := range claims {
			if _, err := tx.Exec(ctx, `DELETE FROM cloud.claims WHERE kind = $1 AND key = $2 AND owner = $3`, c.Kind, c.Key, c.Owner); err != nil {
				return fmt.Errorf("directory: release: %w", err)
			}
		}
		return nil
	})
}

// IsUniqueViolation reports a unique violation, as two concurrent
// requests of one creator may cause.
func IsUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

// maxSlugLength is the longest slug the core takes.
const maxSlugLength = 63

// Slugify derives an organization's slug from its name as the core does
// (organization.Slugify): lower-case ASCII letters and digits, other runs
// replaced by one hyphen, at most 63 characters; a slug shorter than the
// three characters a cell takes is completed with "-org", and an empty
// one is "org".
func Slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
			continue
		}
		dash = true
	}
	s := b.String()
	if len(s) > maxSlugLength {
		s = strings.TrimRight(s[:maxSlugLength], "-")
	}
	switch {
	case s == "":
		return "org"
	case len(s) < 3:
		return s + "-org"
	}
	return s
}

// suffixed returns base with the suffix -i, trimmed to the longest slug.
func suffixed(base string, i int) string {
	suffix := "-" + strconv.Itoa(i)
	return strings.TrimRight(base[:min(len(base), maxSlugLength-len(suffix))], "-") + suffix
}
