package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
)

func newRedis(t *testing.T) (*miniredis.Miniredis, redis.UniversalClient) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	return mr, rdb
}

func noop(context.Context, time.Time) (int, int, error) { return 0, 0, nil }

// SC-1: the registered jobs, their specs, and the checks on a registry.
func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		jobs    []Job
		wantErr string
	}{
		{"the registered jobs", Jobs(&fakeQueue{}, fakeEnds{}, fakeChats{}, fakeChats{}), ""},
		{"descriptors", []Job{{Name: "a", Cron: "@hourly", Find: noop}, {Name: "b", Cron: "@every 1m", Find: noop}}, ""},
		{"a name twice", []Job{{Name: "a", Cron: "* * * * *", Find: noop}, {Name: "a", Cron: "* * * * *", Find: noop}},
			`"a" is registered twice`},
		{"a bad spec", []Job{{Name: "b", Cron: "every minute", Find: noop}}, `job "b": cron`},
		{"six fields", []Job{{Name: "b", Cron: "0 * * * * *", Find: noop}}, `job "b": cron`},
		{"no Find", []Job{{Name: "c", Cron: "@hourly"}}, `"c" has no Find`},
		{"no name", []Job{{Cron: "@hourly", Find: noop}}, "a job has no name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.jobs)
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Errorf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestRegisteredJobs(t *testing.T) {
	for _, tc := range []struct {
		name string
		cron string
	}{
		{EndedTaskCheck, "*/15 * * * *"},
		{TaskImageSweep, "0 * * * *"},
		{EssayGradingCheck, "*/15 * * * *"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, j := range Jobs(&fakeQueue{}, fakeEnds{}, fakeChats{}, fakeChats{}) {
				if j.Name == tc.name {
					if j.Cron != tc.cron {
						t.Errorf("cron = %q, want %q", j.Cron, tc.cron)
					}
					return
				}
			}
			t.Error("not registered")
		})
	}
}

func TestParseCronOverrides(t *testing.T) {
	for _, tc := range []struct {
		name    string
		in      string
		want    map[string]string
		wantErr bool
	}{
		{"empty", "", map[string]string{}, false},
		{"two, with spaces and a comma list", " ended_task_check = @every 1m ; task_image_sweep=0,30 * * * * ",
			map[string]string{EndedTaskCheck: "@every 1m", TaskImageSweep: "0,30 * * * *"}, false},
		{"trailing separator", "ended_task_check=@hourly;", map[string]string{EndedTaskCheck: "@hourly"}, false},
		{"no =", "ended_task_check", nil, true},
		{"no spec", "ended_task_check=", nil, true},
		{"no name", "=@hourly", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseCronOverrides(tc.in)
			if (err != nil) != tc.wantErr || !tc.wantErr && !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, %v", got, err)
			}
		})
	}
}

func TestApplyOverrides(t *testing.T) {
	for _, tc := range []struct {
		name      string
		overrides map[string]string
		wantCron  string // ended_task_check's
		wantErr   bool
	}{
		{"none", nil, "*/15 * * * *", false},
		{"one job", map[string]string{EndedTaskCheck: "@every 1m"}, "@every 1m", false},
		{"unknown job", map[string]string{"nope": "@hourly"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := Jobs(&fakeQueue{}, fakeEnds{}, fakeChats{}, fakeChats{})
			jobs, err := ApplyOverrides(registry, tc.overrides)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v", err)
			}
			if !tc.wantErr && jobs[0].Cron != tc.wantCron {
				t.Errorf("cron = %q", jobs[0].Cron)
			}
			if registry[0].Cron != "*/15 * * * *" {
				t.Error("ApplyOverrides changed the registry it was given")
			}
		})
	}
}

func TestCheckPaused(t *testing.T) {
	for _, tc := range []struct {
		name    string
		paused  []string
		wantErr bool
	}{
		{"none", nil, false},
		{"known jobs", []string{EndedTaskCheck, TaskImageSweep}, false},
		{"a typo", []string{"ended_tasks_check"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := CheckPaused(Jobs(&fakeQueue{}, fakeEnds{}, fakeChats{}, fakeChats{}), tc.paused); (err != nil) != tc.wantErr {
				t.Errorf("err = %v", err)
			}
		})
	}
}

