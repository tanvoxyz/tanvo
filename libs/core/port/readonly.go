package port

import (
	"context"
	"errors"
	"sync/atomic"
)

// Read replicas with writer pinning are a Tanvo addition.

// ErrReadOnly is the error of a write in a context marked [ReadOnly] that a
// transactor ran on a read replica: the caller runs its work again in a
// context without the mark, on the primary.
var ErrReadOnly = errors.New("port: write in a read-only context")

type readOnlyKey struct{}

// readOnly is the mark of [ReadOnly]; nil after [ReadWrite].
type readOnly struct {
	// wrote is set by [NoteReadOnlyWrite].
	wrote atomic.Bool
}

// ReadOnly returns ctx marked as reading only: a [Transactor] with a read
// replica may run the transactions of ctx there, read-only, and they fail
// with [ErrReadOnly] when they write, which the transactor notes in ctx
// ([ReadOnlyWrote]). Work that may write must not run in a marked context;
// after a write, a request, message or job reads on the primary by
// dropping the mark ([ReadWrite]).
func ReadOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, readOnlyKey{}, &readOnly{})
}

// ReadWrite returns ctx without the mark of [ReadOnly].
func ReadWrite(ctx context.Context) context.Context {
	if !IsReadOnly(ctx) {
		return ctx
	}
	return context.WithValue(ctx, readOnlyKey{}, (*readOnly)(nil))
}

// IsReadOnly reports whether ctx is marked by [ReadOnly].
func IsReadOnly(ctx context.Context) bool {
	ro, _ := ctx.Value(readOnlyKey{}).(*readOnly)
	return ro != nil
}

// NoteReadOnlyWrite records that a transaction of ctx, marked by
// [ReadOnly], failed with [ErrReadOnly]; it does nothing on an unmarked
// context. Transactors call it, so that the work learns of the write even
// when the error is mapped or dropped on its way out.
func NoteReadOnlyWrite(ctx context.Context) {
	if ro, _ := ctx.Value(readOnlyKey{}).(*readOnly); ro != nil {
		ro.wrote.Store(true)
	}
}

// ReadOnlyWrote reports whether a transaction of ctx, marked by
// [ReadOnly], failed with [ErrReadOnly].
func ReadOnlyWrote(ctx context.Context) bool {
	ro, _ := ctx.Value(readOnlyKey{}).(*readOnly)
	return ro != nil && ro.wrote.Load()
}
