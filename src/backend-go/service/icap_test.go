package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

// fakeICAPRepo keeps one chat's ICAP record in memory.
type fakeICAPRepo struct {
	src       *repository.ICAPSource
	reruns    int
	queuedAt  *time.Time
	stuck     []uuid.UUID
	failed    []uuid.UUID
	stuckArgs []any
	err       error
}

func (f *fakeICAPRepo) Source(context.Context, uuid.UUID) (*repository.ICAPSource, error) {
	if f.err != nil || f.src == nil {
		return nil, f.err
	}
	c := *f.src
	return &c, nil
}

func (f *fakeICAPRepo) MarkQueued(_ context.Context, _ uuid.UUID, at time.Time) error {
	f.queuedAt = &at
	return f.err
}

func (f *fakeICAPRepo) StartRerun(context.Context, uuid.UUID) error {
	f.reruns++
	return nil
}

func (f *fakeICAPRepo) SaveResult(_ context.Context, _ uuid.UUID, r repository.ICAPResult) error {
	c := &f.src.Chat
	c.AIStatus, c.AILevel, c.AIReason, c.AIModel = model.ICAPReady, &r.Level, &r.Reason, &r.Model
	c.AIPromptVersion, c.AISourceHash, c.AIAt, c.AIError = &r.PromptVersion, &r.SourceHash, &r.At, nil
	return nil
}

// SaveFailure fails on an ended context, as the database does.
func (f *fakeICAPRepo) SaveFailure(ctx context.Context, _ uuid.UUID, code string, at time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c := &f.src.Chat
	c.AIStatus, c.AIError, c.AIFailedAt = model.ICAPFailed, &code, &at
	return nil
}

func (f *fakeICAPRepo) SavePendingError(_ context.Context, _ uuid.UUID, code string) error {
	c := &f.src.Chat
	c.AIStatus, c.AIError = model.ICAPPending, &code
	return nil
}

func (f *fakeICAPRepo) Stuck(_ context.Context, pending, failed time.Time, max int) ([]uuid.UUID, error) {
	f.stuckArgs = []any{pending, failed, max}
	return f.stuck, f.err
}

func (f *fakeICAPRepo) ResetFailed(context.Context) ([]uuid.UUID, error) { return f.failed, f.err }
func (f *fakeICAPRepo) CountFailed(context.Context) (int64, error) {
	return int64(len(f.failed)), f.err
}

// fakeModel answers every call with the next reply.
type fakeModel struct {
	replies []string
	err     error
	calls   [][]llm.Message
	target  llm.Target
}

func (m *fakeModel) call(_ context.Context, t llm.Target, msgs []llm.Message) (string, error) {
	m.calls = append(m.calls, msgs)
	m.target = t
	if m.err != nil {
		return "", m.err
	}
	r := m.replies[0]
	if len(m.replies) > 1 {
		m.replies = m.replies[1:]
	}
	return r, nil
}

func icapTargets(err error) JobTargets {
	return func(_ context.Context, kind string) (llm.Target, string, int, error) {
		if kind != model.PromptICAP {
			panic("kind " + kind)
		}
		return llm.Target{Type: "openrouter", Model: "free/model"}, "ICAP prompt", 4, err
	}
}

func icapSource(status model.ICAPStatus, completed bool) *repository.ICAPSource {
	desc := "<p>Explain <strong>photosynthesis</strong>.</p>"
	at := clock.Add(-time.Hour)
	chat := model.ChatSession{ID: uuid.New(), AIStatus: status}
	if completed {
		chat.CompletedAt = &clock
	}
	return &repository.ICAPSource{
		Chat: chat,
		Task: model.Task{ID: uuid.New(), Title: "Photosynthesis", Description: &desc},
		Messages: []model.ChatHistory{
			{Role: model.MessageRoleUser, Content: "Why do leaves need light?", CreatedAt: at},
			{Role: model.MessageRoleAssistant, Content: "What do you think light gives the plant?", CreatedAt: at.Add(time.Minute)},
			{Role: model.MessageRoleUser, Content: "Energy, like a battery, to make sugar.", CreatedAt: at.Add(2 * time.Minute)},
		},
	}
}

const validReply = `{"level": "Constructive", "reason": "The student explained light as energy in their own words."}`

