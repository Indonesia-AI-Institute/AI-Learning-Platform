package agent

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

// Every agent's prompt file is in the binary and names a prompt.
func TestRegistry(t *testing.T) {
	reg := NewRegistry(svc(&recorder{reply: "ok"}))
	for _, c := range []struct {
		id, err string
		tools   bool
	}{
		{"direct_tutor", "", true},
		{"socratic_tutor", "", false},
		{"nobody", "Invalid agent_id: nobody", false},
	} {
		t.Run(c.id, func(t *testing.T) {
			a, err := reg.Get(c.id)
			if (err == nil) != (c.err == "") || err != nil && err.Error() != c.err {
				t.Fatalf("Get = %v, want %q", err, c.err)
			}
			if _, tools := a.(ToolUser); tools != c.tools {
				t.Fatalf("takes tools: %v, want %v", tools, c.tools)
			}
		})
	}
}

func TestLoadConfig(t *testing.T) {
	files := fstest.MapFS{"prompts/good.yaml": {Data: []byte("system_prompt: Hi\n")}, "prompts/bad.yaml": {Data: []byte("a: [")}}
	for _, c := range []struct {
		name   string
		panics bool
	}{{"good", false}, {"bad", true}, {"missing", true}} {
		t.Run(c.name, func(t *testing.T) {
			defer func() {
				if p := recover(); (p != nil) != c.panics {
					t.Fatalf("panic %v, want %v", p, c.panics)
				}
			}()
			if cfg := loadConfig(files, c.name); cfg.SystemPrompt != "Hi" {
				t.Fatalf("config %+v", cfg)
			}
		})
	}
}

var errModel = errors.New("model failure")

// failing answers with an error, or with no text.
type failing struct {
	recorder
	err error
}

func (f *failing) Generate(ctx context.Context, m []llm.Message, p llm.Params) (*llm.Response, error) {
	_, _ = f.recorder.Generate(ctx, m, p)
	if f.err != nil {
		return nil, f.err
	}
	return &llm.Response{}, nil
}

// What each agent sends: its own prompt first, then the conversation.
func TestAgentCalls(t *testing.T) {
	user, asst := llm.Message{Role: "user", Content: "q"}, llm.Message{Role: "assistant", Content: "a"}
	first := []llm.Message{user}
	later := []llm.Message{user, asst, user}
	tools := []llm.Tool{{Name: "web_search"}}
	direct := func(s *llm.Service) Agent { return NewDirectTutor(s) }
	socratic := func(s *llm.Service) Agent { return NewSocraticTutor(s) }
	generate := func(ctx context.Context, a Agent, m []llm.Message) error { _, err := a.Generate(ctx, m); return err }
	stream := func(ctx context.Context, a Agent, m []llm.Message) error { _, err := a.OpenStream(ctx, m); return err }
	for _, c := range []struct {
		name  string
		agent func(*llm.Service) Agent
		call  func(context.Context, Agent, []llm.Message) error
		msgs  []llm.Message
		model error // what the model answers
		calls int
		tools int // offered in the last call
	}{
		{"direct reply", direct, generate, first, nil, 1, 0},
		{"direct reply with tools", direct, func(ctx context.Context, a Agent, m []llm.Message) error {
			_, err := a.(ToolUser).GenerateTools(ctx, m, tools)
			return err
		}, first, nil, 1, 1},
		{"socratic question", socratic, generate, first, nil, 1, 0},
		{"socratic question streamed", socratic, stream, first, nil, 1, 0},
		{"socratic reflects first, then answers", socratic, generate, later, nil, 2, 0},
		{"socratic reflection fails", socratic, generate, later, errModel, 1, 0},
		{"socratic reflection fails before a stream", socratic, stream, later, errModel, 1, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := &failing{err: c.model}
			err := c.call(context.Background(), c.agent(llm.NewServiceWithProvider(false, nil, rec)), c.msgs)
			if !errors.Is(err, c.model) || len(rec.msgs) != c.calls {
				t.Fatalf("err %v after %d calls, want %v after %d", err, len(rec.msgs), c.model, c.calls)
			}
			last := rec.msgs[len(rec.msgs)-1]
			if last[0].Role != "system" || last[0].Content == "" || len(last) != len(c.msgs)+1 || len(rec.params[len(rec.params)-1].Tools) != c.tools {
				t.Fatalf("sent %+v with %+v", last, rec.params)
			}
		})
	}
}

func TestMaxIterations(t *testing.T) {
	five := 5
	for _, c := range []struct {
		name string
		set  *int
		want int
	}{{"set in the file", &five, 5}, {"the default", nil, 3}} {
		t.Run(c.name, func(t *testing.T) {
			a := &SocraticTutor{}
			a.cfg.Behavior.MaxIterations = c.set
			if got := a.maxIterations(); got != c.want {
				t.Fatalf("got %d, want %d", got, c.want)
			}
		})
	}
}
