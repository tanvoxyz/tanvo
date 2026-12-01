// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package placement chooses the cell of a new organization (cloud §6):
// among its region's open cells, the one with the most headroom relative
// to its own declared capacity, weighted by its placement weight. It also
// tells which open cells have passed their headroom, and whether a
// region's open headroom has fallen below one cell of capacity.
package placement

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tanvoxyz/tanvo/ee/cloud/registry"
)

// Load is a cell's measured load; a zero measure counts as none.
type Load struct {
	// PostgresDataBytes is the size of the cell's database.
	PostgresDataBytes int64
	// WriteLoadRatio is the share of the primary's write capacity used at
	// the billing peak.
	WriteLoadRatio float64
	// Organizations is the number of organizations it serves.
	Organizations int64
	// EventsPerDay is the number of events it ingested in the last day.
	EventsPerDay float64
	// RestoreTime is the duration of its last restore drill.
	RestoreTime time.Duration
}

// Utilization returns the highest ratio of load to a declared limit of
// capacity, and the limit it is reached on; a limit of zero is not
// checked, and a capacity without limits gives 0.
func Utilization(c registry.Capacity, l Load) (float64, string) {
	var (
		worst float64
		on    string
	)
	check := func(name string, load, limit float64) {
		if limit <= 0 {
			return
		}
		if r := load / limit; on == "" || r > worst {
			worst, on = r, name
		}
	}
	check("postgres_data_bytes", float64(l.PostgresDataBytes), float64(c.PostgresDataBytes))
	check("write_load_ratio", l.WriteLoadRatio, c.WriteLoadRatio)
	check("organizations", float64(l.Organizations), float64(c.Organizations))
	check("events_per_day", l.EventsPerDay, c.EventsPerDay)
	check("restore_time_objective", float64(l.RestoreTime), float64(c.RestoreTimeObjective))
	return worst, on
}

// Request is what a placement is for.
type Request struct {
	// Region is the region the organization chose.
	Region string
	// Cell names a dedicated cell to place it in, when its plan has one.
	Cell string
}

// ErrNoCapacity reports a region with no open cell under its headroom.
var ErrNoCapacity = errors.New("placement: no open cell has headroom")

// Choose returns the cell of a new organization: the named dedicated cell
// when the request names one (open or closed: a dedicated cell's owner
// fills it), else among the region's open, non-dedicated cells whose
// utilization is below 1 − headroom the one with the highest weight × (1
// − headroom − utilization), ties going to the lower ID. loads holds each
// cell's measured load; a cell missing from it counts as empty.
func Choose(reg *registry.Registry, loads map[string]Load, req Request) (registry.Cell, error) {
	if _, ok := reg.Region(req.Region); !ok {
		return registry.Cell{}, fmt.Errorf("placement: region %q is not a region", req.Region)
	}
	if req.Cell != "" {
		c, ok := reg.Cell(req.Cell)
		switch {
		case !ok:
			return registry.Cell{}, fmt.Errorf("placement: cell %q is not a cell", req.Cell)
		case c.Region != req.Region:
			return registry.Cell{}, fmt.Errorf("placement: cell %q is not in region %q", req.Cell, req.Region)
		case c.State != registry.CellOpen && c.State != registry.CellClosed:
			return registry.Cell{}, fmt.Errorf("placement: cell %q is %s", req.Cell, c.State)
		}
		return c, nil
	}
	var (
		best  registry.Cell
		score = -1.0
	)
	for _, c := range reg.RegionCells(req.Region) {
		if c.State != registry.CellOpen || c.Dedicated {
			continue
		}
		u, _ := Utilization(c.Capacity, loads[c.ID])
		free := 1 - c.Placement.HeadroomOrDefault() - u
		if free <= 0 {
			continue
		}
		if s := c.Placement.WeightOrDefault() * free; s > score || (s == score && c.ID < best.ID) {
			best, score = c, s
		}
	}
	if score <= 0 {
		return registry.Cell{}, fmt.Errorf("%w in region %s", ErrNoCapacity, req.Region)
	}
	return best, nil
}

// Report is a region's capacity: the open cells past their headroom,
// which the control plane closes, and whether an alert is due.
type Report struct {
	// Region is the region's code.
	Region string
	// Full lists the open cells whose utilization has reached 1 −
	// headroom, with the limit reached.
	Full []Full
	// OpenHeadroom is the sum over the open, non-dedicated cells of the
	// share of their capacity still free under their headroom: 1.5 is a
	// cell and a half of room.
	OpenHeadroom float64
	// Alert is set when OpenHeadroom is below one cell.
	Alert bool
}

// Full is an open cell past its headroom.
type Full struct {
	// Cell is the cell's ID.
	Cell string
	// Utilization is its utilization.
	Utilization float64
	// Limit is the limit it is reached on.
	Limit string
}

// Check reports the capacity of every region.
func Check(reg *registry.Registry, loads map[string]Load) []Report {
	var out []Report
	for _, r := range reg.Regions {
		rep := Report{Region: r.Code}
		for _, c := range reg.RegionCells(r.Code) {
			if c.State != registry.CellOpen {
				continue
			}
			u, on := Utilization(c.Capacity, loads[c.ID])
			free := 1 - c.Placement.HeadroomOrDefault() - u
			if free <= 0 {
				rep.Full = append(rep.Full, Full{Cell: c.ID, Utilization: u, Limit: on})
				continue
			}
			if !c.Dedicated {
				rep.OpenHeadroom += free / (1 - c.Placement.HeadroomOrDefault())
			}
		}
		rep.Alert = rep.OpenHeadroom < 1
		slices.SortFunc(rep.Full, func(a, b Full) int { return strings.Compare(a.Cell, b.Cell) })
		out = append(out, rep)
	}
	return out
}
