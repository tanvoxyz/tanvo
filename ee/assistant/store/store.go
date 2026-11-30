// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package store keeps the assistant's data in the assistant schema of a
// PostgreSQL database: each member's conversations, their messages as the
// JSON of the agent's messages, and the CSV exports of tool results. The
// schema has its own migrations ([Migrate]).
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound reports a conversation or an export that does not exist,
// belongs to someone else or has expired.
var ErrNotFound = errors.New("store: not found")

// ErrBusy reports a conversation the assistant is still answering.
var ErrBusy = errors.New("store: the conversation is busy")

// Owner is the member a conversation belongs to.
type Owner struct {
	// OrganizationID is the organization's ID.
	OrganizationID string
	// Member is the member as the token's subject names them (user:<id>).
	Member string
}

// Conversation is a conversation of a member with the assistant.
type Conversation struct {
	ID        string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Message is a message of a conversation.
type Message struct {
	ID string
	// Seq is the message's position in the conversation, from 1.
	Seq int
	// Role is the agent message's role: user, assistant or toolResult.
	Role string
	// Body is the JSON of the agent message.
	Body      json.RawMessage
	CreatedAt time.Time
}

// Cursor is the position after which a page of conversations starts.
type Cursor struct {
	UpdatedAt time.Time
	ID        string
}

// Store is the assistant's store.
type Store struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// New returns the store of pool; now is the clock, time.Now when nil.
func New(pool *pgxpool.Pool, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{pool: pool, now: func() time.Time { return now().UTC() }}
}

// CreateConversation creates a conversation of owner named name, claimed
// for ttl as [Store.Claim] does.
func (s *Store) CreateConversation(ctx context.Context, owner Owner, name string, ttl time.Duration) (Conversation, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return Conversation{}, fmt.Errorf("store: %w", err)
	}
	now := s.now()
	c := Conversation{ID: id.String(), Name: name, CreatedAt: now, UpdatedAt: now}
	if _, err := s.pool.Exec(ctx, `INSERT INTO assistant.conversations
		(id, organization_id, member, name, busy_until, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $6)`,
		c.ID, owner.OrganizationID, owner.Member, name, now.Add(ttl), now); err != nil {
		return Conversation{}, fmt.Errorf("store: create conversation: %w", err)
	}
	return c, nil
}

// Claim claims owner's conversation id for one run of the assistant, for
// ttl at most. It fails with [ErrBusy] while another run holds it, and
// with [ErrNotFound] when owner has no such conversation.
func (s *Store) Claim(ctx context.Context, owner Owner, id string, ttl time.Duration) (Conversation, error) {
	now := s.now()
	var c Conversation
	err := s.pool.QueryRow(ctx, `UPDATE assistant.conversations SET busy_until = $4
		WHERE id = $1 AND organization_id = $2 AND member = $3 AND (busy_until IS NULL OR busy_until <= $5)
		RETURNING id, name, created_at, updated_at`,
		id, owner.OrganizationID, owner.Member, now.Add(ttl), now).Scan(&c.ID, &c.Name, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := s.Conversation(ctx, owner, id); err != nil {
			return Conversation{}, err
		}
		return Conversation{}, ErrBusy
	}
	if err != nil {
		return Conversation{}, fmt.Errorf("store: claim conversation: %w", err)
	}
	return c, nil
}

// Release ends the claim on conversation id.
func (s *Store) Release(ctx context.Context, id string) error {
	if _, err := s.pool.Exec(ctx, "UPDATE assistant.conversations SET busy_until = NULL WHERE id = $1", id); err != nil {
		return fmt.Errorf("store: release conversation: %w", err)
	}
	return nil
}

// Conversation returns owner's conversation id.
func (s *Store) Conversation(ctx context.Context, owner Owner, id string) (Conversation, error) {
	var c Conversation
	err := s.pool.QueryRow(ctx, `SELECT id, name, created_at, updated_at FROM assistant.conversations
		WHERE id = $1 AND organization_id = $2 AND member = $3`,
		id, owner.OrganizationID, owner.Member).Scan(&c.ID, &c.Name, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Conversation{}, ErrNotFound
	}
	if err != nil {
		return Conversation{}, fmt.Errorf("store: conversation: %w", err)
	}
	return c, nil
}

