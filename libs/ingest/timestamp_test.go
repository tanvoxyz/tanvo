package ingest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/event"
)

func TestTimestampWindow(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)
	configured := window{past: 30 * 24 * time.Hour, future: 24 * time.Hour}
	tests := []struct {
		name   string
		source string
		w      window
		t      time.Time
		want   bool
	}{
		{"no window, old", "spec/services/events/timestamp_window_spec.rb:20", window{}, time.Date(1971, 1, 1, 0, 0, 0, 0, time.UTC), true},
		{"no window, future", "spec/services/events/timestamp_window_spec.rb:21", window{}, time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC), true},
		{"past beyond", "spec/services/events/timestamp_window_spec.rb:32", configured, now.Add(-31 * 24 * time.Hour), false},
		{"future beyond", "spec/services/events/timestamp_window_spec.rb:33", configured, now.Add(25 * time.Hour), false},
		{"past within", "spec/services/events/timestamp_window_spec.rb:37", configured, now.Add(-29 * 24 * time.Hour), true},
		{"future within", "spec/services/events/timestamp_window_spec.rb:38", configured, now.Add(23 * time.Hour), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Log("source:", tt.source)
			if got := tt.w.within(tt.t, now); got != tt.want {
				t.Errorf("within(%v) got = %v, want = %v", tt.t, got, tt.want)
			}
		})
	}
}

func TestCreateTimestampRange(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tests := []struct {
		name      string
		source    string
		maxFuture time.Duration
		timestamp any
		code      string
	}{
		{"before 1970", "spec/services/events/create_service_spec.rb:125", 0, int64(-1), core.CodeOutOfRange},
		{"from 2300", "spec/services/events/create_service_spec.rb:125", 0, int64(99_999_999_999), core.CodeOutOfRange},
		{"beyond the future window", "spec/services/events/create_service_spec.rb:143", 24 * time.Hour, float64(testNow.Add(48 * time.Hour).Unix()), core.CodeOutOfRange},
		{"within the future window", "spec/services/events/create_service_spec.rb:155", 24 * time.Hour, float64(testNow.Add(time.Hour).Unix()), ""},
		{"Infinity", "spec/services/events/create_service_spec.rb:229", 0, "Infinity", event.CodeInvalidTimestamp},
		{"-Infinity", "spec/services/events/create_service_spec.rb:229", 0, "-Infinity", event.CodeInvalidTimestamp},
		{"NaN", "spec/services/events/create_service_spec.rb:229", 0, "NaN", event.CodeInvalidTimestamp},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Log("source:", tt.source)
			h := newHarness(t, ModePostgres)
			h.svc.cfg.MaxFuture = tt.maxFuture
			in := Input{TransactionID: "tx", Code: "bm", ExternalSubscriptionID: "sub", Timestamp: tt.timestamp}
			_, err := h.svc.Create(ctx, testOrg, in, Metadata{})
			if tt.code == "" {
				var ve *core.ValidationError
				if errors.As(err, &ve) && ve.Has("timestamp", core.CodeOutOfRange) {
					t.Errorf("Create() error got = %v, want = no timestamp error", err)
				}
				return
			}
			if !hasField(err, "timestamp", tt.code) {
				t.Errorf("Create() error got = %v, want = timestamp: %s", err, tt.code)
			}
			if got := len(h.tx.writer.events()); got != 0 {
				t.Errorf("stored got = %d, want = 0", got)
			}
		})
	}
}

// source: spec/services/events/create_batch_service_spec.rb:274
func TestCreateBatchTimestampRange(t *testing.T) {
	t.Parallel()
	h := newHarness(t, ModePostgres)
	_, err := h.svc.CreateBatch(context.Background(), testOrg, batch(2, func(in *Input, i int) {
		if i == 1 {
			in.Timestamp = int64(99_999_999_999)
		}
	}), Metadata{})
	var be *BatchError
	if !errors.As(err, &be) || len(be.Errors) != 1 || !hasField(be.Errors[1], "timestamp", core.CodeOutOfRange) {
		t.Fatalf("CreateBatch() error got = %v, want = [1] timestamp: %s", err, core.CodeOutOfRange)
	}
}

func TestNewServiceNegativeWindow(t *testing.T) {
	t.Parallel()
	if _, err := NewService(Config{Catalog: &fakeCatalog{}, MaxPast: -time.Hour}); err == nil {
		t.Error("NewService() error got = nil, want = negative window")
	}
}
