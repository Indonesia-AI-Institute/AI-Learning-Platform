package scheduler

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// syncBuffer is a log writer several goroutines share.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) has(text string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Contains(s.b.String(), text)
}

func captureLog(t *testing.T) *syncBuffer {
	t.Helper()
	was, out := log.Logger, &syncBuffer{}
	log.Logger = zerolog.New(out)
	t.Cleanup(func() { log.Logger = was })
	return out
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// SC-2 on one process: it leads while it holds the lease, steps down when
// it loses it or is stopped, and never gives up on Redis coming back. The
// same with two schedulers is TestRedisLeaderFailover.
func TestServiceRun(t *testing.T) {
	leads := func(o *syncBuffer) bool { return o.has("scheduler.leader") }
	for _, c := range []struct {
		name  string
		cron  string
		renew time.Duration
		until func(t *testing.T, mr *miniredis.Miniredis, out *syncBuffer, ran func() bool)
		held  bool   // the lease is still held once stopped
		log   string // logged by then
	}{
		// No renewal: one that the stop interrupts leaves the lease to expire.
		{"leads, runs its job and releases the lease", "@every 1s", time.Hour, func(t *testing.T, _ *miniredis.Miniredis, o *syncBuffer, ran func() bool) {
			waitUntil(t, "the job", ran)
		}, false, "scheduler.stepped_down"},
		{"renews, then loses the lease to another and follows", "@hourly", 20 * time.Millisecond, func(t *testing.T, mr *miniredis.Miniredis, o *syncBuffer, _ func() bool) {
			waitUntil(t, "the lead", func() bool { return leads(o) })
			time.Sleep(60 * time.Millisecond) // a few renewals
			mr.Set(LeaseKey, "other")
			waitUntil(t, "the loss", func() bool { return o.has("scheduler.lease_lost") })
		}, true, "scheduler.lease_lost"},
		{"a schedule that cannot be read", "not a schedule", time.Hour, func(t *testing.T, _ *miniredis.Miniredis, o *syncBuffer, _ func() bool) {
			waitUntil(t, "the refusal", func() bool { return o.has("scheduler.register_failed") })
		}, true, "scheduler.register_failed"},
		{"Redis is down, then stops for good", "@hourly", 20 * time.Millisecond, func(t *testing.T, mr *miniredis.Miniredis, o *syncBuffer, _ func() bool) {
			mr.SetError("LOADING")
			waitUntil(t, "the lease error", func() bool { return o.has("scheduler.lease_error") })
			mr.SetError("")
			waitUntil(t, "the lead", func() bool { return leads(o) })
			mr.SetError("LOADING")
		}, true, "scheduler."},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := captureLog(t)
			mr, rdb := newRedis(t)
			ran := make(chan struct{}, 100)
			jobs := []Job{{Name: "j", Cron: c.cron, Find: func(context.Context, time.Time) (int, int, error) {
				ran <- struct{}{}
				return 0, 0, nil
			}}}
			timing := Timing{LeaseTTL: time.Minute, RenewEvery: c.renew, RetryEvery: 20 * time.Millisecond}
			s := NewService(rdb, jobs, time.UTC, "me", NewRunner(jobs, nil, &fakeRuns{}, alwaysClaim{}, time.Now), timing)
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { done <- s.Run(ctx) }()
			c.until(t, mr, out, func() bool { return len(ran) > 0 })
			cancel()
			if err := <-done; err != nil {
				t.Fatalf("Run = %v", err)
			}
			mr.SetError("")
			if held := mr.Exists(LeaseKey); held != c.held || !out.has(c.log) {
				t.Fatalf("lease held %v, want %v; %q logged %v", held, c.held, c.log, out.has(c.log))
			}
		})
	}
}

