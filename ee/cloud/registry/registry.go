// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

// Package registry reads Tanvo Cloud's region, cell and plan registries
// (cloud §2.3, §10, §11): YAML files in a GitOps repository, one per
// region under regions/, one per cell under cells/ and one per plan under
// plans/. The registries are data: adding a region or a cell, or changing
// a cell's capacity or a plan's limits, is a change to them, read at the
// next placement decision or billing sync.
package registry

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// CellState is a cell's place in its lifecycle (cloud §6).
type CellState string

// The cell states.
const (
	// CellProvisioning: being built; takes no organizations, serves none.
	CellProvisioning CellState = "provisioning"
	// CellOpen: takes new organizations.
	CellOpen CellState = "open"
	// CellClosed: serves its organizations, takes no new ones.
	CellClosed CellState = "closed"
	// CellDraining: serves its organizations while they move out.
	CellDraining CellState = "draining"
	// CellRetired: serves nothing.
	CellRetired CellState = "retired"
)

// Serves reports whether a cell in state s serves its organizations.
func (s CellState) Serves() bool {
	return s == CellOpen || s == CellClosed || s == CellDraining
}

// Registry is the region and cell registries, validated, with each
// cell's capacity and placement resolved from its region's defaults.
type Registry struct {
	// Regions are the regions, by code order.
	Regions []Region
	// Cells are the cells, by ID order.
	Cells []Cell
	// Plans are the plans' limits, by code order.
	Plans []Plan
}

// Plan is the limits that come with a plan of Tanvo Cloud's own billing
// (cloud §11), which the routers apply to the organizations subscribed to
// it. Its code is the plan's code in the billing organization.
type Plan struct {
	// Code is the plan's code.
	Code string `yaml:"plan"`
	// Limits are its limits.
	Limits Limits `yaml:"limits"`
}

// Limits are a plan's per-organization limits; zero is the region's
// default.
type Limits struct {
	// RequestsPerSecond is the sustained request rate.
	RequestsPerSecond float64 `yaml:"requests_per_second"`
	// Burst is the burst above it.
	Burst int32 `yaml:"burst"`
	// MaxBodyBytes is the largest request body.
	MaxBodyBytes Bytes `yaml:"max_body_bytes"`
}

// Region is a region's entry: a data-center location named by a city and
// a code (cloud §2.1).
type Region struct {
	// Code is the region's three-letter code, such as fra.
	Code string `yaml:"region"`
	// City is the city it is named by, such as Frankfurt.
	City string `yaml:"city"`
	// Endpoint is the public URL of the region's API.
	Endpoint string `yaml:"endpoint"`
	// Home marks the region running the control plane.
	Home bool `yaml:"home"`
	// BackupRegion is the region its backups are copied to, if any.
	BackupRegion string `yaml:"backup_region"`
	// Capacity is the default capacity of its cells.
	Capacity Capacity `yaml:"capacity"`
	// Placement is the default placement settings of its cells.
	Placement Placement `yaml:"placement"`
	// RetentionPeriod is how long a moved organization's rows stay in the
	// old cell before they are purged; 7 days when empty.
	RetentionPeriod Duration `yaml:"retention_period"`
}

// Cell is a cell's entry (cloud §2.3).
type Cell struct {
	// ID is the cell's ID, such as fra-2.
	ID string `yaml:"cell"`
	// Region is the code of its region.
	Region string `yaml:"region"`
	// State is its lifecycle state.
	State CellState `yaml:"state"`
	// Dedicated marks a cell that takes only the organizations placed in
	// it by name.
	Dedicated bool `yaml:"dedicated"`
	// API is the internal URL of the cell's api Service, which the router
	// forwards to.
	API string `yaml:"api"`
	// Admin is the URL of its CellAdminService; API when empty.
	Admin string `yaml:"admin"`
	// Capacity is its declared capacity, over its region's defaults.
	Capacity Capacity `yaml:"capacity"`
	// Placement is its placement settings, over its region's defaults.
	Placement Placement `yaml:"placement"`
	// Postgres, Kafka, ClickHouse, Valkey and Bucket record the clusters
	// it uses ("regional", or its own); the GitOps layer reads them,
	// placement does not.
	Postgres   any `yaml:"postgres"`
	Kafka      any `yaml:"kafka"`
	ClickHouse any `yaml:"clickhouse"`
	Valkey     any `yaml:"valkey"`
	Bucket     any `yaml:"bucket"`
}

