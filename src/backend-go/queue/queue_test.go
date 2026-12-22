package queue

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

func newRedis(t *testing.T) redis.UniversalClient {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	return rdb
}

// SC-6, E-6: a task needs an ID, and an ID still queued is "already
// queued", which callers treat as success.
func TestEnqueue(t *testing.T) {
	ping := Task{Type: TypePing, ID: "ping:1", Source: SourceSystem, Payload: map[string]int{"n": 1}}
	for _, tc := range []struct {
		name    string
		before  []Task // enqueued first
		task    Task
		wantErr error
	}{
		{"needs an ID", nil, Task{Type: TypePing}, ErrNoTaskID},
		{"a new ID is queued", nil, ping, nil},
		{"the same ID again is already queued", []Task{ping}, ping, ErrAlreadyQueued},
		{"another ID is queued", []Task{ping}, Task{Type: TypePing, ID: "ping:2"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := NewClient(newRedis(t))
			for _, b := range tc.before {
				if err := c.Enqueue(context.Background(), b); err != nil {
					t.Fatal(err)
				}
			}
			if err := c.Enqueue(context.Background(), tc.task); !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

// What an enqueued task carries: queue, retries and timeout by type, the
// payload as JSON and the source header (SC-8).
func TestEnqueuedTask(t *testing.T) {
	for _, tc := range []struct {
		name      string
		task      Task
		wantQueue string
		wantRetry int
		wantTime  time.Duration
		wantBody  string
	}{
		{"ping", Task{Type: TypePing, ID: "a", Source: SourceSystem, Payload: map[string]int{"n": 1}},
			Default, 3, 30 * time.Second, `{"n":1}`},
		{"sweep", Task{Type: TypeTaskImageSweep, ID: "b", Source: SourceScheduler}, Default, 3, 5 * time.Minute, ""},
		{"scheduler trigger, never retried (SC-5)", Task{Type: TypeSchedulerRun, ID: "c", Queue: Scheduler, Source: SourceScheduler},
			Scheduler, 0, 5 * time.Minute, ""},
		{"unknown type, defaults", Task{Type: "other:type", ID: "d", Queue: Low, Source: SourceAPI}, Low, 3, 10 * time.Minute, ""},
		{"analytics event, 3 retries (PRD p.36, D-043)", Task{Type: TypeAnalyticsEvent, ID: "e", Queue: Low, Source: SourceAPI},
			Low, 3, 10 * time.Second, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rdb := newRedis(t)
			if err := NewClient(rdb).Enqueue(context.Background(), tc.task); err != nil {
				t.Fatal(err)
			}
			info, err := asynq.NewInspectorFromRedisClient(rdb).GetTaskInfo(tc.wantQueue, tc.task.ID)
			if err != nil {
				t.Fatal(err)
			}
			if info.Type != tc.task.Type || info.MaxRetry != tc.wantRetry || info.Timeout != tc.wantTime ||
				string(info.Payload) != tc.wantBody || info.Headers["source"] != tc.task.Source {
				t.Errorf("task info: %+v", info)
			}
		})
	}
}

func TestOpenRedis(t *testing.T) {
	for _, tc := range []struct {
		name    string
		url     string
		wantErr bool
	}{
		{"not a URL", "not a url", true},
		{"wrong scheme", "http://redis:6379", true},
		{"with a password and database", "redis://:pw@redis:6379/0", false},
		{"no password", "redis://localhost:6379", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rdb, err := OpenRedis(tc.url)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if rdb != nil {
				rdb.Close()
			}
		})
	}
}

func TestWaitForRedis(t *testing.T) {
	for _, tc := range []struct {
		name    string
		up      bool
		wantErr error
	}{
		{"answers at once", true, nil},
		{"down until the context ends", false, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
			if tc.up {
				rdb = redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
			}
			defer rdb.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
			defer cancel()
			if err := WaitForRedis(ctx, rdb); !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
