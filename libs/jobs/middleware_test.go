package jobs_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/tanvoxyz/tanvo/libs/core/port"
	"github.com/tanvoxyz/tanvo/libs/jobs"
)

func TestCheckSchema(t *testing.T) {
	t.Parallel()
	pool, s := schema(t)
	ctx := context.Background()
	if err := jobs.CheckSchema(ctx, pool, s); err != nil {
		t.Errorf("CheckSchema(migrated) = %v, want = nil", err)
	}
	if err := jobs.CheckSchema(ctx, pool, s+"_missing"); err == nil {
		t.Error("CheckSchema(missing) = nil, want = an error")
	}
}

func TestMiddlewareWrapsWork(t *testing.T) {
	t.Parallel()
	_, s := schema(t)
	var wrapped, ran atomic.Int32
	mw := river.WorkerMiddlewareFunc(func(ctx context.Context, _ *rivertype.JobRow, doInner func(context.Context) error) error {
		wrapped.Add(1)
		return doInner(ctx)
	})
	reg := jobs.NewRegistry()
	jobs.MustRegister(reg, jobs.Kind{Name: "test.middleware"}, jobs.HandlerFunc[testArgs](func(context.Context, *jobs.Job[testArgs]) error {
		ran.Add(1)
		return nil
	}))
	c := newClient(t, s, reg, jobs.Config{Work: []port.Queue{port.QueueDefault}, DisablePeriodic: true, Middleware: []rivertype.Middleware{mw}})
	start(t, c)
	if err := c.Insert(context.Background(), job("test.middleware", org(), 1, "")); err != nil {
		t.Fatalf("Insert() = %v", err)
	}
	eventually(t, 10*time.Second, "job worked", func() bool { return ran.Load() == 1 })
	if got := wrapped.Load(); got != 1 {
		t.Errorf("middleware calls got = %d, want = 1", got)
	}
}

func TestObserver(t *testing.T) {
	t.Parallel()
	_, s := schema(t)
	zero := func(int) time.Duration { return 0 }
	errDeclined := errors.New("declined")
	reg := jobs.NewRegistry()
	jobs.MustRegister(reg, jobs.Kind{Name: "test.flaky", Backoff: zero}, jobs.HandlerFunc[testArgs](func(_ context.Context, j *jobs.Job[testArgs]) error {
		if j.Attempt == 1 {
			return fmt.Errorf("busy: %w", jobs.ErrRetriable)
		}
		return nil
	}))
	jobs.MustRegister(reg, jobs.Kind{Name: "test.reported"}, jobs.HandlerFunc[testArgs](func(ctx context.Context, _ *jobs.Job[testArgs]) error {
		port.ReportJobFailure(ctx, errDeclined)
		return nil
	}))
	jobs.MustRegister(reg, jobs.Kind{Name: "test.permanent"}, jobs.HandlerFunc[testArgs](func(context.Context, *jobs.Job[testArgs]) error {
		return jobs.Permanent(errDeclined)
	}))
	var mu sync.Mutex
	seen := map[string][]string{}
	observe := func(_ context.Context, o jobs.Outcome) {
		mu.Lock()
		defer mu.Unlock()
		seen[o.Kind] = append(seen[o.Kind], fmt.Sprintf("%d %t %t %s", o.Attempt, o.Err != nil, o.Final, o.Args))
	}
	c := newClient(t, s, reg, jobs.Config{Work: []port.Queue{port.QueueDefault}, DisablePeriodic: true, Observer: observe})
	start(t, c)
	o := org()
	if err := c.Insert(context.Background(), job("test.flaky", o, 1, ""), job("test.reported", o, 2, ""), job("test.permanent", o, 3, "")); err != nil {
		t.Fatalf("Insert() = %v", err)
	}
	want := map[string][]string{
		"test.flaky":     {`1 true false {"n": 1}`, `2 false true {"n": 1}`},
		"test.reported":  {`1 true true {"n": 2}`},
		"test.permanent": {`1 true true {"n": 3}`},
	}
	eventually(t, 20*time.Second, "outcomes observed", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(seen["test.flaky"]) == 2 && len(seen["test.reported"]) == 1 && len(seen["test.permanent"]) == 1
	})
	mu.Lock()
	defer mu.Unlock()
	for k, w := range want {
		if got := seen[k]; !slices.Equal(got, w) {
			t.Errorf("%s outcomes got = %q, want = %q", k, got, w)
		}
	}
}
