package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/memstore"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

func TestPlacements(t *testing.T) {
	ctx := t.Context()
	st := memstore.New()
	clock := &testClock{t: time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC)}
	o := organization.New(core.MustParseID[core.OrganizationID]("0192f5d8-8c4e-7a3b-9f1d-2c6b8e0a4d71"), "Acme", clock.Now())
	set := func(p organization.Placement) {
		t.Helper()
		if err := st.InTx(ctx, func(ctx context.Context, r port.Repos) error { return r.Organizations.SetPlacement(ctx, o.ID, p) }); err != nil {
			t.Fatalf("SetPlacement() got = %v, want = nil", err)
		}
	}
	if err := st.InTx(ctx, func(ctx context.Context, r port.Repos) error { return r.Organizations.Create(ctx, o) }); err != nil {
		t.Fatalf("Create() got = %v, want = nil", err)
	}
	p := NewPlacements(st, clock, time.Second)
	readOnly := organization.Placement{Lifecycle: organization.LifecycleReadOnly, Epoch: 1}
	moved := organization.Placement{Lifecycle: organization.LifecycleMoved, Epoch: 2}
	for _, tt := range []struct {
		name   string
		before func()
		want   organization.Placement
	}{
		{"first read", func() {}, organization.ActivePlacement()},
		{"kept within the TTL", func() { set(readOnly) }, organization.ActivePlacement()},
		{"read again after the TTL", func() { clock.Advance(time.Second) }, readOnly},
		{"read again once forgotten", func() { set(moved); p.Forget(o.ID) }, moved},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.before()
			got, err := p.Get(ctx, o.ID)
			if err != nil || got != tt.want {
				t.Errorf("Get() got = %+v, %v, want = %+v, nil", got, err, tt.want)
			}
		})
	}
	if _, err := p.Get(ctx, core.MustParseID[core.OrganizationID]("0192f5d8-8c4e-7a3b-9f1d-2c6b8e0a4d72")); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Get() unknown got = %v, want = %v", err, core.ErrNotFound)
	}
}
