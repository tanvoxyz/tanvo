package jobs_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/jobs"
)

// TestMoveJobs moves an organization's pending jobs to another River
// schema: they keep their queue and schedule, a unique key the target
// holds is not duplicated, and the other organizations' jobs stay.
func TestMoveJobs(t *testing.T) {
	t.Parallel()
	pool, src := schema(t)
	_, dst := schema(t)
	reg := jobs.NewRegistry()
	jobs.MustRegister(reg, jobs.Kind{Name: "test.a"}, noop())
	ctx := context.Background()
	dreg := jobs.NewRegistry()
	jobs.MustRegister(dreg, jobs.Kind{Name: "test.a"}, noop())
	from, to := newClient(t, src, reg, jobs.Config{}), newClient(t, dst, dreg, jobs.Config{})
	moved, stays := org(), org()
	later := job("test.a", moved, 2, "")
	later.RunAt = time.Now().Add(time.Hour).Truncate(time.Microsecond)
	if err := inTx(t, func(tx pgx.Tx) error {
		return from.InsertTx(ctx, tx, []port.Job{job("test.a", moved, 1, "k"), later, job("test.a", stays, 3, "")})
	}); err != nil {
		t.Fatal(err)
	}
	// The target already holds the unique key k of the organization.
	if err := to.Insert(ctx, job("test.a", moved, 9, "k")); err != nil {
		t.Fatal(err)
	}
	if n, err := jobs.RunningJobs(ctx, pool, src, moved); err != nil || n != 0 {
		t.Fatalf("RunningJobs() got = %d, %v, want = 0, nil", n, err)
	}
	n, err := jobs.MoveJobs(ctx, pool, pool, src, dst, moved)
	if err != nil || n != 2 {
		t.Fatalf("MoveJobs() got = %d, %v, want = 2, nil", n, err)
	}
	left := rows(t, src)
	if len(left) != 1 || !strings.Contains(left[0].Args, stays.String()) {
		t.Errorf("source jobs got = %+v, want = the other organization's", left)
	}
	got := rows(t, dst)
	if len(got) != 2 {
		t.Fatalf("target jobs got = %+v, want = 2", got)
	}
	if got[1].State != "scheduled" || !got[1].ScheduledAt.Equal(later.RunAt) || got[1].Queue != left[0].Queue || got[1].Kind != "test.a" {
		t.Errorf("moved job got = %+v, want = test.a scheduled at %v", got[1], later.RunAt)
	}
	if n, err := jobs.MoveJobs(ctx, pool, pool, src, dst, moved); err != nil || n != 0 {
		t.Errorf("MoveJobs() again got = %d, %v, want = 0, nil", n, err)
	}
}
