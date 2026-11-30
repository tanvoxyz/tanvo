package rpc_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	"github.com/tanvoxyz/tanvo/apps/server/internal/rpc"
	"github.com/tanvoxyz/tanvo/libs/core/port"
	eventv1 "github.com/tanvoxyz/tanvo/libs/proto/gen/go/tanvo/event/v1"
)

// unaryStream serves one request and records the responses.
type unaryStream struct {
	req  proto.Message
	sent []any
}

func (s *unaryStream) Receive(msg any) error {
	if s.req == nil {
		return io.EOF
	}
	proto.Merge(msg.(proto.Message), s.req)
	s.req = nil
	return nil
}

func (s *unaryStream) SendHeaders() error { return nil }

func (s *unaryStream) Send(msg any) error {
	s.sent = append(s.sent, msg)
	return nil
}

// Read replicas with writer pinning are a Tanvo addition.
func TestReadOnly(t *testing.T) {
	errWrote := errors.New("wrote on the replica")
	read := connect.Spec{StreamType: connect.StreamTypeUnary, IdempotencyLevel: connect.IdempotencyNoSideEffects, Procedure: "/t/Read"}
	write := connect.Spec{StreamType: connect.StreamTypeUnary, Procedure: "/t/Write"}
	for _, tt := range []struct {
		name string
		spec connect.Spec
		// writes is whether the handler writes; sendFirst whether it
		// answers before it writes.
		writes, sendFirst bool
		// want are the contexts of the runs (true: read-only).
		want    []bool
		wantErr error
		wantTx  []string
	}{
		{"read", read, false, false, []bool{true}, nil, []string{"tx"}},
		{"write", write, true, false, []bool{false}, nil, []string{"tx"}},
		{"read that writes", read, true, false, []bool{true, false}, nil, []string{"tx", "tx"}},
		{"read that writes after answering", read, true, true, []bool{true}, errWrote, []string{"tx"}},
	} {
		var gotTx []string
		var runs []bool
		next := func(ctx context.Context, _ connect.Spec, s connect.ServerStream) error {
			runs = append(runs, port.IsReadOnly(ctx))
			req := &eventv1.GetEventRequest{}
			if err := s.Receive(req); err != nil {
				return err
			}
			if err := s.Receive(&eventv1.GetEventRequest{}); !errors.Is(err, io.EOF) {
				t.Errorf("%s: second Receive() error got = %v, want = %v", tt.name, err, io.EOF)
			}
			gotTx = append(gotTx, req.GetTransactionId())
			if tt.sendFirst {
				_ = s.Send(&eventv1.GetEventResponse{})
			}
			if tt.writes && port.IsReadOnly(ctx) {
				port.NoteReadOnlyWrite(ctx)
				return errWrote
			}
			if !tt.sendFirst {
				return s.Send(&eventv1.GetEventResponse{})
			}
			return nil
		}
		req := &eventv1.GetEventRequest{}
		req.SetTransactionId("tx")
		stream := &unaryStream{req: req}
		err := rpc.ReadOnly()(next)(t.Context(), tt.spec, stream)
		if !errors.Is(err, tt.wantErr) {
			t.Errorf("%s: error got = %v, want = %v", tt.name, err, tt.wantErr)
		}
		if !slices.Equal(runs, tt.want) {
			t.Errorf("%s: runs (read-only) got = %v, want = %v", tt.name, runs, tt.want)
		}
		if !slices.Equal(gotTx, tt.wantTx) {
			t.Errorf("%s: requests got = %v, want = %v", tt.name, gotTx, tt.wantTx)
		}
		if len(stream.sent) != 1 {
			t.Errorf("%s: responses got = %d, want = 1", tt.name, len(stream.sent))
		}
	}
}
