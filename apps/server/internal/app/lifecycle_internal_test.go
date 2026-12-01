package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/memstore"
	"github.com/tanvoxyz/tanvo/libs/core/organization"
	"github.com/tanvoxyz/tanvo/libs/core/port"
)

type placementMap map[core.OrganizationID]organization.Placement

func (m placementMap) Get(_ context.Context, org core.OrganizationID) (organization.Placement, error) {
	p, ok := m[org]
	if !ok {
		return organization.Placement{}, core.NotFound("organization")
	}
	return p, nil
}

func TestJobLifecycle(t *testing.T) {
	active := core.MustParseID[core.OrganizationID]("0192f5d8-8c4e-7a3b-9f1d-2c6b8e0a4d71")
	readOnly := core.MustParseID[core.OrganizationID]("0192f5d8-8c4e-7a3b-9f1d-2c6b8e0a4d72")
	moved := core.MustParseID[core.OrganizationID]("0192f5d8-8c4e-7a3b-9f1d-2c6b8e0a4d73")
	unknown := core.MustParseID[core.OrganizationID]("0192f5d8-8c4e-7a3b-9f1d-2c6b8e0a4d74")
	p := placementMap{
		active:   organization.ActivePlacement(),
		readOnly: {Lifecycle: organization.LifecycleReadOnly, Epoch: 1},
		moved:    {Lifecycle: organization.LifecycleMoved, Epoch: 2},
	}
	args := func(org core.OrganizationID) []byte { return []byte(`{"org":"` + org.String() + `"}`) }
	for _, tt := range []struct {
		name       string
		args       []byte
		wantRun    bool
		wantSnooze bool
		wantCancel bool
	}{
		{"no organization", []byte(`{}`), true, false, false},
		{"active", args(active), true, false, false},
		{"unknown", args(unknown), true, false, false},
		{"read-only", args(readOnly), false, true, false},
		{"moved", args(moved), false, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ran := false
			mw := jobLifecycle(p).(river.WorkerMiddlewareFunc)
			err := mw.Work(t.Context(), &rivertype.JobRow{Kind: "k", EncodedArgs: tt.args}, func(context.Context) error { ran = true; return nil })
			var snooze *rivertype.JobSnoozeError
			var cancel *rivertype.JobCancelError
			if ran != tt.wantRun || errors.As(err, &snooze) != tt.wantSnooze || errors.As(err, &cancel) != tt.wantCancel {
				t.Errorf("jobLifecycle() got = ran %v, %v, want = ran %v, snooze %v, cancel %v", ran, err, tt.wantRun, tt.wantSnooze, tt.wantCancel)
			}
		})
	}
}

func TestSetOrganizationState(t *testing.T) {
	ctx := t.Context()
	st := memstore.New()
	o := organization.New(core.MustParseID[core.OrganizationID]("0192f5d8-8c4e-7a3b-9f1d-2c6b8e0a4d71"), "Acme", time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC))
	if err := st.InTx(ctx, func(ctx context.Context, r port.Repos) error { return r.Organizations.Create(ctx, o) }); err != nil {
		t.Fatalf("Create() got = %v, want = nil", err)
	}
	for _, tt := range []struct {
		name    string
		org     core.OrganizationID
		state   organization.Lifecycle
		epoch   int64
		want    organization.Placement
		wantErr error
	}{
		{"read-only at the current epoch", o.ID, organization.LifecycleReadOnly, 0, organization.Placement{Lifecycle: organization.LifecycleReadOnly, Epoch: 1}, nil},
		{"moved at a new epoch", o.ID, organization.LifecycleMoved, 2, organization.Placement{Lifecycle: organization.LifecycleMoved, Epoch: 2}, nil},
		{"active keeps the epoch", o.ID, organization.LifecycleActive, 0, organization.Placement{Lifecycle: organization.LifecycleActive, Epoch: 2}, nil},
		{"a lower epoch", o.ID, organization.LifecycleActive, 1, organization.Placement{}, core.ErrConflict},
		{"an unknown organization", core.MustParseID[core.OrganizationID]("0192f5d8-8c4e-7a3b-9f1d-2c6b8e0a4d72"), organization.LifecycleActive, 0, organization.Placement{}, core.ErrNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := setOrganizationState(ctx, st, tt.org, tt.state, tt.epoch)
			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("setOrganizationState() got = %+v, %v, want = %+v, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}
