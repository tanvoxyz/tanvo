package rpc

import (
	"context"
	"log/slog"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	"github.com/tanvoxyz/tanvo/libs/core/port"
)

// Read replicas with writer pinning are a Tanvo addition.

// ReadOnly runs the unary RPCs without side effects (idempotency_level
// NO_SIDE_EFFECTS) in a context marked [port.ReadOnly], so that a store with
// a read replica serves their transactions there. Should one write after
// all, failing on the replica, and send no response, it runs once more on
// the primary with the same request: after a write, the request's reads go
// to the primary. It does nothing to other RPCs, nor where the store has no
// replica.
func ReadOnly() connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			if spec.IdempotencyLevel != connect.IdempotencyNoSideEffects || spec.StreamType != connect.StreamTypeUnary {
				return next(ctx, spec, stream)
			}
			ro := port.ReadOnly(ctx)
			s := &replayStream{ServerStream: stream}
			err := next(ro, spec, s)
			if !port.ReadOnlyWrote(ro) {
				return err
			}
			if s.sent || s.req == nil {
				slog.WarnContext(ctx, "rpc: a read RPC wrote on the replica after it answered", "procedure", spec.Procedure)
				return err
			}
			slog.WarnContext(ctx, "rpc: a read RPC wrote; it runs again on the primary", "procedure", spec.Procedure)
			return next(port.ReadWrite(ctx), spec, &replayStream{ServerStream: stream, req: s.req, replay: true})
		}
	}
}

// replayStream keeps the request of a unary RPC so that it can serve it
// again (replay), and records whether a response was sent.
type replayStream struct {
	connect.ServerStream
	// req is the request received, or to replay.
	req proto.Message
	// replay serves req at the first Receive.
	replay bool
	sent   bool
}

func (s *replayStream) Receive(msg any) error {
	if m, ok := msg.(proto.Message); ok && s.replay {
		s.replay = false
		proto.Reset(m)
		proto.Merge(m, s.req)
		return nil
	}
	if err := s.ServerStream.Receive(msg); err != nil {
		return err
	}
	if m, ok := msg.(proto.Message); ok && s.req == nil {
		s.req = proto.Clone(m)
	}
	return nil
}

func (s *replayStream) Send(msg any) error {
	s.sent = true
	return s.ServerStream.Send(msg)
}
