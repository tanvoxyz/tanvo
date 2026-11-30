package realtimeusage

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/tanvoxyz/tanvo/libs/core/catalog"
	"github.com/tanvoxyz/tanvo/libs/metering"
)

// Separator parts a dimension key: a control character JSON always
// escapes, so neither part contains it.
const Separator = "\x1f"

// OtherKey is the key of the series folding the smaller dimensions of a
// chart. The charge default has an empty key, so the folded series takes
// one no dimension can take; it is no dimension filter.
const OtherKey = "__other__"

// Dimension is what a usage is split on: the values of its charge filter
// and of its pricing group keys.
type Dimension struct {
	// Key identifies the dimension across plans: the charge filter values
	// as JSON, [Separator], then the pricing group values as JSON. Two
	// plans filtering a metric on the same values share it.
	Key string
	// Name is the name an invoice gives a filter without a display name:
	// the values, a key filtered on every value standing for its values;
	// empty for the charge default.
	Name string
	// Values are the filter values then the pricing group values by key.
	Values map[string][]string
}

// filterPart returns the part of a dimension key naming the filter values;
// "" for the charge default.
//
// source: app/services/realtime_usage/reports/dimension_key.rb:25-28
func filterPart(f *catalog.ChargeFilter) (string, error) {
	if f == nil || len(f.Values) == 0 {
		return "", nil
	}
	values := make(map[string][]string, len(f.Values))
	for k, v := range f.Values {
		values[k] = slices.Sorted(slices.Values(v))
	}
	b, err := json.Marshal(values)
	if err != nil {
		return "", fmt.Errorf("dimension of charge filter %s: %w", f.ID, err)
	}
	return string(b), nil
}

// groupPart returns the part of a dimension key naming the pricing group
// values; "" without any.
func groupPart(g metering.Groups) (string, error) {
	if len(g) == 0 {
		return "", nil
	}
	b, err := json.Marshal(g)
	if err != nil {
		return "", fmt.Errorf("dimension of groups: %w", err)
	}
	return string(b), nil
}

// ParseDimension returns the dimension of a key.
//
// source: app/services/realtime_usage/reports/dimension_key.rb:41-46
func ParseDimension(key string) (Dimension, error) {
	filter, grouped, _ := strings.Cut(key, Separator)
	d := Dimension{Key: key, Values: map[string][]string{}}
	var filterKeys, groupKeys []string
	if filter != "" {
		var values map[string][]string
		if err := json.Unmarshal([]byte(filter), &values); err != nil {
			return Dimension{}, fmt.Errorf("dimension %q: %w", key, err)
		}
		maps.Copy(d.Values, values)
		filterKeys = slices.Sorted(maps.Keys(values))
	}
	if grouped != "" {
		var values map[string]*string
		if err := json.Unmarshal([]byte(grouped), &values); err != nil {
			return Dimension{}, fmt.Errorf("dimension %q: %w", key, err)
		}
		for k, v := range values {
			if v == nil {
				d.Values[k] = []string{}
				continue
			}
			d.Values[k] = []string{*v}
		}
		for _, k := range slices.Sorted(maps.Keys(values)) {
			if !slices.Contains(filterKeys, k) {
				groupKeys = append(groupKeys, k)
			}
		}
	}
	var names []string
	for _, k := range slices.Concat(filterKeys, groupKeys) {
		values := d.Values[k]
		if len(values) == 1 && values[0] == catalog.AllFilterValues {
			names = append(names, k)
			continue
		}
		names = append(names, values...)
	}
	d.Name = strings.Join(names, ", ")
	return d, nil
}
