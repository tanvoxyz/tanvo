package port

import (
	"context"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
)

// RevokedSessions is the deny list of the sessions revoked while access
// tokens issued for them may still be valid (cloud §4.1). Access tokens
// are verified offline, so a sign-out, a password change or a revoked
// member's session takes effect at once only through it. libs/auth keeps
// it in the process, shared through a [Cache] when the installation has
// one; Tanvo Cloud's cells fill it from the directory feed.
type RevokedSessions interface {
	// Revoke denies the sessions ids until until.
	Revoke(ctx context.Context, until time.Time, ids ...core.SessionID) error
	// Revoked reports whether the session id is denied.
	Revoked(ctx context.Context, id core.SessionID) bool
}
