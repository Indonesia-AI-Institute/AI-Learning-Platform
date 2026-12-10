package scheduler

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
)

// alwaysClaim lets every trigger run, so a one-second job runs each second.
type alwaysClaim struct{}

func (alwaysClaim) Claim(context.Context, string, time.Time) (bool, error) { return true, nil }

// TestRedisLeaderFailover needs a real Redis (REDIS_TEST_URL): two
// schedulers, one leads and the job runs; the leader stops and the other
// takes over and keeps the job running (SC-2).
func TestRedisLeaderFailover(t *testing.T) {
	rdb := queue.TestRedis(t, queue.TestDBScheduler)
	timing := Timing{LeaseTTL: 3 * time.Second, RenewEvery: time.Second, RetryEvery: 500 * time.Millisecond}

	var mu sync.Mutex
	var ran []time.Time
	jobs := []Job{{Name: "tick", Cron: "@every 1s", Find: func(context.Context, time.Time) (int, int, error) {
		mu.Lock()
		ran = append(ran, time.Now())
		mu.Unlock()
		return 0, 0, nil
	}}}
	start := func(owner string) (context.CancelFunc, chan error) {
		ctx, cancel := context.WithCancel(context.Background())
		runner := NewRunner(jobs, nil, &fakeRuns{}, alwaysClaim{}, time.Now)
		done := make(chan error, 1)
		go func() { done <- NewService(rdb, jobs, time.UTC, owner, runner, timing).Run(ctx) }()
		return cancel, done
	}
	leader := func() string { return rdb.Get(context.Background(), LeaseKey).Val() }
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s", what)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}

	stopA, doneA := start("a")
	waitFor("a to lead", func() bool { return leader() == "a" })
	stopB, doneB := start("b")
	defer func() { stopB(); <-doneB }()
	waitFor("the job to run", func() bool { mu.Lock(); defer mu.Unlock(); return len(ran) >= 2 })
	if leader() != "a" {
		t.Fatalf("b took the lease while a held it: %q", leader())
	}

	stopA()
	<-doneA
	stopped := time.Now()
	waitFor("b to take over", func() bool { return leader() == "b" })
	waitFor("the job to run under b", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(ran) > 0 && ran[len(ran)-1].After(stopped.Add(time.Second))
	})
	t.Logf("b led %v after a stopped", time.Since(stopped).Round(time.Millisecond))
}
