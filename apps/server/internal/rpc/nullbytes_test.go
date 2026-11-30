package rpc

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	eventv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/event/v1"
)

func TestStripNullBytes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		source string
		msg    proto.Message
		in     string
		want   string
	}{
		{
			name:   "strings, struct keys and values",
			source: "spec/requests/api/v1/events_controller_spec.rb (event property key with a null byte)",
			msg:    &eventv1.IngestEventsRequest{},
			in:     `{"events":[{"transaction_id":"t\u0000x","code":"bm","properties":{"k\u0000ey":"v\u0000","n":[{"d\u0000":"e\u0000"}]}}]}`,
			want:   `{"events":[{"transaction_id":"tx","code":"bm","properties":{"key":"v","n":[{"d":"e"}]}}]}`,
		},
		{
			name:   "string maps",
			source: "app/controllers/concerns/null_byte_guard.rb (nested hashes)",
			msg:    &eventv1.ListEnrichedEventsResponse{},
			in:     `{"enriched_events":[{"transaction_id":"tx","properties":{"a\u0000":"b\u0000","c":"d"}}]}`,
			want:   `{"enriched_events":[{"transaction_id":"tx","properties":{"a":"b","c":"d"}}]}`,
		},
		{
			name:   "no null byte",
			source: "app/controllers/concerns/null_byte_guard.rb (strip_needed?)",
			msg:    &eventv1.IngestEventsRequest{},
			in:     `{"events":[{"transaction_id":"tx","code":"bm"}]}`,
			want:   `{"events":[{"transaction_id":"tx","code":"bm"}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			t.Log("source:", tt.source)
			m := tt.msg.ProtoReflect().New().Interface()
			if err := protojson.Unmarshal([]byte(tt.in), m); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			want := tt.msg.ProtoReflect().New().Interface()
			if err := protojson.Unmarshal([]byte(tt.want), want); err != nil {
				t.Fatalf("Unmarshal(want) error = %v", err)
			}
			stripNullBytes(m.ProtoReflect())
			if !proto.Equal(m, want) {
				t.Errorf("stripNullBytes() got = %v, want = %v", m, want)
			}
			if b, _ := protojson.Marshal(m); strings.Contains(string(b), `\u0000`) {
				t.Errorf("output got = %s, want = no null byte", b)
			}
		})
	}
}
