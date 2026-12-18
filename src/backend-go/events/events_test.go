package events

import (
	"context"
	"errors"
	"slices"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
)

// prdEvents is the PRD's event catalog (p.36–38), all 43 names.
var prdEvents = []string{
	"user_logged_in", "user_login_failed", "user_logged_out", "password_changed",
	"registration_submitted", "registration_approved", "registration_rejected", "user_created",
	"user_deactivated", "user_reactivated", "password_reset_by_admin",
	"class_created", "class_copied", "invitation_code_generated", "class_joined", "class_join_failed",
	"student_removed",
	"task_created", "task_updated", "task_deleted", "task_opened", "chat_started", "message_sent",
	"tutor_reply_completed", "tutor_reply_failed", "tutor_reply_stopped", "task_completed", "task_ended",
	"material_uploaded", "material_downloaded",
	"classification_queued", "classification_ready", "classification_failed", "classification_revised",
	"literacy_started", "literacy_submitted", "essay_graded", "essay_grading_failed", "essay_revised",
	"provider_added", "provider_tested", "settings_saved", "prompt_updated",
}

func TestCatalogMatchesPRD(t *testing.T) {
	var got []string
	for name := range Catalog {
		got = append(got, name)
	}
	want := slices.Clone(prdEvents)
	sort.Strings(got)
	sort.Strings(want)
	for _, c := range []struct {
		name string
		ok   bool
	}{
		{"the PRD lists 43 events", len(want) == 43},
		{"the catalog has exactly the PRD's events", slices.Equal(got, want)},
	} {
		t.Run(c.name, func(t *testing.T) {
			if !c.ok {
				t.Fatalf("catalog %v\nPRD     %v", got, want)
			}
		})
	}
}

// contentLike are names a property carrying text the user wrote would
// have. Such a property is allowed only as a code from a closed set.
var contentLike = []string{"content", "message", "answer", "password", "prompt", "text", "reason", "feedback",
	"name", "email", "title", "essay"}

func TestNoContentProperties(t *testing.T) {
	for event, props := range Catalog {
		for key, kind := range props {
			t.Run(event+"."+key, func(t *testing.T) {
				if !slices.Contains(contentLike, key) {
					return
				}
				if kind != KindString || len(Codes[event][key]) == 0 {
					t.Fatalf("%s.%s looks like content and has no closed set of codes", event, key)
				}
			})
		}
	}
	for event, props := range Codes {
		for key := range props {
			t.Run("codes "+event+"."+key, func(t *testing.T) {
				if Catalog[event][key] != KindString {
					t.Fatalf("codes for %s.%s, which is not a string property of the event", event, key)
				}
			})
		}
	}
}

func TestValidate(t *testing.T) {
	for _, c := range []struct {
		name string
		e    Event
		want error
	}{
		{"a catalog event", Event{Name: TaskCompleted, Properties: Props{"prompts": 3, "minutes_active": 7}}, nil},
		{"no properties", Event{Name: LiteracyStarted}, nil},
		{"a count after JSON", Event{Name: TaskCompleted, Properties: Props{"prompts": float64(3)}}, nil},
		{"a list after JSON", Event{Name: SettingsSaved, Properties: Props{"fields_changed": []any{"chat.model"}}}, nil},
		{"a closed code", Event{Name: UserLoginFailed, Properties: Props{"reason": LoginWrongPassword}}, nil},
		{"an unknown event", Event{Name: "page_viewed"}, ErrUnknownEvent},
		{"an unknown property", Event{Name: UserLoggedIn, Properties: Props{"email": "a@b.id"}}, ErrBadProperty},
		{"a wrong type", Event{Name: TaskCompleted, Properties: Props{"prompts": "three"}}, ErrBadProperty},
		{"a fractional count", Event{Name: TaskCompleted, Properties: Props{"prompts": 2.5}}, ErrBadProperty},
		{"free text in a coded property", Event{Name: UserLoginFailed, Properties: Props{"reason": "typed the wrong one"}}, ErrBadProperty},
		{"a list of non-strings", Event{Name: SettingsSaved, Properties: Props{"fields_changed": []any{1}}}, ErrBadProperty},
		{"a bucket outside the table", Event{Name: MessageSent, Properties: Props{"length_bucket": "long"}}, ErrBadProperty},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := Validate(c.e); !errors.Is(err, c.want) || (c.want == nil) != (err == nil) {
				t.Fatalf("Validate = %v, want %v", err, c.want)
			}
		})
	}
}

func TestBuckets(t *testing.T) {
	for _, c := range []struct {
		name string
		got  string
		want string
	}{
		{"empty message", LengthBucket(0), "1-49"},
		{"49 characters", LengthBucket(49), "1-49"},
		{"50 characters", LengthBucket(50), "50-199"},
		{"199 characters", LengthBucket(199), "50-199"},
		{"200 characters", LengthBucket(200), "200-999"},
		{"1000 characters", LengthBucket(1000), "1000+"},
		{"1 byte", SizeBucket(1), "<100KB"},
		{"100 KB", SizeBucket(100 << 10), "100KB-1MB"},
		{"just under 1 MB", SizeBucket(1<<20 - 1), "100KB-1MB"},
		{"1 MB", SizeBucket(1 << 20), "1-10MB"},
		{"10 MB", SizeBucket(10 << 20), "10MB+"},
		{"negative minutes", string(rune('0' + Minutes(-5))), "0"},
		{"119 seconds", string(rune('0' + Minutes(119))), "1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("got %q, want %q", c.got, c.want)
			}
		})
	}
}