func level(l model.ICAPLevel) *model.ICAPLevel { return &l }

// PRD I-1, I-2, JOB, REC: the classify_chat job.
func TestClassifyChat(t *testing.T) {
	for _, tc := range []struct {
		name      string
		src       func() *repository.ICAPSource
		replies   []string
		modelErr  error
		targetErr error
		lastTry   bool
		wantErr   error // errors.Is; nil = success
		wantCalls int
		wantState model.ICAPStatus
		wantLevel model.ICAPLevel
		wantCode  string
		reruns    int
		check     func(t *testing.T, c *model.ChatSession, m *fakeModel)
	}{
		{name: "valid output is Ready with model, prompt version and hash", src: func() *repository.ICAPSource { return icapSource(model.ICAPPending, true) },
			replies: []string{validReply}, wantCalls: 1, wantState: model.ICAPReady, wantLevel: model.ICAPConstructive,
			check: func(t *testing.T, c *model.ChatSession, m *fakeModel) {
				if *c.AIModel != "free/model" || *c.AIPromptVersion != 4 || c.AISourceHash == nil || len(*c.AISourceHash) != 64 {
					t.Errorf("record %v %v %v", *c.AIModel, *c.AIPromptVersion, c.AISourceHash)
				}
				if m.calls[0][0].Role != "system" || m.calls[0][0].Content != "ICAP prompt" {
					t.Errorf("system message %+v", m.calls[0][0])
				}
				user := m.calls[0][1].Content
				for _, want := range []string{"Task title: Photosynthesis", "Explain photosynthesis.",
					"[2026-12-07 15:00] Student: Why do leaves need light?", "Tutor: What do you think", "Transcript:\n"} {
					if !strings.Contains(user, want) {
						t.Errorf("user message lacks %q:\n%s", want, user)
					}
				}
			}},
		{name: "fenced JSON, lower-case level, text around it", src: func() *repository.ICAPSource { return icapSource(model.ICAPPending, true) },
			replies:   []string{"Here you go:\n```json\n{\"level\": \"interactive\", \"reason\": \"Challenged the tutor.\"}\n```"},
			wantCalls: 1, wantState: model.ICAPReady, wantLevel: model.ICAPInteractive},
		{name: "unknown level is retried", src: func() *repository.ICAPSource { return icapSource(model.ICAPPending, true) },
			replies: []string{`{"level": "Curious", "reason": "x"}`}, wantErr: ErrInvalidOutput, wantCalls: 1, wantState: model.ICAPPending},
		{name: "no reason is retried", src: func() *repository.ICAPSource { return icapSource(model.ICAPPending, true) },
			replies: []string{`{"level": "Active", "reason": "  "}`}, wantErr: ErrInvalidOutput, wantCalls: 1, wantState: model.ICAPPending},
		{name: "not JSON on the last try is Failed", src: func() *repository.ICAPSource { return icapSource(model.ICAPPending, true) },
			replies: []string{"Constructive."}, lastTry: true, wantCalls: 1, wantState: model.ICAPFailed, wantCode: model.ICAPErrInvalidOutput},
		{name: "provider error is retried", src: func() *repository.ICAPSource { return icapSource(model.ICAPPending, true) },
			modelErr: errors.New("502"), wantErr: errAny, wantCalls: 1, wantState: model.ICAPPending},
		{name: "provider error on the last try is Failed", src: func() *repository.ICAPSource { return icapSource(model.ICAPPending, true) },
			modelErr: errors.New("502"), lastTry: true, wantCalls: 1, wantState: model.ICAPFailed, wantCode: model.ICAPErrProvider},
		{name: "no ICAP model stays Pending without a call or retry", src: func() *repository.ICAPSource { return icapSource(model.ICAPPending, true) },
			targetErr: &llm.ConfigError{Msg: "No model is set for the icap job in Admin Settings."},
			wantState: model.ICAPPending, wantCode: model.ICAPErrNoModel},
		{name: "a chat reopened by an extension is skipped", src: func() *repository.ICAPSource { return icapSource(model.ICAPPending, false) },
			wantState: model.ICAPPending},
		{name: "unchanged chat is not classified again", src: func() *repository.ICAPSource {
			s := icapSource(model.ICAPReady, true)
			lines, _ := transcriptLines(s.Messages, nil)
			h := transcriptHash(lines)
			s.Chat.AISourceHash, s.Chat.AILevel = &h, level(model.ICAPActive)
			return s
		}, wantState: model.ICAPReady, wantLevel: model.ICAPActive},
		{name: "changed chat replaces the AI level and keeps the revision", src: func() *repository.ICAPSource {
			s := icapSource(model.ICAPReady, true)
			old := "0000"
			reason := "The teacher saw more than the AI did."
			s.Chat.AISourceHash, s.Chat.AILevel = &old, level(model.ICAPPassive)
			s.Chat.TeacherLevel, s.Chat.TeacherReason = level(model.ICAPInteractive), &reason
			return s
		}, replies: []string{validReply}, wantCalls: 1, wantState: model.ICAPReady, wantLevel: model.ICAPConstructive,
			check: func(t *testing.T, c *model.ChatSession, _ *fakeModel) {
				if c.TeacherLevel == nil || *c.TeacherLevel != model.ICAPInteractive || c.Classifier() != "Teacher" {
					t.Errorf("revision lost: %v %s", c.TeacherLevel, c.Classifier())
				}
			}},
		{name: "a Failed chat run again counts the re-run", src: func() *repository.ICAPSource { return icapSource(model.ICAPFailed, true) },
			replies: []string{validReply}, wantCalls: 1, wantState: model.ICAPReady, wantLevel: model.ICAPConstructive, reruns: 1},
		{name: "a deleted chat is done", src: func() *repository.ICAPSource { return nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeICAPRepo{src: tc.src()}
			m := &fakeModel{replies: tc.replies, err: tc.modelErr}
			svc := NewICAPService(repo, icapTargets(tc.targetErr), m.call)
			svc.now = func() time.Time { return clock }
			err := svc.Classify(context.Background(), uuid.New(), tc.lastTry)
			switch {
			case tc.wantErr == nil && err != nil, tc.wantErr != nil && err == nil,
				tc.wantErr != nil && tc.wantErr != errAny && !errors.Is(err, tc.wantErr):
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if len(m.calls) != tc.wantCalls || repo.reruns != tc.reruns {
				t.Fatalf("calls = %d, reruns = %d", len(m.calls), repo.reruns)
			}
			if repo.src == nil {
				return
			}
			c := &repo.src.Chat
			if c.AIStatus != tc.wantState {
				t.Errorf("status %q, want %q", c.AIStatus, tc.wantState)
			}
			if got := deref(c.AILevel); got != tc.wantLevel {
				t.Errorf("level %q, want %q", got, tc.wantLevel)
			}
			if got := deref(c.AIError); got != tc.wantCode {
				t.Errorf("error code %q, want %q", got, tc.wantCode)
			}
			if tc.check != nil {
				tc.check(t, c, m)
			}
		})
	}
}

// D-028 Q-3: ai_requeues counts how often a Failed chat was queued again,
// not the attempts of each job.
func TestICAPRequeueCount(t *testing.T) {
	const attempts = queue.ClassifyChatRetries + 1
	for _, tc := range []struct {
		name string
		jobs int // jobs run one after another, every attempt failing
		want int
	}{
		{"the first job is no re-queue", 1, 0},
		{"one re-queue counts once", 2, 1},
		{"three re-queues reach the limit", 1 + ICAPMaxRequeues, ICAPMaxRequeues},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeICAPRepo{src: icapSource(model.ICAPPending, true)}
			svc := NewICAPService(repo, icapTargets(nil), (&fakeModel{err: errors.New("502")}).call)
			for range tc.jobs {
				for n := 1; n <= attempts; n++ {
					svc.attempt = func(context.Context) int { return n }
					if err := svc.Classify(context.Background(), uuid.New(), n == attempts); (err == nil) != (n == attempts) {
						t.Fatalf("attempt %d: err = %v", n, err)
					}
				}
			}
			if repo.reruns != tc.want || repo.src.Chat.AIStatus != model.ICAPFailed {
				t.Errorf("re-queues = %d (%s), want %d", repo.reruns, repo.src.Chat.AIStatus, tc.want)
			}
		})
	}
}