// The sweep job enqueues one task per tick; a tick enqueued twice is not
// an error (SC-6).
func TestTaskImageSweepJob(t *testing.T) {
	tick := time.Date(2026, 12, 9, 10, 0, 0, 0, model.SchoolZone)
	for _, tc := range []struct {
		name         string
		queueErr     error
		wantEnqueued int
		wantErr      bool
	}{
		{"enqueued", nil, 1, false},
		{"already queued", queue.ErrAlreadyQueued, 0, false},
		{"queue down", errors.New("redis down"), 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := &fakeQueue{err: tc.queueErr}
			found, enqueued, err := Jobs(q, fakeEnds{}, fakeChats{}, fakeChats{})[2].Find(context.Background(), tick)
			if found != 1 || enqueued != tc.wantEnqueued || (err != nil) != tc.wantErr {
				t.Fatalf("found %d, enqueued %d, err %v", found, enqueued, err)
			}
			if tc.queueErr == nil && (len(q.tasks) != 1 || q.tasks[0].ID != "task_images:sweep:2026-12-09T03:00:00Z" ||
				q.tasks[0].Type != queue.TypeTaskImageSweep || q.tasks[0].Source != queue.SourceScheduler) {
				t.Errorf("task: %+v", q.tasks)
			}
		})
	}
}

type fakeEnds struct {
	due []queue.TaskEnd
	err error
}

func (f fakeEnds) Due(context.Context, time.Time) ([]queue.TaskEnd, error) { return f.due, f.err }

type fakeChats struct {
	due []queue.Task
	err error
}

func (f fakeChats) Due(context.Context, time.Time) ([]queue.Task, error) { return f.due, f.err }

// The ended-task check (E-2): one task:end job per ended task, its ID from
// the task and its end, so the same end is queued once and a moved end is
// a new job (E-5).
func TestEndedTaskCheckJob(t *testing.T) {
	tick := time.Date(2026, 12, 18, 0, 15, 0, 0, model.SchoolZone)
	a, b := uuid.MustParse("00000000-0000-0000-0000-00000000000a"), uuid.MustParse("00000000-0000-0000-0000-00000000000b")
	end := time.Date(2026, 12, 17, 23, 59, 0, 0, model.SchoolZone)
	two := []queue.TaskEnd{{TaskID: a, End: end}, {TaskID: b, End: end}}
	stuck := []queue.Task{queue.ClassifyChat{ChatID: a}.Task(queue.SourceScheduler)}
	for _, tc := range []struct {
		name         string
		ends         fakeEnds
		chats        fakeChats
		queueErr     error
		wantFound    int
		wantEnqueued int
		wantErr      bool
		wantIDs      []string
	}{
		{"nothing ended", fakeEnds{}, fakeChats{}, nil, 0, 0, false, nil},
		{"two ended tasks", fakeEnds{due: two}, fakeChats{}, nil, 2, 2, false, []string{
			"task_end:00000000-0000-0000-0000-00000000000a:1797526740",
			"task_end:00000000-0000-0000-0000-00000000000b:1797526740"}},
		{"an ended task and a stuck chat", fakeEnds{due: two[:1]}, fakeChats{due: stuck}, nil, 2, 2, false, []string{
			"task_end:00000000-0000-0000-0000-00000000000a:1797526740",
			"classify_chat:00000000-0000-0000-0000-00000000000a"}},
		{"already queued is success", fakeEnds{due: two}, fakeChats{due: stuck}, queue.ErrAlreadyQueued, 3, 0, false, nil},
		{"queue down", fakeEnds{due: two}, fakeChats{}, errors.New("redis down"), 2, 0, true, nil},
		{"database down", fakeEnds{err: errors.New("db down")}, fakeChats{}, nil, 0, 0, true, nil},
		{"stuck chats not found", fakeEnds{due: two}, fakeChats{err: errors.New("db down")}, nil, 2, 2, true, []string{
			"task_end:00000000-0000-0000-0000-00000000000a:1797526740",
			"task_end:00000000-0000-0000-0000-00000000000b:1797526740"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := &fakeQueue{err: tc.queueErr}
			found, enqueued, err := Jobs(q, tc.ends, tc.chats, fakeChats{})[0].Find(context.Background(), tick)
			if found != tc.wantFound || enqueued != tc.wantEnqueued || (err != nil) != tc.wantErr {
				t.Fatalf("found %d, enqueued %d, err %v", found, enqueued, err)
			}
			var ids []string
			for _, task := range q.tasks {
				if task.Type != queue.TypeTaskEnd && task.Type != queue.TypeClassifyChat || task.Source != queue.SourceScheduler {
					t.Errorf("task: %+v", task)
				}
				ids = append(ids, task.ID)
			}
			if tc.queueErr == nil && !reflect.DeepEqual(ids, tc.wantIDs) {
				t.Errorf("ids %v, want %v", ids, tc.wantIDs)
			}
		})
	}
}

