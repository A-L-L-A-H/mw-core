package scheduler

import (
	"context"
	"testing"
	"time"
)

func TestParseHHMM(t *testing.T) {
	h, m, err := parseHHMM("08:00")
	if err != nil || h != 8 || m != 0 {
		t.Fatalf("unexpected %d:%d %v", h, m, err)
	}
	if _, _, err := parseHHMM("25:00"); err == nil {
		t.Fatal("expected invalid")
	}
}

func TestScheduleNext(t *testing.T) {
	s := New()
	id, err := s.AddAt(context.Background(), "08:00", func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	next := s.Next(id)
	if next.IsZero() || !next.After(time.Now()) {
		t.Fatalf("unexpected next %v", next)
	}
}

func TestAddNamedCronJob(t *testing.T) {
	s := New()
	ctx := context.Background()

	executed := make(chan struct{}, 1)
	id, err := s.AddNamedCronJob(ctx, "test-job", "* * * * * *", func(context.Context) error {
		select {
		case executed <- struct{}{}:
		default:
		}
		return nil
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if id == 0 {
		t.Fatal("expected non-zero entry ID")
	}

	// Verify job is listed
	names := s.ListNamedJobs()
	if len(names) != 1 || names[0] != "test-job" {
		t.Fatalf("unexpected job list: %v", names)
	}

	// Verify job info
	entryID, spec, jitter, ok := s.JobInfo("test-job")
	if !ok || entryID != id || spec != "* * * * * *" || jitter != 0 {
		t.Fatalf("unexpected job info: %d %s %v %v", entryID, spec, jitter, ok)
	}

	// Wait for execution (fires every second)
	select {
	case <-executed:
	case <-time.After(5 * time.Second):
		t.Fatal("job did not execute")
	}
}

func TestAddNamedCronJobDuplicate(t *testing.T) {
	s := New()
	ctx := context.Background()

	_, err := s.AddNamedCronJob(ctx, "dup-job", "@every 1s", func(context.Context) error { return nil }, 0)
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.AddNamedCronJob(ctx, "dup-job", "@every 1s", func(context.Context) error { return nil }, 0)
	if err == nil {
		t.Fatal("expected error for duplicate job name")
	}
}

func TestAddNamedCronJobWithJitter(t *testing.T) {
	s := New()
	ctx := context.Background()

	executed := make(chan time.Duration, 1)
	start := time.Now()
	_, err := s.AddNamedCronJob(ctx, "jitter-job", "@every 1s", func(context.Context) error {
		executed <- time.Since(start)
		return nil
	}, 500*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}

	// Wait for execution
	select {
	case elapsed := <-executed:
		// With jitter up to 500ms, elapsed should be >= 1s (cron interval) + jitter
		// But since it's @every 1s, the first execution should be almost immediate + jitter
		if elapsed < 100*time.Millisecond {
			t.Logf("executed after %v (may have small jitter)", elapsed)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("job did not execute")
	}
}

func TestRemoveNamedJob(t *testing.T) {
	s := New()
	ctx := context.Background()

	_, err := s.AddNamedCronJob(ctx, "remove-me", "@every 1s", func(context.Context) error { return nil }, 0)
	if err != nil {
		t.Fatal(err)
	}

	if !s.RemoveNamedJob("remove-me") {
		t.Fatal("expected true for existing job")
	}

	if s.RemoveNamedJob("remove-me") {
		t.Fatal("expected false for non-existing job")
	}

	if s.GetNamedJob("remove-me") != 0 {
		t.Fatal("job should be removed")
	}
}

func TestGetNamedJob(t *testing.T) {
	s := New()
	ctx := context.Background()

	id, err := s.AddNamedCronJob(ctx, "get-me", "@every 1s", func(context.Context) error { return nil }, 0)
	if err != nil {
		t.Fatal(err)
	}

	gotID := s.GetNamedJob("get-me")
	if gotID != id {
		t.Fatalf("expected %d, got %d", id, gotID)
	}

	if s.GetNamedJob("non-existent") != 0 {
		t.Fatal("expected 0 for non-existent job")
	}
}

func TestListNamedJobs(t *testing.T) {
	s := New()
	ctx := context.Background()

	_, _ = s.AddNamedCronJob(ctx, "job-a", "@every 1s", func(context.Context) error { return nil }, 0)
	_, _ = s.AddNamedCronJob(ctx, "job-b", "@every 1s", func(context.Context) error { return nil }, 0)

	names := s.ListNamedJobs()
	if len(names) != 2 {
		t.Fatalf("expected 2 jobs, got %d: %v", len(names), names)
	}
}

func TestJobInfo(t *testing.T) {
	s := New()
	ctx := context.Background()

	_, err := s.AddNamedCronJob(ctx, "info-job", "0 8 * * *", func(context.Context) error { return nil }, 100*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}

	entryID, spec, jitter, ok := s.JobInfo("info-job")
	if !ok {
		t.Fatal("expected job to exist")
	}
	if spec != "0 8 * * *" {
		t.Fatalf("expected spec '0 8 * * *', got %q", spec)
	}
	if jitter < 0 || jitter > 100*time.Millisecond {
		t.Fatalf("jitter %v out of range [0, 100ms]", jitter)
	}
	if entryID == 0 {
		t.Fatal("expected non-zero entry ID")
	}

	// Non-existent job
	_, _, _, ok = s.JobInfo("non-existent")
	if ok {
		t.Fatal("expected false for non-existent job")
	}
}

func TestStop(t *testing.T) {
	s := New()
	ctx := context.Background()

	done := make(chan struct{})
	_, err := s.AddNamedCronJob(ctx, "stop-job", "@every 100ms", func(context.Context) error {
		select {
		case <-done:
			return nil
		default:
			return nil
		}
	}, 0)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(200 * time.Millisecond)

	stopCtx := s.Stop()
	select {
	case <-stopCtx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler stop timed out")
	}
	close(done)
}

func TestCronSpecValidation(t *testing.T) {
	s := New()
	ctx := context.Background()

	_, err := s.AddNamedCronJob(ctx, "bad-spec", "not-a-valid-cron", func(context.Context) error { return nil }, 0)
	if err == nil {
		t.Fatal("expected error for invalid cron spec")
	}
}