// errAny matches any error in a table.
var errAny = errors.New("any error")

func deref[T ~string](p *T) T {
	if p == nil {
		return ""
	}
	return *p
}

// PRD p.35, D-028 Q-4: a long chat goes in chunks at message boundaries,
// and the chunks' levels are combined by student prompts.
func TestICAPChunks(t *testing.T) {
	for _, tc := range []struct {
		name        string
		lines       []string
		students    []bool
		max         int
		wantText    []string
		wantPrompts []int
	}{
		{"fits in one", []string{"aa", "bb"}, []bool{true, false}, 10, []string{"aa\nbb"}, []int{1}},
		{"split at a message", []string{"aaaa", "bbbb", "cc"}, []bool{true, false, true}, 10, []string{"aaaa\nbbbb", "cc"}, []int{1, 1}},
		{"one message longer than a chunk", []string{"aaaaaaaaaaaa", "b"}, []bool{true, true}, 5, []string{"aaaaaaaaaaaa", "b"}, []int{1, 1}},
		{"no messages", nil, nil, 10, []string{""}, []int{0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := chunkTranscript(tc.lines, tc.students, tc.max)
			var text []string
			var prompts []int
			for _, c := range got {
				text, prompts = append(text, c.text), append(prompts, c.prompts)
			}
			if !reflect.DeepEqual(text, tc.wantText) || !reflect.DeepEqual(prompts, tc.wantPrompts) {
				t.Errorf("got %q %v, want %q %v", text, prompts, tc.wantText, tc.wantPrompts)
			}
		})
	}

	for _, tc := range []struct {
		name       string
		results    []chunkResult
		wantLevel  model.ICAPLevel
		wantReason string
	}{
		{"one chunk", []chunkResult{{model.ICAPActive, "a", 3}}, model.ICAPActive, "a"},
		{"most prompts wins", []chunkResult{{model.ICAPInteractive, "i", 2}, {model.ICAPPassive, "p1", 2}, {model.ICAPPassive, "p2", 3}},
			model.ICAPPassive, "p2"},
		{"a tie goes to the higher level", []chunkResult{{model.ICAPActive, "a", 4}, {model.ICAPConstructive, "c", 4}},
			model.ICAPConstructive, "c"},
		{"no prompts keeps the first chunk", []chunkResult{{model.ICAPPassive, "p", 0}}, model.ICAPPassive, "p"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, r := combineChunks(tc.results)
			if l != tc.wantLevel || r != tc.wantReason {
				t.Errorf("got %s %q, want %s %q", l, r, tc.wantLevel, tc.wantReason)
			}
		})
	}
}