type fakeQueue struct {
	mu    sync.Mutex
	tasks []queue.Task
	err   error
	hang  bool
}

func (f *fakeQueue) Enqueue(ctx context.Context, t queue.Task) error {
	if f.hang {
		<-ctx.Done()
		return ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tasks = append(f.tasks, t)
	return f.err
}

func TestQueueEmitter(t *testing.T) {
	user, sid, class := uuid.New(), uuid.New(), uuid.New()
	at := time.Date(2026, 12, 18, 10, 0, 0, 0, time.FixedZone("WIB", 7*3600))
	signedIn := WithActor(context.Background(), Actor{UserID: user, Role: "teacher", SessionID: &sid})
	for _, c := range []struct {
		name      string
		ctx       context.Context
		e         Event
		queueErr  error
		wantTasks int
		check     func(t *testing.T, e Event, task queue.Task)
	}{
		{name: "fills the envelope from the signed-in user", ctx: signedIn,
			e: Event{Name: ClassCreated, ClassID: &class, Properties: Props{"by_role": "teacher"}}, wantTasks: 1,
			check: func(t *testing.T, e Event, task queue.Task) {
				if e.EventID == uuid.Nil || !e.OccurredAt.Equal(at) || e.OccurredAt.Location() != time.UTC ||
					e.Source != SourceAPI || *e.UserID != user || e.Role != "teacher" || *e.SessionID != sid {
					t.Errorf("event = %+v", e)
				}
				if task.Type != queue.TypeAnalyticsEvent || task.Queue != queue.Low ||
					task.ID != "analytics_event:"+e.EventID.String() || task.Source != SourceAPI {
					t.Errorf("task = %+v", task)
				}
			}},
		{name: "an anonymous event has no actor", ctx: signedIn,
			e:         Event{Name: UserLoginFailed, Anonymous: true, Properties: Props{"reason": LoginUnknownEmail}},
			wantTasks: 1, check: func(t *testing.T, e Event, _ queue.Task) {
				if e.UserID != nil || e.Role != "" || e.SessionID != nil {
					t.Errorf("event = %+v", e)
				}
			}},
		{name: "an event about the signed-in user keeps their sign-in", ctx: signedIn,
			e: Event{Name: ClassificationQueued, UserID: &user, Role: "teacher",
				Properties: Props{"trigger": TriggerCompleteTask}}, wantTasks: 1,
			check: func(t *testing.T, e Event, _ queue.Task) {
				if e.SessionID == nil || *e.SessionID != sid {
					t.Errorf("session = %v", e.SessionID)
				}
			}},
		{name: "a context source wins", ctx: WithSource(context.Background(), SourceScheduler),
			e: Event{Name: TaskEnded, Properties: Props{"chats_locked": 2}}, wantTasks: 1,
			check: func(t *testing.T, e Event, task queue.Task) {
				if e.Source != SourceScheduler || task.Source != SourceScheduler {
					t.Errorf("source = %q / %q", e.Source, task.Source)
				}
			}},
		{name: "an event outside the catalog is not queued", ctx: signedIn,
			e: Event{Name: UserLoggedIn, Properties: Props{"password": "x"}}},
		{name: "a queue error is swallowed", ctx: signedIn, e: Event{Name: LiteracyStarted},
			queueErr: errors.New("redis down"), wantTasks: 1},
		{name: "an already queued event is fine", ctx: signedIn, e: Event{Name: LiteracyStarted},
			queueErr: queue.ErrAlreadyQueued, wantTasks: 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			q := &fakeQueue{err: c.queueErr}
			em := NewQueueEmitter(q, SourceAPI)
			em.now = func() time.Time { return at }
			em.run = func(f func()) { f() }
			em.Emit(c.ctx, c.e)
			if len(q.tasks) != c.wantTasks {
				t.Fatalf("tasks = %d, want %d", len(q.tasks), c.wantTasks)
			}
			if c.check != nil {
				task := q.tasks[0]
				c.check(t, task.Payload.(Event), task)
			}
		})
	}
}

func TestEmitNeverBlocks(t *testing.T) {
	for _, c := range []struct {
		name string
		q    queue.Enqueuer
	}{
		{"a hanging queue", &fakeQueue{hang: true}},
		{"a failing queue", &fakeQueue{err: errors.New("down")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel() // the request is gone; the event still goes
			start := time.Now()
			NewQueueEmitter(c.q, SourceAPI).Emit(ctx, Event{Name: LiteracyStarted})
			if d := time.Since(start); d > 50*time.Millisecond {
				t.Fatalf("Emit took %v", d)
			}
		})
	}
}

func TestHook(t *testing.T) {
	for _, c := range []struct {
		name string
		set  bool
		want int
	}{
		{"no emitter does nothing", false, 0},
		{"an emitter gets the event", true, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			var h Hook
			q := &fakeQueue{}
			if c.set {
				em := NewQueueEmitter(q, SourceWorker)
				em.run = func(f func()) { f() }
				h.SetEvents(em)
			}
			h.Emit(context.Background(), Event{Name: LiteracyStarted})
			if len(q.tasks) != c.want {
				t.Fatalf("tasks = %d, want %d", len(q.tasks), c.want)
			}
		})
	}
}
