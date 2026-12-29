package worker

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
)

// The worker takes jobs from its queues until its context ends; a handler
// learns from the queue whether this is the job's last try.
func TestRun(t *testing.T) {
	chat := uuid.New()
	for _, c := range []struct {
		name    string
		typ     string
		payload any
		opts    []asynq.Option
		err     error // what the classifier answers
		state   asynq.TaskState
		result  string
		lastTry bool
	}{
		{"ping answers pong", queue.TypePing, nil, []asynq.Option{asynq.Retention(time.Hour)}, nil, asynq.TaskStateCompleted, "pong", false},
		{"a first try of several", queue.TypeClassifyChat, queue.ClassifyChat{ChatID: chat},
			[]asynq.Option{asynq.MaxRetry(3)}, errors.New("502"), asynq.TaskStateRetry, "", false},
		{"the only try", queue.TypeClassifyChat, queue.ClassifyChat{ChatID: chat},
			[]asynq.Option{asynq.MaxRetry(0)}, errors.New("502"), asynq.TaskStateArchived, "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
			defer rdb.Close()
			body, _ := json.Marshal(c.payload)
			opts := append([]asynq.Option{asynq.Queue(queue.Critical), asynq.TaskID("j")}, c.opts...)
			if _, err := asynq.NewClientFromRedisClient(rdb).Enqueue(asynq.NewTask(c.typ, body), opts...); err != nil {
				t.Fatal(err)
			}
			icap := &fakeClassifier{err: c.err}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			srv := NewServer(rdb, Config{Concurrency: 1, ShutdownTimeout: time.Second})
			go func() {
				done <- Run(ctx, srv, NewMux(&fakeSweeper{}, &fakeEnder{}, icap, &fakeGrader{}, &fakeWriter{}))
			}()
			insp := asynq.NewInspectorFromRedisClient(rdb)
			var info *asynq.TaskInfo
			for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
				var err error
				if info, err = insp.GetTaskInfo(queue.Critical, "j"); err == nil && info.State == c.state {
					break
				}
			}
			cancel()
			if err := <-done; err != nil {
				t.Fatalf("Run = %v", err)
			}
			if info == nil || info.State != c.state || string(info.Result) != c.result {
				t.Fatalf("job %+v", info)
			}
			if c.err != nil && (len(icap.lastTrys) != 1 || icap.lastTrys[0] != c.lastTry) {
				t.Fatalf("last try %v, want one %v", icap.lastTrys, c.lastTry)
			}
		})
	}
}

func TestRunRefuses(t *testing.T) {
	for _, c := range []struct {
		name string
		mux  *asynq.ServeMux
		stop bool
	}{{"a server that was stopped", asynq.NewServeMux(), true}} {
		t.Run(c.name, func(t *testing.T) {
			rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
			defer rdb.Close()
			srv := NewServer(rdb, Config{Concurrency: 1})
			if err := srv.Start(c.mux); err != nil {
				t.Fatal(err)
			}
			srv.Shutdown()
			if err := Run(context.Background(), srv, c.mux); !errors.Is(err, asynq.ErrServerClosed) {
				t.Fatalf("Run = %v", err)
			}
		})
	}
}
