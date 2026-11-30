package realtimeusage_test

import (
	"fmt"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/billing/realtimeusage"
	"github.com/tanvoxyz/tanvo/libs/core/catalog"
)

func TestParseDimension(t *testing.T) {
	t.Parallel()
	const src = "spec/services/realtime_usage/reports/dimension_key_spec.rb:"
	sep := realtimeusage.Separator
	tests := []struct {
		name, source, key, wantName, wantValues string
	}{
		{
			name: "names a dimension after its values, and a filter on every value after its key", source: src + "31",
			key:      `{"region":["eu","us"],"tier":["` + catalog.AllFilterValues + `"]}` + sep + `{"model":"sonnet"}`,
			wantName: "eu, us, tier, sonnet", wantValues: "map[model:[sonnet] region:[eu us] tier:[" + catalog.AllFilterValues + "]]",
		},
		{name: "gives the charge default no name", source: src + "41", key: sep, wantValues: "map[]"},
		{name: "names a pricing group without a value by nothing", source: "tanvo", key: sep + `{"model":null}`, wantValues: "map[model:[]]"},
		{name: "names a key both filtered and grouped once", source: "tanvo", key: `{"model":["opus"]}` + sep + `{"model":"opus"}`, wantName: "opus", wantValues: "map[model:[opus]]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d, err := realtimeusage.ParseDimension(tt.key)
			if err != nil {
				t.Fatalf("%s: ParseDimension() error = %v", tt.source, err)
			}
			if d.Key != tt.key || d.Name != tt.wantName || fmt.Sprint(d.Values) != tt.wantValues {
				t.Errorf("%s: got = %q %q %v, want = %q %q %s", tt.source, d.Key, d.Name, d.Values, tt.key, tt.wantName, tt.wantValues)
			}
		})
	}
	if _, err := realtimeusage.ParseDimension("{" + sep); err == nil {
		t.Errorf("malformed key: error got = nil, want = an error")
	}
}
