package service

import (
	"context"
	"errors"
	"io"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/agent"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

// memHistory is the chat_histories table in memory.
type memHistory struct {
	repository.ChatHistoryRepository
	mu   sync.Mutex
	rows []*model.ChatHistory
}

func (m *memHistory) LastMessageIndex(_ context.Context, sid uuid.UUID) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	last := 0
	for _, r := range m.rows {
		if r.SessionID == sid && *r.MessageIndex > last {
			last = *r.MessageIndex
		}
	}
	return last, nil
}

func (m *memHistory) Create(_ context.Context, r *model.ChatHistory) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *r
	m.rows = append(m.rows, &cp)
	return nil
}

func (m *memHistory) find(id uuid.UUID) *model.ChatHistory {
	for _, r := range m.rows {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func (m *memHistory) Update(_ context.Context, id uuid.UUID, f map[string]any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.find(id)
	if v, ok := f["content"].(string); ok {
		r.Content = v
	}
	if v, ok := f["status"].(model.MessageStatus); ok {
		r.Status = v
	}
	if v, ok := f["sources"].(model.Sources); ok {
		r.Sources = v
	}
	if v, ok := f["output_tokens"].(int); ok {
		r.OutputTokens = v
	}
	return nil
}

func (m *memHistory) AppendContent(_ context.Context, id uuid.UUID, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.find(id).Content += text
	return nil
}

func (m *memHistory) list(sid uuid.UUID, keep func(*model.ChatHistory) bool) []model.ChatHistory {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []model.ChatHistory
	for _, r := range m.rows {
		if r.SessionID == sid && keep(r) {
			out = append(out, *r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return *out[i].MessageIndex < *out[j].MessageIndex })
	return out
}

func (m *memHistory) ListForContext(_ context.Context, sid uuid.UUID) ([]model.ChatHistory, error) {
	return m.list(sid, func(r *model.ChatHistory) bool { return r.Status != model.MessageAborted }), nil
}

func (m *memHistory) ListMessages(_ context.Context, sid uuid.UUID) ([]model.ChatHistory, error) {
	return m.list(sid, func(*model.ChatHistory) bool { return true }), nil
}

func (m *memHistory) LastMessage(ctx context.Context, sid uuid.UUID) (*model.ChatHistory, error) {
	all, _ := m.ListMessages(ctx, sid)
	if len(all) == 0 {
		return nil, nil
	}
	return &all[len(all)-1], nil
}

// add stores a message directly, as an earlier turn.
func (m *memHistory) add(sid uuid.UUID, role model.MessageRole, status model.MessageStatus, content string) {
	idx, _ := m.LastMessageIndex(context.Background(), sid)
	idx++
	m.rows = append(m.rows, &model.ChatHistory{ID: uuid.New(), SessionID: sid, Role: role, Status: status,
		Content: content, MessageIndex: &idx})
}

// scriptStream plays tokens, waiting waits[i] before token i, then ends;
// fail replaces the end with an error.
type scriptStream struct {
	tokens []string
	waits  []time.Duration
	fail   error
	i      int
	closed chan struct{}
	once   sync.Once
}

func (s *scriptStream) Recv() (llm.Event, error) {
	if s.i < len(s.tokens) {
		var wait time.Duration
		if s.i < len(s.waits) {
			wait = s.waits[s.i]
		}
		select {
		case <-time.After(wait):
		case <-s.closed:
			return llm.Event{}, context.Canceled
		}
		s.i++
		return llm.Event{Type: "token", Content: s.tokens[s.i-1]}, nil
	}
	if s.fail != nil {
		return llm.Event{}, s.fail
	}
	return llm.Event{}, io.EOF
}

func (s *scriptStream) Close() error {
	s.once.Do(func() { close(s.closed) })
	return nil
}

// scriptProvider answers every stream with the same script and records
// the messages it was sent.
type scriptProvider struct {
	tokens   []string
	waits    []time.Duration
	openWait time.Duration
	fail     error
	openErr  error
	got      [][]llm.Message
}

func (p *scriptProvider) Generate(context.Context, []llm.Message, llm.Params) (*llm.Response, error) {
	return nil, errors.New("not used")
}

func (p *scriptProvider) OpenStream(ctx context.Context, msgs []llm.Message, _ llm.Params) (llm.Stream, error) {
	p.got = append(p.got, msgs)
	if p.openWait > 0 {
		select {
		case <-time.After(p.openWait):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if p.openErr != nil {
		return nil, p.openErr
	}
	return &scriptStream{tokens: p.tokens, waits: p.waits, fail: p.fail, closed: make(chan struct{})}, nil
}

type turnWorld struct {
	*chatWorld
	conv    *ConversationService
	history *memHistory
	prov    *scriptProvider
	chat    *model.ChatSession
}

func newTurnWorld(t *testing.T, prov *scriptProvider) *turnWorld {
	t.Helper()
	w := newChatWorld()
	reg := agent.NewRegistry(llm.NewServiceWithProvider(false, nil, prov))
	h := &memHistory{}
	conv := NewConversationService(w.sessionSvc, h, reg, nil, nil)
	conv.timeout = 50 * time.Millisecond
	chat := w.chats.add(w.student.ID, w.task("Forces", "").ID, false, nil)
	return &turnWorld{chatWorld: w, conv: conv, history: h, prov: prov, chat: chat}
}

// run streams a reply and returns what reached the client.
func run(s *SessionStream) (string, error) {
	var got strings.Builder
	err := s.Run(context.Background(), func(t string) error {
		got.WriteString(t)
		return nil
	})
	return got.String(), err
}

func (w *turnWorld) roles() string {
	var out []string
	for _, r := range w.history.list(w.chat.ID, func(*model.ChatHistory) bool { return true }) {
		out = append(out, strings.ToLower(string(r.Role))+":"+strings.ToLower(string(r.Status)))
	}
	return strings.Join(out, " ")
}

// A send stores the message and the reply; tokens keep their spaces and
// newlines; the provider gets only the tutor's own system prompt, first
// (Go rule 4, D-031 Q-5).
func TestSendStoresMessageAndReply(t *testing.T) {
	cases := []struct {
		name   string
		tokens []string
	}{
		{"words with spaces", []string{"Hello", " there", ", student."}},
		{"markdown with newlines", []string{"- one\n", "- two\n\n", "```go\nx := 1\n```", "\n$$F = ma$$"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newTurnWorld(t, &scriptProvider{tokens: c.tokens})
			s, err := w.conv.StartSessionStream(context.Background(), w.student, w.chat.ID, "Why does it fall?", nil)
			if err != nil {
				t.Fatal(err)
			}
			got, err := run(s)
			want := strings.Join(c.tokens, "")
			if err != nil || got != want {
				t.Fatalf("streamed %q, %v; want %q", got, err, want)
			}
			if r := w.roles(); r != "user:completed assistant:completed" {
				t.Fatalf("rows %s", r)
			}
			msgs := w.prov.got[0]
			systems := 0
			for _, m := range msgs {
				if m.Role == "system" {
					systems++
				}
			}
			if msgs[0].Role != "system" || systems != 1 || msgs[len(msgs)-1].Content != "Why does it fall?" {
				t.Fatalf("provider got %+v", msgs)
			}
		})
	}
}

// Retry asks again for the stored message (PRD p.25, D-031 Q-3): allowed
// after a failed or stopped reply or a message with no reply, refused
// after a finished reply or while one is streaming; the student's message
// is never stored twice.
func TestRetry(t *testing.T) {
	cases := []struct {
		name  string
		setup func(h *memHistory, sid uuid.UUID)
		ok    bool
		msg   string
		rows  string
	}{
		{"after a failed reply", func(h *memHistory, sid uuid.UUID) {
			h.add(sid, model.MessageRoleUser, model.MessageCompleted, "Q")
			h.add(sid, model.MessageRoleAssistant, model.MessageAborted, "")
		}, true, "", "user:completed assistant:aborted assistant:completed"},
		{"after a stopped reply", func(h *memHistory, sid uuid.UUID) {
			h.add(sid, model.MessageRoleUser, model.MessageCompleted, "Q")
			h.add(sid, model.MessageRoleAssistant, model.MessageAborted, "Half an ans")
		}, true, "", "user:completed assistant:aborted assistant:completed"},
		{"message with no reply", func(h *memHistory, sid uuid.UUID) {
			h.add(sid, model.MessageRoleUser, model.MessageCompleted, "Q")
		}, true, "", "user:completed assistant:completed"},
		{"after a finished reply", func(h *memHistory, sid uuid.UUID) {
			h.add(sid, model.MessageRoleUser, model.MessageCompleted, "Q")
			h.add(sid, model.MessageRoleAssistant, model.MessageCompleted, "A")
		}, false, msgNothingToRetry, "user:completed assistant:completed"},
		{"while a reply streams", func(h *memHistory, sid uuid.UUID) {
			h.add(sid, model.MessageRoleUser, model.MessageCompleted, "Q")
			h.add(sid, model.MessageRoleAssistant, model.MessageStreaming, "A")
		}, false, msgStillReplying, "user:completed assistant:streaming"},
		{"empty chat", func(*memHistory, uuid.UUID) {}, false, msgNothingToRetry, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newTurnWorld(t, &scriptProvider{tokens: []string{"Try", " again"}})
			c.setup(w.history, w.chat.ID)
			s, err := w.conv.RetrySessionStream(context.Background(), w.student, w.chat.ID)
			if c.ok {
				if err != nil {
					t.Fatal(err)
				}
				if got, err := run(s); err != nil || got != "Try again" {
					t.Fatalf("streamed %q, %v", got, err)
				}
				// The failed reply is not in what the tutor was sent.
				for _, m := range w.prov.got[0] {
					if m.Role == "assistant" {
						t.Fatalf("context has a reply: %+v", w.prov.got[0])
					}
				}
			} else {
				ce, ok := IsConflictError(err)
				if !ok || ce.Msg != c.msg {
					t.Fatalf("got %v, want conflict %q", err, c.msg)
				}
			}
			if r := w.roles(); r != c.rows {
				t.Fatalf("rows %q, want %q", r, c.rows)
			}
		})
	}
}

// Retry checks the chat still takes messages, like a send.
func TestRetryChecksAccess(t *testing.T) {
	for _, c := range []struct {
		name  string
		as    func(w *turnWorld) *model.User
		check func(error) bool
	}{
		{"another student", func(w *turnWorld) *model.User { return w.other }, isPermission},
		{"a student who was removed", func(w *turnWorld) *model.User { w.enrollments.rows = nil; return w.student },
			func(err error) bool { return isPermissionMsg(err, "You are not enrolled in this class.") }},
		{"the student", func(w *turnWorld) *model.User { return w.student }, noErr},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newTurnWorld(t, &scriptProvider{tokens: []string{"x"}})
			w.history.add(w.chat.ID, model.MessageRoleUser, model.MessageCompleted, "Q")
			if _, err := w.conv.RetrySessionStream(context.Background(), c.as(w), w.chat.ID); !c.check(err) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

// PRD p.34: a provider that does not start a reply within the timeout, or
// stalls in the middle of one, fails the reply; the student's message is
// kept and the reply is left out of later context (aborted).
func TestReplyTimeout(t *testing.T) {
	cases := []struct {
		name     string
		prov     *scriptProvider
		openErr  bool
		streamed string
	}{
		{"provider does not accept in time", &scriptProvider{openWait: time.Second, tokens: []string{"late"}}, true, ""},
		{"first token too late", &scriptProvider{waits: []time.Duration{time.Second}, tokens: []string{"late"}}, false, ""},
		{"stalls mid-reply", &scriptProvider{waits: []time.Duration{0, time.Second}, tokens: []string{"Hello", " world"}}, false, "Hello"},
		{"provider error mid-reply", &scriptProvider{tokens: []string{"Hel"}, fail: errors.New("boom")}, false, "Hel"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newTurnWorld(t, c.prov)
			s, err := w.conv.StartSessionStream(context.Background(), w.student, w.chat.ID, "Q", nil)
			if c.openErr {
				if !errors.Is(err, ErrTutorTimeout) {
					t.Fatalf("open: %v", err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				got, err := run(s)
				if err == nil || got != c.streamed {
					t.Fatalf("streamed %q, err %v", got, err)
				}
			}
			if r := w.roles(); r != "user:completed assistant:aborted" {
				t.Fatalf("rows %s", r)
			}
		})
	}
}

// SS-3: the history is every message, in order, past the old cap of 50;
// a reply that failed before saying anything is left out.
func TestHistoryReturnsAll(t *testing.T) {
	cases := []struct {
		name  string
		turns int
		want  int
	}{
		{"short chat", 3, 6},
		{"long chat", 40, 80},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newTurnWorld(t, &scriptProvider{})
			for i := 0; i < c.turns; i++ {
				w.history.add(w.chat.ID, model.MessageRoleUser, model.MessageCompleted, "Q")
				w.history.add(w.chat.ID, model.MessageRoleAssistant, model.MessageCompleted, "A")
			}
			w.history.add(w.chat.ID, model.MessageRoleUser, model.MessageCompleted, "last")
			w.history.add(w.chat.ID, model.MessageRoleAssistant, model.MessageAborted, "")
			got, err := w.conv.History(context.Background(), w.chat.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != c.want+1 || got[len(got)-1].Content != "last" || got[0].Content != "Q" {
				t.Fatalf("%d messages, last %q", len(got), got[len(got)-1].Content)
			}
		})
	}
}