// Capacity is a cell's declared limits; a zero limit is not checked.
type Capacity struct {
	// PostgresDataBytes closes the cell beyond this database size.
	PostgresDataBytes Bytes `yaml:"postgres_data_bytes"`
	// WriteLoadRatio is the share of the primary's measured write capacity
	// at the billing peak.
	WriteLoadRatio float64 `yaml:"write_load_ratio"`
	// Organizations is the number of organizations served.
	Organizations int64 `yaml:"organizations"`
	// EventsPerDay is the number of events ingested a day.
	EventsPerDay float64 `yaml:"events_per_day"`
	// RestoreTimeObjective stops placement when the measured restore time
	// exceeds it.
	RestoreTimeObjective Duration `yaml:"restore_time_objective"`
}

// Placement is a cell's placement settings.
type Placement struct {
	// Weight is its share of new organizations relative to the region's
	// other open cells; 1 when unset.
	Weight *float64 `yaml:"weight"`
	// Headroom closes the cell when its load exceeds 1 − Headroom of any
	// limit; 0.2 when unset.
	Headroom *float64 `yaml:"headroom"`
}

// The defaults of an unset [Placement] field and retention period.
const (
	DefaultWeight          = 1.0
	DefaultHeadroom        = 0.2
	DefaultRetentionPeriod = 7 * 24 * time.Hour
)

// WeightOrDefault returns the weight, or [DefaultWeight].
func (p Placement) WeightOrDefault() float64 {
	if p.Weight == nil {
		return DefaultWeight
	}
	return *p.Weight
}

// HeadroomOrDefault returns the headroom, or [DefaultHeadroom].
func (p Placement) HeadroomOrDefault() float64 {
	if p.Headroom == nil {
		return DefaultHeadroom
	}
	return *p.Headroom
}

// AdminURL returns the URL of the cell's CellAdminService.
func (c Cell) AdminURL() string {
	if c.Admin != "" {
		return c.Admin
	}
	return c.API
}

// Region returns the region of code.
func (r *Registry) Region(code string) (Region, bool) {
	i := slices.IndexFunc(r.Regions, func(x Region) bool { return x.Code == code })
	if i < 0 {
		return Region{}, false
	}
	return r.Regions[i], true
}

// Cell returns the cell of id.
func (r *Registry) Cell(id string) (Cell, bool) {
	i := slices.IndexFunc(r.Cells, func(x Cell) bool { return x.ID == id })
	if i < 0 {
		return Cell{}, false
	}
	return r.Cells[i], true
}

// Plan returns the plan of code.
func (r *Registry) Plan(code string) (Plan, bool) {
	i := slices.IndexFunc(r.Plans, func(x Plan) bool { return x.Code == code })
	if i < 0 {
		return Plan{}, false
	}
	return r.Plans[i], true
}

// RegionCells returns the cells of a region.
func (r *Registry) RegionCells(code string) []Cell {
	var out []Cell
	for _, c := range r.Cells {
		if c.Region == code {
			out = append(out, c)
		}
	}
	return out
}

