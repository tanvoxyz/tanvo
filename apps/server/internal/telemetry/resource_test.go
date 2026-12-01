package telemetry

import (
	"testing"

	"go.opentelemetry.io/otel/attribute"
)

func TestNewResourceCell(t *testing.T) {
	for _, tt := range []struct {
		name         string
		o            Options
		cell, region string
	}{
		{name: "unset"},
		{name: "set", o: Options{CellID: "fra-1", Region: "fra"}, cell: "fra-1", region: "fra"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res, err := newResource(t.Context(), tt.o)
			if err != nil {
				t.Fatal(err)
			}
			for key, want := range map[attribute.Key]string{"tanvo.cell.id": tt.cell, "cloud.region": tt.region} {
				v, ok := res.Set().Value(key)
				if got := v.AsString(); ok != (want != "") || got != want {
					t.Errorf("%s got = %q (%t), want = %q", key, got, ok, want)
				}
			}
		})
	}
}