// A long chat is classified in as many calls as it has chunks, each told
// which part it is; the level with the most prompts wins.
func TestClassifyLongChat(t *testing.T) {
	long := strings.Repeat("word ", ICAPChunkChars/5)
	passive, active := `{"level":"Passive","reason":"p"}`, `{"level":"Active","reason":"a"}`
	for _, c := range []struct {
		name     string
		messages []string
		replies  []string
		lastCall string // what the last call says of its part
		want     model.ICAPLevel
	}{
		{"short", []string{"short one"}, []string{passive}, "", model.ICAPPassive},
		{"two parts, more prompts in the second", []string{long, "short one", "short two"}, []string{passive, active}, "part 2 of 2", model.ICAPActive},
		{"two parts, more prompts in the first", []string{"short one", "short two", long}, []string{passive, active}, "part 2 of 2", model.ICAPPassive},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := icapSource(model.ICAPPending, true)
			src.Messages = nil
			for _, text := range c.messages {
				src.Messages = append(src.Messages, model.ChatHistory{Role: model.MessageRoleUser, Content: text, CreatedAt: clock})
			}
			repo := &fakeICAPRepo{src: src}
			m := &fakeModel{replies: c.replies}
			if err := NewICAPService(repo, icapTargets(nil), m.call).Classify(context.Background(), uuid.New(), false); err != nil {
				t.Fatal(err)
			}
			if len(m.calls) != len(c.replies) || !strings.Contains(m.calls[len(m.calls)-1][1].Content, c.lastCall) {
				t.Fatalf("calls %d", len(m.calls))
			}
			if got := *repo.src.Chat.AILevel; got != c.want {
				t.Errorf("level %s, want %s", got, c.want)
			}
		})
	}
}

