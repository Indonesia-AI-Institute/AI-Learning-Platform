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
		{"ICAP classification (PRD p.27)", Task{Type: TypeClassifyChat, ID: "f", Queue: Critical, Source: SourceAPI},
			Critical, 3, 5 * time.Minute, ""},
		// One call may take 3 x DEFAULT_TIMEOUT (180 s): the job outlasts it.
		{"essay grading (PRD p.17)", Task{Type: TypeGradeEssay, ID: "g", Queue: Critical, Source: SourceAPI},
			Critical, 3, 5 * time.Minute, ""},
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

// An archived task is dead but keeps its ID for up to 90 days: queueing the
// ID again replaces it, or the item would stay Pending. A task that still
// waits, or a finished one kept by its retention, holds its ID (SC-6).
func TestEnqueueOverArchived(t *testing.T) {
	const id = "grade_essay:1"
	for _, tc := range []struct {
		name    string
		handler func(context.Context, *asynq.Task) error // nil: never run
		opts    []asynq.Option
		wantErr error
		want    asynq.TaskState
	}{
		{"its last attempt failed", func(context.Context, *asynq.Task) error { return errors.New("db down") },
			[]asynq.Option{asynq.MaxRetry(0)}, nil, asynq.TaskStatePending},
		{"its last attempt timed out", func(ctx context.Context, _ *asynq.Task) error { <-ctx.Done(); return ctx.Err() },
			[]asynq.Option{asynq.MaxRetry(0), asynq.Timeout(time.Second)}, nil, asynq.TaskStatePending},
		{"it panicked on its last attempt", func(context.Context, *asynq.Task) error { panic("bug") },
			[]asynq.Option{asynq.MaxRetry(0)}, nil, asynq.TaskStatePending},
		{"it waits for a retry", func(context.Context, *asynq.Task) error { return errors.New("502") },
			[]asynq.Option{asynq.MaxRetry(3)}, ErrAlreadyQueued, asynq.TaskStateRetry},
		{"it is done and retained", func(context.Context, *asynq.Task) error { return nil },
			[]asynq.Option{asynq.Retention(time.Hour)}, ErrAlreadyQueued, asynq.TaskStateCompleted},
		{"it has not run yet", nil, nil, ErrAlreadyQueued, asynq.TaskStatePending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rdb := newRedis(t)
			opts := append([]asynq.Option{asynq.Queue(Critical), asynq.TaskID(id)}, tc.opts...)
			if _, err := asynq.NewClientFromRedisClient(rdb).Enqueue(asynq.NewTask(TypeGradeEssay, nil), opts...); err != nil {
				t.Fatal(err)
			}
			insp := asynq.NewInspectorFromRedisClient(rdb)
			if tc.handler != nil {
				srv := asynq.NewServerFromRedisClient(rdb, asynq.Config{Concurrency: 1, Queues: map[string]int{Critical: 1},
					LogLevel: asynq.FatalLevel})
				if err := srv.Start(asynq.HandlerFunc(tc.handler)); err != nil {
					t.Fatal(err)
				}
				for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
					if i, err := insp.GetTaskInfo(Critical, id); err == nil &&
						i.State != asynq.TaskStatePending && i.State != asynq.TaskStateActive {
						break
					}
				}
				srv.Shutdown()
			}
			err := NewClient(rdb).Enqueue(context.Background(), Task{Type: TypeGradeEssay, ID: id, Queue: Critical, Source: SourceScheduler})
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("enqueue: %v, want %v", err, tc.wantErr)
			}
			info, err := insp.GetTaskInfo(Critical, id)
			if err != nil {
				t.Fatal(err)
			}
			if info.State != tc.want {
				t.Errorf("state %s, want %s", info.State, tc.want)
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
