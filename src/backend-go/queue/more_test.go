package queue

import (
	"bytes"
	"context"
	"errors"
	"net"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// A job's ID comes from its item (rule 12), so the same item is queued once.
func TestJobTasks(t *testing.T) {
	id := uuid.MustParse("00000000-0000-0000-0000-00000000000a")
	for _, c := range []struct {
		name string
		task Task
		want Task
	}{
		{"a chat to classify", ClassifyChat{ChatID: id}.Task(SourceAPI),
			Task{Type: TypeClassifyChat, ID: "classify_chat:" + id.String(), Payload: ClassifyChat{ChatID: id}, Queue: Critical, Source: SourceAPI}},
		{"an essay to grade", GradeEssay{AnswerID: id}.Task(SourceScheduler),
			Task{Type: TypeGradeEssay, ID: "grade_essay:" + id.String(), Payload: GradeEssay{AnswerID: id}, Queue: Critical, Source: SourceScheduler}},
		{"a task that ended", TaskEnd{TaskID: id, End: time.Unix(60, 0)}.Task(SourceScheduler),
			Task{Type: TypeTaskEnd, ID: "task_end:" + id.String() + ":60", Payload: TaskEnd{TaskID: id, End: time.Unix(60, 0)}, Source: SourceScheduler}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.task != c.want {
				t.Fatalf("got %+v, want %+v", c.task, c.want)
			}
		})
	}
}

var errRedis = errors.New("redis failure")

// failAt fails the nth command (from 1) sent to Redis from now on.
type failAt struct{ n, seen int }

func (f *failAt) DialHook(next redis.DialHook) redis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) { return next(ctx, network, addr) }
}
func (f *failAt) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}
func (f *failAt) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if f.seen++; f.seen == f.n {
			cmd.SetErr(errRedis)
			return errRedis
		}
		return next(ctx, cmd)
	}
}

func TestEnqueueFailures(t *testing.T) {
	ping := Task{Type: TypePing, ID: "ping:1", Retention: time.Hour}
	for _, c := range []struct {
		name     string
		task     Task
		archived bool // an archived task holds the ID
		failAt   int  // the Redis command that fails
		want     string
	}{
		{"a payload that is not JSON", Task{Type: TypePing, ID: "x", Payload: make(chan int)}, false, 0, "queue: encode system:ping payload"},
		{"Redis fails", ping, false, 1, "redis failure"},
		{"an archived task is replaced", ping, true, 0, ""},
		{"an archived task that cannot be dropped", ping, true, -1, ErrAlreadyQueued.Error()},
	} {
		t.Run(c.name, func(t *testing.T) {
			rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
			defer rdb.Close()
			client := NewClient(rdb)
			hook := &failAt{n: c.failAt}
			if c.archived {
				if err := client.Enqueue(context.Background(), ping); err != nil {
					t.Fatal(err)
				}
				if err := client.insp.ArchiveTask(Default, ping.ID); err != nil {
					t.Fatal(err)
				}
			}
			if c.failAt < 0 {
				// The drop is the last command it takes to replace a task before
				// queueing again: count those of a run that succeeds.
				hook.n = dropCommand(t, rdb.Options().Addr, client, ping)
			}
			rdb.AddHook(hook)
			err := client.Enqueue(context.Background(), c.task)
			if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Enqueue = %v, want %q", err, c.want)
			}
		})
	}
}

// dropCommand is which command of an Enqueue over an archived task deletes
// that task: the one after the conflict and the look at its state. The
// script behind it is loaded first, so it is one command.
func dropCommand(t *testing.T, addr string, c *Client, over Task) int {
	t.Helper()
	other := over
	other.ID = "ping:other"
	if err := c.Enqueue(context.Background(), other); err != nil {
		t.Fatal(err)
	}
	if err := c.insp.ArchiveTask(Default, other.ID); err != nil {
		t.Fatal(err)
	}
	count := &failAt{}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	defer rdb.Close()
	rdb.AddHook(count)
	probe := NewClient(rdb)
	// A client's first Enqueue also announces the queue; the caller's has.
	if err := probe.Enqueue(context.Background(), Task{Type: TypePing, ID: "ping:first"}); err != nil {
		t.Fatal(err)
	}
	count.seen = 0
	task, _ := NewTask(other.Type, nil, "")
	if _, err := probe.c.Enqueue(task, Options(other.Type, other.Queue, other.ID)...); !errors.Is(err, asynq.ErrTaskIDConflict) {
		t.Fatalf("no conflict: %v", err)
	}
	if _, err := probe.insp.GetTaskInfo(Default, other.ID); err != nil {
		t.Fatal(err)
	}
	return count.seen + 1
}