// Conversations returns at most limit of owner's conversations, the most
// recently updated first, after cursor when it is set.
func (s *Store) Conversations(ctx context.Context, owner Owner, limit int, after *Cursor) ([]Conversation, error) {
	q := `SELECT id, name, created_at, updated_at FROM assistant.conversations
		WHERE organization_id = $1 AND member = $2`
	args := []any{owner.OrganizationID, owner.Member}
	if after != nil {
		q += " AND (updated_at, id) < ($3, $4)"
		args = append(args, after.UpdatedAt, after.ID)
	}
	q += fmt.Sprintf(" ORDER BY updated_at DESC, id DESC LIMIT %d", limit)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("store: conversations: %w", err)
	}
	var out []Conversation
	var c Conversation
	if _, err := pgx.ForEachRow(rows, []any{&c.ID, &c.Name, &c.CreatedAt, &c.UpdatedAt}, func() error {
		out = append(out, c)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("store: conversations: %w", err)
	}
	return out, nil
}

// Messages returns the messages of owner's conversation id, in order. It
// fails with [ErrNotFound] when owner has no such conversation.
func (s *Store) Messages(ctx context.Context, owner Owner, id string) ([]Message, error) {
	rows, err := s.pool.Query(ctx, `SELECT m.id, m.seq, m.role, m.body, m.created_at
		FROM assistant.messages m JOIN assistant.conversations c ON c.id = m.conversation_id
		WHERE c.id = $1 AND c.organization_id = $2 AND c.member = $3 ORDER BY m.seq`,
		id, owner.OrganizationID, owner.Member)
	if err != nil {
		return nil, fmt.Errorf("store: messages: %w", err)
	}
	var out []Message
	var m Message
	var body []byte
	if _, err := pgx.ForEachRow(rows, []any{&m.ID, &m.Seq, &m.Role, &body, &m.CreatedAt}, func() error {
		m.Body = json.RawMessage(append([]byte(nil), body...))
		out = append(out, m)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("store: messages: %w", err)
	}
	if len(out) == 0 {
		if _, err := s.Conversation(ctx, owner, id); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// AppendMessage appends a message with role and body to conversation id,
// whose claim the caller holds, and marks the conversation updated.
func (s *Store) AppendMessage(ctx context.Context, id, role string, body json.RawMessage) (Message, error) {
	mid, err := uuid.NewV7()
	if err != nil {
		return Message{}, fmt.Errorf("store: %w", err)
	}
	m := Message{ID: mid.String(), Role: role, Body: body, CreatedAt: s.now()}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO assistant.messages (id, conversation_id, seq, role, body, created_at)
			SELECT $1, $2, coalesce(max(seq), 0) + 1, $3, $4, $5 FROM assistant.messages WHERE conversation_id = $2
			RETURNING seq`, m.ID, id, role, string(body), m.CreatedAt).Scan(&m.Seq); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE assistant.conversations SET updated_at = $2 WHERE id = $1", id, m.CreatedAt)
		return err
	})
	if err != nil {
		return Message{}, fmt.Errorf("store: append message: %w", err)
	}
	return m, nil
}

// DeleteConversation deletes owner's conversation id and its messages.
func (s *Store) DeleteConversation(ctx context.Context, owner Owner, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM assistant.conversations WHERE id = $1 AND organization_id = $2 AND member = $3`,
		id, owner.OrganizationID, owner.Member)
	if err != nil {
		return fmt.Errorf("store: delete conversation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CreateExport stores a file of organization org until expiresAt and
// returns the secret that downloads it: 256 random bits, of which the
// store keeps only the hash.
func (s *Store) CreateExport(ctx context.Context, org, filename string, content []byte, expiresAt time.Time) (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("store: %w", err)
	}
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	token := base64.RawURLEncoding.EncodeToString(secret)
	hash := sha256.Sum256([]byte(token))
	if _, err := s.pool.Exec(ctx, `INSERT INTO assistant.exports
		(id, organization_id, token_hash, filename, content, created_at, expires_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		id.String(), org, hash[:], filename, content, s.now(), expiresAt); err != nil {
		return "", fmt.Errorf("store: create export: %w", err)
	}
	return token, nil
}

// Export returns the name and content of the file token downloads, unless
// it has expired.
func (s *Store) Export(ctx context.Context, token string) (filename string, content []byte, err error) {
	hash := sha256.Sum256([]byte(token))
	err = s.pool.QueryRow(ctx, "SELECT filename, content FROM assistant.exports WHERE token_hash = $1 AND expires_at > $2",
		hash[:], s.now()).Scan(&filename, &content)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	if err != nil {
		return "", nil, fmt.Errorf("store: export: %w", err)
	}
	return filename, content, nil
}

// DeleteExpiredExports deletes the exports that have expired and returns
// how many.
func (s *Store) DeleteExpiredExports(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, "DELETE FROM assistant.exports WHERE expires_at <= $1", s.now())
	if err != nil {
		return 0, fmt.Errorf("store: delete expired exports: %w", err)
	}
	return tag.RowsAffected(), nil
}