func newTrigger(job string) *asynq.Task {
	body, _ := json.Marshal(trigger{Job: job})
	return asynq.NewTask(queue.TypeSchedulerRun, body)
}

// One run of a job (SC-4, SC-5, SC-6, SC-7): what is recorded, and that
// Asynq is never asked to retry.
func TestRunner(t *testing.T) {
	now := time.Date(2026, 12, 9, 3, 15, 7, 0, time.UTC)
	minute := time.Date(2026, 12, 9, 3, 15, 0, 0, time.UTC)
	succeeds := func(context.Context, time.Time) (int, int, error) { return 4, 3, nil }
	fails := func(context.Context, time.Time) (int, int, error) { return 2, 1, errors.New("db down") }
	panics := func(context.Context, time.Time) (int, int, error) { panic("boom") }
	for _, tc := range []struct {
		name         string
		find         func(context.Context, time.Time) (int, int, error)
		paused       []string
		triggers     []*asynq.Task
		wantFinds    int
		wantRows     []model.SchedulerRun // ID and times not compared
		wantErrText  string
		wantAlertAsk bool
	}{
		{"succeeded", succeeds, nil, []*asynq.Task{newTrigger("j")}, 1,
			[]model.SchedulerRun{{JobName: "j", Status: model.RunSucceeded, ItemsFound: 4, ItemsEnqueued: 3}}, "", false},
		{"failed, with its error", fails, nil, []*asynq.Task{newTrigger("j")}, 1,
			[]model.SchedulerRun{{JobName: "j", Status: model.RunFailed, ItemsFound: 2, ItemsEnqueued: 1}}, "db down", true},
		{"a panic is a failure", panics, nil, []*asynq.Task{newTrigger("j")}, 1,
			[]model.SchedulerRun{{JobName: "j", Status: model.RunFailed}}, "panic: boom", true},
		{"paused", succeeds, []string{"j"}, []*asynq.Task{newTrigger("j")}, 0,
			[]model.SchedulerRun{{JobName: "j", Status: model.RunPaused}}, "", false},
		{"a tick runs once", succeeds, nil, []*asynq.Task{newTrigger("j"), newTrigger("j")}, 1,
			[]model.SchedulerRun{{JobName: "j", Status: model.RunSucceeded, ItemsFound: 4, ItemsEnqueued: 3}}, "", false},
		{"unknown job", succeeds, nil, []*asynq.Task{newTrigger("nope")}, 0, nil, "", false},
		{"bad payload", succeeds, nil, []*asynq.Task{asynq.NewTask(queue.TypeSchedulerRun, []byte("{"))}, 0, nil, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs := &fakeRuns{}
			finds := 0
			var ticks []time.Time
			job := Job{Name: "j", Cron: "@hourly", Find: func(ctx context.Context, tick time.Time) (int, int, error) {
				finds++
				ticks = append(ticks, tick)
				return tc.find(ctx, tick)
			}}
			r := NewRunner([]Job{job}, tc.paused, runs, &fakeTicks{seen: map[string]bool{}}, func() time.Time { return now })
			for _, tr := range tc.triggers {
				if err := r.Handle(context.Background(), tr); err != nil {
					t.Fatalf("Handle asked Asynq to retry: %v", err)
				}
			}
			if finds != tc.wantFinds || len(runs.rows) != len(tc.wantRows) {
				t.Fatalf("finds %d, rows %+v", finds, runs.rows)
			}
			for _, tick := range ticks {
				if !tick.Equal(minute) {
					t.Errorf("tick = %v, want the minute", tick)
				}
			}
			for i, want := range tc.wantRows {
				got := runs.rows[i]
				if got.JobName != want.JobName || got.Status != want.Status || got.ItemsFound != want.ItemsFound ||
					got.ItemsEnqueued != want.ItemsEnqueued || got.FinishedAt == nil {
					t.Errorf("row %d: %+v", i, got)
				}
				if errText := deref(got.Error); errText != tc.wantErrText {
					t.Errorf("row %d error = %q, want %q", i, errText, tc.wantErrText)
				}
			}
			if (runs.failuresAsked > 0) != tc.wantAlertAsk {
				t.Errorf("alert check asked %d times", runs.failuresAsked)
			}
		})
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func TestRedisTicks(t *testing.T) {
	tick := time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		before []time.Time // claimed first
		job    string
		tick   time.Time
		want   bool
	}{
		{"first claim", nil, "j", tick, true},
		{"same job and tick", []time.Time{tick}, "j", tick, false},
		{"next minute", []time.Time{tick}, "j", tick.Add(time.Minute), true},
		{"another job, same tick", []time.Time{tick}, "k", tick, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, rdb := newRedis(t)
			ticks := NewRedisTicks(rdb)
			for _, b := range tc.before {
				if _, err := ticks.Claim(context.Background(), "j", b); err != nil {
					t.Fatal(err)
				}
			}
			if got, err := ticks.Claim(context.Background(), tc.job, tc.tick); got != tc.want || err != nil {
				t.Errorf("claim = %v, %v", got, err)
			}
		})
	}
}

