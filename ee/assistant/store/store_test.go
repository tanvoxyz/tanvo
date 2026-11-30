// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tanvoxyz/tanvo/ee/assistant/internal/pgtest"
	"github.com/tanvoxyz/tanvo/ee/assistant/store"
)

var env pgtest.Env

func TestMain(m *testing.M) {
	os.Exit(env.Run(m, func(ctx context.Context, pool *pgxpool.Pool) error {
		return store.Migrate(ctx, pool, slog.New(slog.DiscardHandler))
	}))
}

// clock starts at start and advances a second at each reading.
type clock struct{ ticks atomic.Int64 }

var start = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

func (c *clock) now() time.Time { return start.Add(time.Duration(c.ticks.Add(1)) * time.Second) }

func newStore(t *testing.T) (*store.Store, *clock) {
	c := &clock{}
	return store.New(env.Pool(t), c.now), c
}

var (
	alice = store.Owner{OrganizationID: "org_1", Member: "user:alice"}
	bob   = store.Owner{OrganizationID: "org_1", Member: "user:bob"}
)

func TestClaim(t *testing.T) {
	s, _ := newStore(t)
	ctx := t.Context()
	c, err := s.CreateConversation(ctx, alice, "Invoices", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		owner store.Owner
		id    string
		want  error
	}{
		{"busy while created", alice, c.ID, store.ErrBusy},
		{"another member's", bob, c.ID, store.ErrNotFound},
		{"unknown", alice, "0195f6a0-0000-7000-8000-000000000000", store.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.Claim(ctx, tt.owner, tt.id, time.Minute); !errors.Is(err, tt.want) {
				t.Errorf("got error = %v, want = %v", err, tt.want)
			}
		})
	}
	if err := s.Release(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Claim(ctx, alice, c.ID, time.Minute); err != nil {
		t.Errorf("claim after release: got error = %v, want = nil", err)
	}
	// A claim lapses after its ttl.
	_ = s.Release(ctx, c.ID)
	if _, err := s.Claim(ctx, alice, c.ID, time.Nanosecond); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Claim(ctx, alice, c.ID, time.Minute); err != nil {
		t.Errorf("claim after ttl: got error = %v, want = nil", err)
	}
}

func TestMessages(t *testing.T) {
	s, _ := newStore(t)
	ctx := t.Context()
	c, err := s.CreateConversation(ctx, alice, "Q", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	bodies := []string{`{"role":"user","content":"hi"}`, `{"role":"assistant","content":[]}`}
	for i, b := range bodies {
		m, err := s.AppendMessage(ctx, c.ID, []string{"user", "assistant"}[i], json.RawMessage(b))
		if err != nil {
			t.Fatal(err)
		}
		if m.Seq != i+1 {
			t.Errorf("Seq = %d, want = %d", m.Seq, i+1)
		}
	}
	got, err := s.Messages(ctx, alice, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || string(got[0].Body) != bodies[0] || string(got[1].Body) != bodies[1] || got[1].Role != "assistant" {
		t.Errorf("Messages = %+v, want = the two bodies in order", got)
	}
	if _, err := s.Messages(ctx, bob, c.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("another member's messages: got error = %v, want = %v", err, store.ErrNotFound)
	}
	// Appending touches the conversation.
	conv, err := s.Conversation(ctx, alice, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !conv.UpdatedAt.After(c.UpdatedAt) {
		t.Errorf("UpdatedAt = %v, want = after %v", conv.UpdatedAt, c.UpdatedAt)
	}
	if err := s.DeleteConversation(ctx, alice, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteConversation(ctx, alice, c.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("second delete: got error = %v, want = %v", err, store.ErrNotFound)
	}
}

func TestConversations(t *testing.T) {
	s, _ := newStore(t)
	ctx := t.Context()
	var ids []string
	for _, n := range []string{"a", "b", "c"} {
		c, err := s.CreateConversation(ctx, alice, n, 0)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	if _, err := s.CreateConversation(ctx, bob, "bob's", 0); err != nil {
		t.Fatal(err)
	}
	var got []string
	var after *store.Cursor
	for {
		page, err := s.Conversations(ctx, alice, 2, after)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range page {
			got = append(got, c.ID)
		}
		if len(page) < 2 {
			break
		}
		last := page[len(page)-1]
		after = &store.Cursor{UpdatedAt: last.UpdatedAt, ID: last.ID}
	}
	slices.Reverse(ids)
	if !slices.Equal(got, ids) {
		t.Errorf("conversations = %v, want = %v (newest first)", got, ids)
	}
}

func TestExports(t *testing.T) {
	s, c := newStore(t)
	ctx := t.Context()
	token, err := s.CreateExport(ctx, "org_1", "x.csv", []byte("a\n1\n"), start.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 43 {
		t.Errorf("len(token) = %d, want = 43", len(token))
	}
	name, content, err := s.Export(ctx, token)
	if err != nil || name != "x.csv" || string(content) != "a\n1\n" {
		t.Errorf("Export = %q, %q, %v, want = x.csv, the content, nil", name, content, err)
	}
	if _, _, err := s.Export(ctx, token[:42]+"A"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("wrong token: got error = %v, want = %v", err, store.ErrNotFound)
	}
	c.ticks.Add(int64(2 * time.Hour / time.Second))
	if _, _, err := s.Export(ctx, token); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("expired: got error = %v, want = %v", err, store.ErrNotFound)
	}
	if n, err := s.DeleteExpiredExports(ctx); err != nil || n != 1 {
		t.Errorf("DeleteExpiredExports = %d, %v, want = 1, nil", n, err)
	}
}