type recordingQueue struct {
	tasks []queue.Task
	err   error
}

func (q *recordingQueue) Enqueue(_ context.Context, t queue.Task) error {
	q.tasks = append(q.tasks, t)
	return q.err
}

// I-1, E-6: a chat is queued with an ID from its chat ID; the sweep and the
// settings re-run (D-028 Q-3).
func TestICAPQueue(t *testing.T) {
	chat := uuid.MustParse("00000000-0000-0000-0000-0000000000c1")
	for _, tc := range []struct {
		name     string
		queueErr error
		wantErr  bool
	}{
		{"queued", nil, false},
		{"already queued is success", queue.ErrAlreadyQueued, false},
		{"queue down", errors.New("redis down"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, q := &fakeICAPRepo{}, &recordingQueue{err: tc.queueErr}
			iq := NewICAPQueue(repo, q, queue.SourceAPI)
			iq.now = func() time.Time { return clock }
			err := iq.QueueChat(context.Background(), chat)
			if (err != nil) != tc.wantErr || repo.queuedAt == nil || !repo.queuedAt.Equal(clock) {
				t.Fatalf("err %v, queued at %v", err, repo.queuedAt)
			}
			want := queue.Task{Type: queue.TypeClassifyChat, ID: "classify_chat:" + chat.String(),
				Payload: queue.ClassifyChat{ChatID: chat}, Queue: queue.Critical, Source: queue.SourceAPI}
			if !reflect.DeepEqual(q.tasks, []queue.Task{want}) {
				t.Errorf("tasks %+v", q.tasks)
			}
		})
	}

	t.Run("due: pending and failed over an hour, under the limit", func(t *testing.T) {
		repo := &fakeICAPRepo{stuck: []uuid.UUID{chat}}
		tasks, err := NewICAPQueue(repo, &recordingQueue{}, queue.SourceScheduler).Due(context.Background(), clock)
		hour := clock.Add(-time.Hour)
		if err != nil || len(tasks) != 1 || tasks[0].Source != queue.SourceScheduler ||
			!reflect.DeepEqual(repo.stuckArgs, []any{hour, hour, ICAPMaxRequeues}) {
			t.Fatalf("tasks %+v, args %v, err %v", tasks, repo.stuckArgs, err)
		}
	})
	t.Run("settings change queues every failed chat", func(t *testing.T) {
		repo, q := &fakeICAPRepo{failed: []uuid.UUID{chat, uuid.New()}}, &recordingQueue{}
		n, err := NewICAPQueue(repo, q, queue.SourceAPI).RequeueFailed(context.Background())
		if err != nil || n != 2 || len(q.tasks) != 2 {
			t.Fatalf("n %d, tasks %d, err %v", n, len(q.tasks), err)
		}
	})
}

// The output schema (PRD p.28) and what counts as invalid output.
func TestParseICAPReply(t *testing.T) {
	long := strings.Repeat("r", ICAPReasonMax+50)
	for _, tc := range []struct {
		name       string
		reply      string
		wantLevel  model.ICAPLevel
		wantReason int // characters; 0 = invalid
	}{
		{"plain", `{"level":"Passive","reason":"Only said ok."}`, model.ICAPPassive, 13},
		{"upper case", `{"level":"ACTIVE","reason":"Asked for the answer."}`, model.ICAPActive, 21},
		{"long reason is cut", `{"level":"Active","reason":"` + long + `"}`, model.ICAPActive, ICAPReasonMax},
		{"missing level", `{"reason":"x"}`, "", 0},
		{"two objects", `{"level":"Active","reason":"x"} {"level":"Passive","reason":"y"}`, "", 0},
		{"empty", ``, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, r, err := parseICAPReply(tc.reply)
			if tc.wantReason == 0 {
				if !errors.Is(err, ErrInvalidOutput) {
					t.Fatalf("err = %v, want invalid output", err)
				}
				return
			}
			if err != nil || l != tc.wantLevel || len([]rune(r)) != tc.wantReason {
				t.Errorf("got %s %d %v", l, len([]rune(r)), err)
			}
		})
	}
}
