package worker

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hibiken/asynq"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
)

// TestRedisPingEndToEnd needs a real Redis (REDIS_TEST_URL): a test job is
// enqueued, a worker runs it, and its result is read back.
func TestRedisPingEndToEnd(t *testing.T) {
	rdb := queue.TestRedis(t, queue.TestDBWorker)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, NewServer(rdb, Config{Concurrency: 2, ShutdownTimeout: 5 * time.Second}), NewMux(&fakeSweeper{}, &fakeEnder{}, &fakeClassifier{}, &fakeGrader{}, &fakeWriter{}))
	}()
	defer func() { cancel(); <-done }()

	err := queue.NewClient(rdb).Enqueue(context.Background(), queue.Task{
		Type: queue.TypePing, ID: "ping:e2e", Source: queue.SourceSystem, Retention: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	inspector := asynq.NewInspectorFromRedisClient(rdb)
	deadline := time.Now().Add(20 * time.Second)
	for {
		info, err := inspector.GetTaskInfo(queue.Default, "ping:e2e")
		if err == nil && info.State == asynq.TaskStateCompleted {
			if string(info.Result) != "pong" {
				t.Fatalf("result = %q", info.Result)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the ping did not complete: %+v, %v", info, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// TestRedisSameIDRunsOnce: the same task ID enqueued twice runs once (SC-6).
func TestRedisSameIDRunsOnce(t *testing.T) {
	rdb := queue.TestRedis(t, queue.TestDBWorker)
	var runs atomic.Int32
	mux := asynq.NewServeMux()
	mux.HandleFunc(queue.TypePing, func(context.Context, *asynq.Task) error {
		runs.Add(1)
		return nil
	})

	c := queue.NewClient(rdb)
	task := queue.Task{Type: queue.TypePing, ID: "ping:once", Retention: time.Hour}
	first := c.Enqueue(context.Background(), task)
	second := c.Enqueue(context.Background(), task)
	if first != nil || !errors.Is(second, queue.ErrAlreadyQueued) {
		t.Fatalf("enqueue: %v, %v", first, second)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, NewServer(rdb, Config{Concurrency: 2, ShutdownTimeout: 5 * time.Second}), mux)
	}()
	time.Sleep(3 * time.Second)
	// Retained: the finished task still holds its ID.
	if err := c.Enqueue(context.Background(), task); !errors.Is(err, queue.ErrAlreadyQueued) {
		t.Errorf("after the run: %v", err)
	}
	cancel()
	<-done
	if n := runs.Load(); n != 1 {
		t.Errorf("runs = %d, want 1", n)
	}
}
