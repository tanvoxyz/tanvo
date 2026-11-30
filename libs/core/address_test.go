package core_test

import (
	"strings"
	"testing"

	"github.com/tanvoxyz/tanvo/libs/core"
)

func TestAddressValidateLength(t *testing.T) {
	const source = "spec/models/customer_spec.rb:184 (v1.57.0)"
	tests := []struct {
		name string
		a    core.Address
		want []string
	}{
		{name: "lines of 500", a: core.Address{Line1: strings.Repeat("a", 500), Line2: strings.Repeat("é", 500)}},
		{name: "lines of 501", a: core.Address{Line1: strings.Repeat("a", 501), Line2: strings.Repeat("é", 501)}, want: []string{"line1", "line2"}},
		{name: "city of 256", a: core.Address{City: strings.Repeat("a", 256)}, want: []string{"city"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Logf("source: %s", source)
			var got []string
			for _, fe := range core.FieldErrors(tt.a.Validate()) {
				if fe.Code != core.CodeTooLong {
					t.Errorf("code of %s: got = %s, want = %s", fe.Field, fe.Code, core.CodeTooLong)
				}
				got = append(got, fe.Field)
			}
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("fields: got = %v, want = %v", got, tt.want)
			}
		})
	}
}