// The lease stays when Redis refuses the release: it expires instead.
func TestReleaseFails(t *testing.T) {
	for _, c := range []struct{ name, log string }{{"logged, and the lead still ends", "scheduler.release_failed"}} {
		t.Run(c.name, func(t *testing.T) {
			out := captureLog(t)
			mr, rdb := newRedis(t)
			s := NewService(rdb, nil, time.UTC, "me", nil, Timing{LeaseTTL: time.Minute, RenewEvery: time.Hour})
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() { defer close(done); s.lead(ctx) }()
			waitUntil(t, "the lead", func() bool { return out.has("scheduler.leader") })
			mr.SetError("LOADING")
			cancel()
			<-done
			if !out.has(c.log) {
				t.Fatalf("%s not logged", c.log)
			}
		})
	}
}

func TestLeaseWithoutRedis(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(ctx context.Context, rdb redis.UniversalClient) (bool, error)
	}{
		{"acquire", func(ctx context.Context, rdb redis.UniversalClient) (bool, error) {
			return NewLease(rdb, LeaseKey, "a", time.Minute).Acquire(ctx)
		}},
		{"claim a tick", func(ctx context.Context, rdb redis.UniversalClient) (bool, error) {
			return NewRedisTicks(rdb).Claim(ctx, "j", time.Now())
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			mr, rdb := newRedis(t)
			mr.SetError("LOADING")
			if ok, err := c.do(context.Background(), rdb); ok || err == nil {
				t.Fatalf("got %v, %v", ok, err)
			}
		})
	}
}

// brokenRuns is a run store and tick claimer whose failing part is chosen;
// it counts what was recorded.
type brokenRuns struct {
	start, finish, paused, claim error
	failures                     int
	finished                     int
}

var errStore = errors.New("store failure")

func (b *brokenRuns) Start(context.Context, string, time.Time) (uuid.UUID, error) {
	return uuid.New(), b.start
}
func (b *brokenRuns) Finish(context.Context, uuid.UUID, string, int, int, *string, time.Time) error {
	b.finished++
	return b.finish
}
func (b *brokenRuns) Paused(context.Context, string, time.Time) error { return b.paused }
func (b *brokenRuns) ConsecutiveFailures(context.Context, string) (int, error) {
	return b.failures, nil
}
func (b *brokenRuns) Claim(context.Context, string, time.Time) (bool, error) {
	return b.claim == nil, b.claim
}

// A run that cannot be claimed or recorded is logged, and Asynq is still
// never asked to retry (SC-5).
func TestRunnerStoreFails(t *testing.T) {
	works := func(context.Context, time.Time) (int, int, error) { return 1, 1, nil }
	fails := func(context.Context, time.Time) (int, int, error) { return 0, 0, errors.New("db down") }
	for _, c := range []struct {
		name     string
		store    brokenRuns
		find     func(context.Context, time.Time) (int, int, error)
		paused   []string
		finds    int
		finished int
		log      string
	}{
		{"the tick cannot be claimed", brokenRuns{claim: errStore}, works, nil, 0, 0, "scheduler.claim_failed"},
		{"the pause cannot be recorded", brokenRuns{paused: errStore}, works, []string{"j"}, 0, 0, "scheduler.record_failed"},
		{"the start cannot be recorded: not run", brokenRuns{start: errStore}, works, nil, 0, 0, "scheduler.record_failed"},
		{"the end cannot be recorded", brokenRuns{finish: errStore}, works, nil, 1, 1, "scheduler.record_failed"},
		{"failed often enough to alert", brokenRuns{failures: 3}, fails, nil, 1, 1, "scheduler.alert"},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := captureLog(t)
			finds := 0
			job := Job{Name: "j", Cron: "@hourly", Find: func(ctx context.Context, tick time.Time) (int, int, error) {
				finds++
				return c.find(ctx, tick)
			}}
			err := NewRunner([]Job{job}, c.paused, &c.store, &c.store, time.Now).Handle(context.Background(), newTrigger("j"))
			if err != nil || finds != c.finds || c.store.finished != c.finished || !out.has(c.log) {
				t.Fatalf("err %v, %d finds, %d finished, logged %v", err, finds, c.store.finished, out.has(c.log))
			}
		})
	}
}
