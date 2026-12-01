// Copyright 2026 The Tanvo Authors
// SPDX-License-Identifier: Elastic-2.0

package main

import (
	"testing"

	"go.opentelemetry.io/otel/attribute"
)

func TestResourceAttributes(t *testing.T) {
	for _, tt := range []struct {
		name string
		env  map[string]string
		want int
	}{
		{name: "unset", want: 1},
		{name: "cell and region", env: map[string]string{"TANVO_CELL_ID": "fra-1", "TANVO_REGION": "fra"}, want: 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			attrs := resourceAttributes(func(k string) string { return tt.env[k] })
			if len(attrs) != tt.want {
				t.Fatalf("attributes got = %v, want = %d", attrs, tt.want)
			}
			set := attribute.NewSet(attrs...)
			for key, env := range map[attribute.Key]string{"tanvo.cell.id": "TANVO_CELL_ID", "cloud.region": "TANVO_REGION"} {
				if v, _ := set.Value(key); v.AsString() != tt.env[env] {
					t.Errorf("%s got = %q, want = %q", key, v.AsString(), tt.env[env])
				}
			}
		})
	}
}
