package organization

import (
	"fmt"

	"github.com/tanvoxyz/tanvo/libs/core"
)

// Organization lifecycles and placement epochs are a Tanvo addition (cloud
// §7.2, §7.3).

// Lifecycle is the state of an organization in the cell (the installation)
// that holds it.
type Lifecycle string

// Lifecycle values.
const (
	// LifecycleActive serves reads, writes, ingestion, jobs and the clock.
	LifecycleActive Lifecycle = "active"
	// LifecycleReadOnly serves reads only: writes and ingestion are
	// refused to be retried later, and jobs are held. A move's cut-over
	// and maintenance set it.
	LifecycleReadOnly Lifecycle = "read_only"
	// LifecycleMoved marks an organization moved to another cell: this
	// cell refuses its requests and skips its jobs and its clock work.
	LifecycleMoved Lifecycle = "moved"
)

// LifecycleValues returns every lifecycle.
func LifecycleValues() []Lifecycle {
	return []Lifecycle{LifecycleActive, LifecycleReadOnly, LifecycleMoved}
}

// Valid reports whether l is a declared lifecycle.
func (l Lifecycle) Valid() bool {
	switch l {
	case LifecycleActive, LifecycleReadOnly, LifecycleMoved:
		return true
	}
	return false
}

// FirstEpoch is the epoch of an organization created in its first cell.
const FirstEpoch int64 = 1

// Placement is an organization's lifecycle in this cell and its epoch,
// which increases with each move between cells, so that a request routed
// by a stale directory is refused (fencing).
type Placement struct {
	// Lifecycle is the organization's state in this cell.
	Lifecycle Lifecycle
	// Epoch is the placement epoch, at least [FirstEpoch].
	Epoch int64
}

// ActivePlacement is the placement of a new organization: active, at
// [FirstEpoch].
func ActivePlacement() Placement { return Placement{Lifecycle: LifecycleActive, Epoch: FirstEpoch} }

// OrDefault returns p, or [ActivePlacement] for the zero placement.
func (p Placement) OrDefault() Placement {
	if p == (Placement{}) {
		return ActivePlacement()
	}
	return p
}

// Validate checks that p has a declared lifecycle and a positive epoch.
func (p Placement) Validate() error {
	var v core.Validator
	v.Check(p.Lifecycle.Valid(), "lifecycle_state", core.CodeInvalid)
	v.Check(p.Epoch >= FirstEpoch, "epoch", core.CodeInvalid)
	return v.Err()
}

// ParseLifecycle parses a lifecycle name.
func ParseLifecycle(s string) (Lifecycle, error) {
	if l := Lifecycle(s); l.Valid() {
		return l, nil
	}
	return "", fmt.Errorf("organization lifecycle %q: %w", s, core.ErrInvalidValue)
}