// SC-2: one holder; only the holder renews or releases; it expires.
func TestLease(t *testing.T) {
	type step struct {
		owner  string        // "a" or "b"
		action string        // acquire, renew, release, wait
		wait   time.Duration // for wait
		want   bool          // for acquire and renew
	}
	for _, tc := range []struct {
		name  string
		steps []step
	}{
		{"one holder", []step{{"a", "acquire", 0, true}, {"b", "acquire", 0, false}, {"a", "acquire", 0, true}}},
		{"only the holder renews", []step{{"a", "acquire", 0, true}, {"a", "wait", 40 * time.Second, false},
			{"a", "renew", 0, true}, {"b", "renew", 0, false}, {"a", "wait", 40 * time.Second, false}, {"b", "acquire", 0, false}}},
		{"another's release does nothing", []step{{"a", "acquire", 0, true}, {"b", "release", 0, false}, {"b", "acquire", 0, false}}},
		{"expiry hands over", []step{{"a", "acquire", 0, true}, {"a", "wait", 61 * time.Second, false},
			{"b", "acquire", 0, true}, {"a", "renew", 0, false}}},
		{"release hands over at once", []step{{"a", "acquire", 0, true}, {"a", "release", 0, false}, {"b", "acquire", 0, true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mr, rdb := newRedis(t)
			leases := map[string]*Lease{
				"a": NewLease(rdb, LeaseKey, "a", time.Minute),
				"b": NewLease(rdb, LeaseKey, "b", time.Minute),
			}
			ctx := context.Background()
			for i, s := range tc.steps {
				l := leases[s.owner]
				var got bool
				var err error
				switch s.action {
				case "acquire":
					got, err = l.Acquire(ctx)
				case "renew":
					got, err = l.Renew(ctx)
				case "release":
					if err := l.Release(ctx); err != nil {
						t.Fatalf("step %d: release: %v", i, err)
					}
					continue
				case "wait":
					mr.FastForward(s.wait)
					continue
				}
				if got != s.want || err != nil {
					t.Fatalf("step %d (%s %s) = %v, %v; want %v", i, s.owner, s.action, got, err, s.want)
				}
			}
		})
	}
}

type fakeQueue struct {
	mu    sync.Mutex
	tasks []queue.Task
	err   error
}

func (q *fakeQueue) Enqueue(_ context.Context, t queue.Task) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.err != nil {
		return q.err
	}
	q.tasks = append(q.tasks, t)
	return nil
}

