package rpc

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
)

// CellEpochHeader carries the placement epoch the router read from the
// directory; a cell refuses a request whose epoch is not the
// organization's (fencing, cloud §7.3). Requests without it, such as
// those of a self-hosted installation, are not fenced.
const CellEpochHeader = "X-Tanvo-Cell-Epoch"

// RetryAfterSeconds is the Retry-After sent with a write refused while the
// organization is read-only.
const RetryAfterSeconds = 5

// Reasons of the lifecycle errors (cloud §7.2).
const (
	// ReasonOrganizationReadOnly: the organization serves reads only for
	// now, as during a move's cut-over; retry after Retry-After.
	ReasonOrganizationReadOnly = "organization_read_only"
	// ReasonOrganizationMoved: the organization has moved to another cell;
	// the router resolves it again.
	ReasonOrganizationMoved = "organization_moved"
	// ReasonStaleEpoch: the request was routed with an epoch that is not
	// the organization's.
	ReasonStaleEpoch = "stale_epoch"
)

// PlacementReader reads an organization's placement in this cell.
type PlacementReader interface {
	// Get returns the placement of org, or core.ErrNotFound.
	Get(ctx context.Context, org core.OrganizationID) (organization.Placement, error)
}

// Lifecycle enforces the lifecycle of the principal's organization (a
// Tanvo addition, cloud §7.2). It runs after [Auth]:
//
//   - a moved organization is refused with FailedPrecondition,
//     organization_moved;
//   - a request whose [CellEpochHeader] is not the organization's epoch is
//     refused with FailedPrecondition, stale_epoch;
//   - a read-only organization serves the NO_SIDE_EFFECTS RPCs and refuses
//     the others with Unavailable, organization_read_only, and Retry-After.
//
// Every refusal answers the organization's epoch in [CellEpochHeader].
//
// Requests without an organization (anonymous RPCs, sessions without the
// organization header) pass.
func Lifecycle(p PlacementReader) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			pr, ok := Principal(ctx)
			if !ok || pr.OrganizationID.IsZero() {
				return next(ctx, spec, stream)
			}
			pl, err := p.Get(ctx, pr.OrganizationID)
			if errors.Is(err, core.ErrNotFound) {
				return newError(connect.CodeFailedPrecondition, ReasonOrganizationMoved, "the organization is not in this cell")
			}
			if err != nil {
				return Error(ctx, err)
			}
			info, _ := connect.CallInfoForServerContext(ctx)
			if err := CheckPlacement(pl, epochHeader(info), spec.IdempotencyLevel == connect.IdempotencyNoSideEffects); err != nil {
				if info != nil {
					info.ResponseHeader().Set(CellEpochHeader, strconv.FormatInt(pl.OrDefault().Epoch, 10))
					if err.Code() == connect.CodeUnavailable {
						info.ResponseHeader().Set("Retry-After", strconv.Itoa(RetryAfterSeconds))
					}
				}
				return err
			}
			return next(ctx, spec, stream)
		}
	}
}

// epochHeader returns the value of [CellEpochHeader], or "".
func epochHeader(info *connect.CallInfo) string {
	if info == nil {
		return ""
	}
	return info.RequestHeader().Get(CellEpochHeader)
}

// CheckPlacement returns the Connect error refusing a request to an
// organization at pl, routed with the epoch header (empty when absent),
// that reads only when read; nil when it may run. The ErrorInfo metadata
// carry the organization's "epoch", and "retry_after" in seconds for a
// read-only refusal.
func CheckPlacement(pl organization.Placement, epoch string, read bool) *connect.Error {
	pl = pl.OrDefault()
	md := map[string]string{"epoch": strconv.FormatInt(pl.Epoch, 10)}
	if pl.Lifecycle == organization.LifecycleMoved {
		return placementError(connect.CodeFailedPrecondition, ReasonOrganizationMoved, "the organization has moved to another cell", md)
	}
	if epoch != "" {
		if n, err := strconv.ParseInt(epoch, 10, 64); err != nil || n != pl.Epoch {
			return placementError(connect.CodeFailedPrecondition, ReasonStaleEpoch, "the request was routed with a stale placement epoch", md)
		}
	}
	if pl.Lifecycle == organization.LifecycleReadOnly && !read {
		md["retry_after"] = strconv.Itoa(RetryAfterSeconds)
		return placementError(connect.CodeUnavailable, ReasonOrganizationReadOnly, "the organization is read-only for now; retry later", md)
	}
	return nil
}

func placementError(code connect.Code, reason, msg string, md map[string]string) *connect.Error {
	e := connect.NewError(code, msg)
	if d, err := connectproto.NewErrorDetail(&errdetails.ErrorInfo{Reason: reason, Domain: ErrorDomain, Metadata: md}); err == nil {
		e = e.WithDetail(d)
	}
	return e
}

// refusePlacement answers 503 with Retry-After and returns true when the
// organization may not serve an HTTP request outside the RPCs, such as a
// provider webhook or an x402 payment link: it is moved (the router sends
// the retry to its new cell) or, for a write, read-only. Like the RPCs'
// refusals, it answers the organization's epoch in [CellEpochHeader]. A
// nil p and an unknown organization pass, for the handler to answer.
func refusePlacement(ctx context.Context, w http.ResponseWriter, p PlacementReader, org core.OrganizationID, write bool) bool {
	if p == nil {
		return false
	}
	pl, err := p.Get(ctx, org)
	if err != nil {
		return false
	}
	pl = pl.OrDefault()
	if pl.Lifecycle == organization.LifecycleMoved || (write && pl.Lifecycle == organization.LifecycleReadOnly) {
		w.Header().Set(CellEpochHeader, strconv.FormatInt(pl.Epoch, 10))
		w.Header().Set("Retry-After", strconv.Itoa(RetryAfterSeconds))
		http.Error(w, "organization unavailable in this cell; retry later", http.StatusServiceUnavailable)
		return true
	}
	return false
}