var (
	regionCode = regexp.MustCompile(`^[a-z]{3}$`)
	planCode   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	cellID     = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`)
)

// ErrInvalid wraps every validation problem of [Load].
var ErrInvalid = errors.New("registry: invalid")

// Load reads regions/*.yaml and cells/*.yaml of fsys and validates them,
// failing with every problem at once. Unknown keys are refused.
func Load(fsys fs.FS) (*Registry, error) {
	var (
		reg  Registry
		errs []error
	)
	bad := func(file, format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s: "+format, append([]any{file}, args...)...))
	}
	regionFiles, err := fs.Glob(fsys, "regions/*.yaml")
	if err != nil {
		return nil, fmt.Errorf("registry: %w", err)
	}
	for _, f := range regionFiles {
		var r Region
		if err := decode(fsys, f, &r); err != nil {
			bad(f, "%v", err)
			continue
		}
		if want := strings.TrimSuffix(path.Base(f), ".yaml"); r.Code != want {
			bad(f, "region %q does not match the file name", r.Code)
		}
		reg.Regions = append(reg.Regions, r)
	}
	cellFiles, err := fs.Glob(fsys, "cells/*.yaml")
	if err != nil {
		return nil, fmt.Errorf("registry: %w", err)
	}
	for _, f := range cellFiles {
		var c Cell
		if err := decode(fsys, f, &c); err != nil {
			bad(f, "%v", err)
			continue
		}
		if want := strings.TrimSuffix(path.Base(f), ".yaml"); c.ID != want {
			bad(f, "cell %q does not match the file name", c.ID)
		}
		reg.Cells = append(reg.Cells, c)
	}
	planFiles, err := fs.Glob(fsys, "plans/*.yaml")
	if err != nil {
		return nil, fmt.Errorf("registry: %w", err)
	}
	for _, f := range planFiles {
		var p Plan
		if err := decode(fsys, f, &p); err != nil {
			bad(f, "%v", err)
			continue
		}
		if want := strings.TrimSuffix(path.Base(f), ".yaml"); p.Code != want {
			bad(f, "plan %q does not match the file name", p.Code)
		}
		reg.Plans = append(reg.Plans, p)
	}
	slices.SortFunc(reg.Plans, func(a, b Plan) int { return strings.Compare(a.Code, b.Code) })
	slices.SortFunc(reg.Regions, func(a, b Region) int { return strings.Compare(a.Code, b.Code) })
	slices.SortFunc(reg.Cells, func(a, b Cell) int { return strings.Compare(a.ID, b.ID) })
	errs = append(errs, reg.validate()...)
	if len(errs) > 0 {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, errors.Join(errs...))
	}
	reg.resolve()
	return &reg, nil
}

// validate returns every problem of the registries.
func (r *Registry) validate() []error {
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	homes := 0
	for _, x := range r.Regions {
		where := "regions/" + x.Code + ".yaml"
		if !regionCode.MatchString(x.Code) {
			bad("%s: region %q is not a three-letter lower-case code", where, x.Code)
		}
		if x.City == "" {
			bad("%s: city is required", where)
		}
		if err := checkURL(x.Endpoint); err != nil {
			bad("%s: endpoint: %v", where, err)
		}
		if x.Home {
			homes++
		}
		if x.BackupRegion != "" {
			if x.BackupRegion == x.Code {
				bad("%s: backup_region is the region itself", where)
			} else if _, ok := r.Region(x.BackupRegion); !ok {
				bad("%s: backup_region %q is not a region", where, x.BackupRegion)
			}
		}
		errs = append(errs, checkCapacity(where, x.Capacity, x.Placement)...)
	}
	if len(r.Regions) > 0 && homes != 1 {
		bad("regions: %d regions are home, want exactly 1", homes)
	}
	for i, x := range r.Regions {
		if i > 0 && r.Regions[i-1].Code == x.Code {
			bad("regions: region %q is listed twice", x.Code)
		}
	}
	for i, c := range r.Cells {
		where := "cells/" + c.ID + ".yaml"
		if i > 0 && r.Cells[i-1].ID == c.ID {
			bad("cells: cell %q is listed twice", c.ID)
		}
		if !cellID.MatchString(c.ID) {
			bad("%s: cell %q is not a lower-case name of at most 32 letters, digits and dashes", where, c.ID)
		}
		if _, ok := r.Region(c.Region); !ok {
			bad("%s: region %q is not a region", where, c.Region)
		}
		switch c.State {
		case CellProvisioning, CellOpen, CellClosed, CellDraining, CellRetired:
		default:
			bad("%s: state %q is not provisioning, open, closed, draining or retired", where, c.State)
		}
		if c.State != CellRetired {
			if err := checkURL(c.API); err != nil {
				bad("%s: api: %v", where, err)
			}
			if c.Admin != "" {
				if err := checkURL(c.Admin); err != nil {
					bad("%s: admin: %v", where, err)
				}
			}
		}
		errs = append(errs, checkCapacity(where, c.Capacity, c.Placement)...)
	}
	for _, p := range r.Plans {
		where := "plans/" + p.Code + ".yaml"
		if !planCode.MatchString(p.Code) {
			bad("%s: plan %q is not a lower-case code of at most 64 letters, digits, dashes and underscores", where, p.Code)
		}
		l := p.Limits
		if l.RequestsPerSecond < 0 || math.IsNaN(l.RequestsPerSecond) || math.IsInf(l.RequestsPerSecond, 0) || l.Burst < 0 || l.MaxBodyBytes < 0 {
			bad("%s: limits must be finite and not negative", where)
		}
	}
	return errs
}

func checkCapacity(where string, c Capacity, p Placement) []error {
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(where+": "+format, args...)) }
	if c.PostgresDataBytes < 0 || c.Organizations < 0 || c.EventsPerDay < 0 || c.RestoreTimeObjective < 0 {
		bad("capacity limits must not be negative")
	}
	if c.WriteLoadRatio < 0 || c.WriteLoadRatio > 1 {
		bad("capacity.write_load_ratio %v is not between 0 and 1", c.WriteLoadRatio)
	}
	if p.Weight != nil && (*p.Weight < 0 || math.IsInf(*p.Weight, 0) || math.IsNaN(*p.Weight)) {
		bad("placement.weight %v must not be negative", *p.Weight)
	}
	if p.Headroom != nil && (*p.Headroom < 0 || *p.Headroom >= 1) {
		bad("placement.headroom %v is not in [0, 1)", *p.Headroom)
	}
	return errs
}

func checkURL(s string) error {
	if s == "" {
		return errors.New("is required")
	}
	u, err := url.Parse(s)
	if err != nil {
		return err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%q is not an http or https URL", s)
	}
	return nil
}

// resolve fills each cell's unset capacity limits and placement settings
// from its region's defaults, and each region's retention period.
func (r *Registry) resolve() {
	for i := range r.Regions {
		if r.Regions[i].RetentionPeriod == 0 {
			r.Regions[i].RetentionPeriod = Duration(DefaultRetentionPeriod)
		}
	}
	for i := range r.Cells {
		c := &r.Cells[i]
		region, _ := r.Region(c.Region)
		d := region.Capacity
		if c.Capacity.PostgresDataBytes == 0 {
			c.Capacity.PostgresDataBytes = d.PostgresDataBytes
		}
		if c.Capacity.WriteLoadRatio == 0 {
			c.Capacity.WriteLoadRatio = d.WriteLoadRatio
		}
		if c.Capacity.Organizations == 0 {
			c.Capacity.Organizations = d.Organizations
		}
		if c.Capacity.EventsPerDay == 0 {
			c.Capacity.EventsPerDay = d.EventsPerDay
		}
		if c.Capacity.RestoreTimeObjective == 0 {
			c.Capacity.RestoreTimeObjective = d.RestoreTimeObjective
		}
		if c.Placement.Weight == nil {
			c.Placement.Weight = region.Placement.Weight
		}
		if c.Placement.Headroom == nil {
			c.Placement.Headroom = region.Placement.Headroom
		}
	}
}

func decode(fsys fs.FS, name string, v any) error {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	return dec.Decode(v)
}

// Bytes is a size in bytes, written as a number or with a binary or
// decimal unit (512MiB, 3TiB, 2GB).
type Bytes int64

var byteUnits = []struct {
	suffix string
	n      float64
}{
	{"KiB", 1 << 10},
	{"MiB", 1 << 20},
	{"GiB", 1 << 30},
	{"TiB", 1 << 40},
	{"PiB", 1 << 50},
	{"KB", 1e3},
	{"MB", 1e6},
	{"GB", 1e9},
	{"TB", 1e12},
	{"PB", 1e15},
	{"B", 1},
}

// ParseBytes parses a size such as 3TiB.
func ParseBytes(s string) (Bytes, error) {
	s = strings.TrimSpace(s)
	mult := 1.0
	for _, u := range byteUnits {
		if num, ok := strings.CutSuffix(s, u.suffix); ok {
			s, mult = strings.TrimSpace(num), u.n
			break
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 || math.IsInf(f, 0) {
		return 0, fmt.Errorf("%q is not a size", s)
	}
	return Bytes(f * mult), nil
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (b *Bytes) UnmarshalYAML(n *yaml.Node) error {
	v, err := ParseBytes(n.Value)
	if err != nil {
		return err
	}
	*b = v
	return nil
}

// Duration is a time.Duration written as Go writes it (1h, 90m), or with
// a day unit (7d).
type Duration time.Duration

// UnmarshalYAML implements yaml.Unmarshaler.
func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	s := strings.TrimSpace(n.Value)
	if days, ok := strings.CutSuffix(s, "d"); ok {
		f, err := strconv.ParseFloat(days, 64)
		if err != nil || f < 0 {
			return fmt.Errorf("%q is not a duration", s)
		}
		*d = Duration(f * float64(24*time.Hour))
		return nil
	}
	v, err := time.ParseDuration(s)
	if err != nil || v < 0 {
		return fmt.Errorf("%q is not a duration", s)
	}
	*d = Duration(v)
	return nil
}