type fakeTicks struct{ seen map[string]bool }

func (f *fakeTicks) Claim(_ context.Context, job string, tick time.Time) (bool, error) {
	k := job + tick.String()
	if f.seen[k] {
		return false, nil
	}
	f.seen[k] = true
	return true, nil
}

type fakeRuns struct {
	rows          []model.SchedulerRun
	failuresAsked int
}

func (f *fakeRuns) Start(_ context.Context, job string, at time.Time) (uuid.UUID, error) {
	id := uuid.New()
	f.rows = append(f.rows, model.SchedulerRun{ID: id, JobName: job, StartedAt: at, Status: model.RunRunning})
	return id, nil
}

func (f *fakeRuns) Finish(_ context.Context, id uuid.UUID, status string, found, enqueued int, errText *string, at time.Time) error {
	for i := range f.rows {
		if f.rows[i].ID == id {
			f.rows[i].Status, f.rows[i].ItemsFound, f.rows[i].ItemsEnqueued = status, found, enqueued
			f.rows[i].Error, f.rows[i].FinishedAt = errText, &at
		}
	}
	return nil
}

func (f *fakeRuns) Paused(_ context.Context, job string, at time.Time) error {
	f.rows = append(f.rows, model.SchedulerRun{ID: uuid.New(), JobName: job, StartedAt: at, FinishedAt: &at, Status: model.RunPaused})
	return nil
}

func (f *fakeRuns) ConsecutiveFailures(context.Context, string) (int, error) {
	f.failuresAsked++
	return 1, nil
}

// essay_grading_check (WP-7, D-029): the essays still Pending an hour after
// they were queued go back on the queue, one grade_essay job each.
func TestEssayGradingCheckJob(t *testing.T) {
	tick := time.Date(2026, 12, 18, 0, 15, 0, 0, model.SchoolZone)
	a, b := uuid.MustParse("00000000-0000-0000-0000-00000000000a"), uuid.MustParse("00000000-0000-0000-0000-00000000000b")
	two := []queue.Task{queue.GradeEssay{AnswerID: a}.Task(queue.SourceScheduler), queue.GradeEssay{AnswerID: b}.Task(queue.SourceScheduler)}
	for _, tc := range []struct {
		name         string
		essays       fakeChats
		queueErr     error
		wantFound    int
		wantEnqueued int
		wantErr      bool
		wantIDs      []string
	}{
		{"nothing stuck", fakeChats{}, nil, 0, 0, false, nil},
		{"two stuck essays", fakeChats{due: two}, nil, 2, 2, false, []string{
			"grade_essay:00000000-0000-0000-0000-00000000000a", "grade_essay:00000000-0000-0000-0000-00000000000b"}},
		{"already queued is success", fakeChats{due: two}, queue.ErrAlreadyQueued, 2, 0, false, nil},
		{"queue down", fakeChats{due: two}, errors.New("redis down"), 2, 0, true, nil},
		{"database down", fakeChats{err: errors.New("db down")}, nil, 0, 0, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := &fakeQueue{err: tc.queueErr}
			var job Job
			for _, j := range Jobs(q, fakeEnds{}, fakeChats{}, tc.essays) {
				if j.Name == EssayGradingCheck {
					job = j
				}
			}
			found, enqueued, err := job.Find(context.Background(), tick)
			if found != tc.wantFound || enqueued != tc.wantEnqueued || (err != nil) != tc.wantErr {
				t.Fatalf("found %d, enqueued %d, err %v", found, enqueued, err)
			}
			var ids []string
			for _, task := range q.tasks {
				if task.Type != queue.TypeGradeEssay || task.Source != queue.SourceScheduler || task.Queue != queue.Critical {
					t.Errorf("task: %+v", task)
				}
				ids = append(ids, task.ID)
			}
			if tc.queueErr == nil && !reflect.DeepEqual(ids, tc.wantIDs) {
				t.Errorf("ids %v, want %v", ids, tc.wantIDs)
			}
		})
	}
}