func TestLogger(t *testing.T) {
	var out bytes.Buffer
	was := log.Logger
	log.Logger = zerolog.New(&out)
	defer func() { log.Logger = was }()
	l := NewLogger("worker")
	for _, c := range []struct {
		level string
		write func(...any)
		want  string
	}{
		{"debug", l.Debug, `"level":"debug"`}, {"info", l.Info, `"level":"info"`}, {"warn", l.Warn, `"level":"warn"`},
		{"error", l.Error, `"level":"error"`},
		{"fatal does not stop the process", l.Fatal, `"level":"error"`},
	} {
		t.Run(c.level, func(t *testing.T) {
			out.Reset()
			c.write("two ", "words")
			if got := out.String(); !strings.Contains(got, c.want) || !strings.Contains(got, `"message":"two words"`) || !strings.Contains(got, `"process":"worker"`) {
				t.Fatalf("logged %s", got)
			}
		})
	}
}

// The wait grows between tries, and ends once Redis answers.
func TestWaitForRedisRetries(t *testing.T) {
	for _, c := range []struct {
		name  string
		fails int
	}{{"answers the second time", 1}} {
		t.Run(c.name, func(t *testing.T) {
			rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
			defer rdb.Close()
			hook := &failAt{n: c.fails}
			rdb.AddHook(hook)
			if err := WaitForRedis(context.Background(), rdb); err != nil || hook.seen <= c.fails {
				t.Fatalf("err %v after %d tries", err, hook.seen)
			}
		})
	}
}

func TestAttempt(t *testing.T) {
	for _, c := range []struct {
		name string
		ctx  func(t *testing.T) context.Context
		want int
	}{
		{"outside a job", func(*testing.T) context.Context { return context.Background() }, 1},
		{"in a job's first run", jobContext, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Attempt(c.ctx(t)); got != c.want {
				t.Fatalf("attempt %d, want %d", got, c.want)
			}
		})
	}
}

// jobContext is the context asynq gives a handler.
func jobContext(t *testing.T) context.Context {
	t.Helper()
	rdb := newRedis(t)
	if err := NewClient(rdb).Enqueue(context.Background(), Task{Type: TypePing, ID: "p"}); err != nil {
		t.Fatal(err)
	}
	got := make(chan context.Context, 1)
	srv := asynq.NewServerFromRedisClient(rdb, asynq.Config{Concurrency: 1, Queues: WorkerQueues, LogLevel: asynq.FatalLevel})
	if err := srv.Start(asynq.HandlerFunc(func(ctx context.Context, _ *asynq.Task) error { got <- ctx; return nil })); err != nil {
		t.Fatal(err)
	}
	defer srv.Shutdown()
	select {
	case ctx := <-got:
		return ctx
	case <-time.After(10 * time.Second):
		t.Fatal("the job did not run")
		return nil
	}
}

// stopTB is a testing.TB whose Skip and Fatal end the goroutine, as the
// real ones do, and say which was called.
type stopTB struct {
	testing.TB
	ended string
}

func (s *stopTB) Helper()      {}
func (s *stopTB) Skip(...any)  { s.ended = "skip"; runtime.Goexit() }
func (s *stopTB) Fatal(...any) { s.ended = "fatal"; runtime.Goexit() }

func TestTestRedis(t *testing.T) {
	for _, c := range []struct {
		name, url, ended string
	}{
		{"not set: skipped", "", "skip"},
		{"not a URL", "http://x", "fatal"},
		{"nothing answers", "redis://127.0.0.1:1", "fatal"},
		{"a Redis", "redis://" + miniredis.RunT(t).Addr(), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("REDIS_TEST_URL", c.url)
			tb := &stopTB{TB: t}
			var rdb redis.UniversalClient
			done := make(chan struct{})
			go func() { defer close(done); rdb = TestRedis(tb, TestDBWorker) }()
			<-done
			if tb.ended != c.ended || (rdb != nil) != (c.ended == "") {
				t.Fatalf("ended %q, client %v", tb.ended, rdb)
			}
		})
	}
}
