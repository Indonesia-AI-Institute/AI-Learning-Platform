package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/voocel/litellm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// The Chat model is read on every call (D-027): each of the two calls asks
// Settings, and what Settings answers decides the call.
func TestServiceReadsTheTarget(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["stream"] == true {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: [DONE]\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":null},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	broken := errors.New("db down")
	for _, c := range []struct {
		name   string
		target Target
		err    error
		want   string
	}{
		{"a model", Target{Type: TypeCompatible, BaseURL: srv.URL, Model: "m"}, nil, ""},
		{"settings cannot be read", Target{}, broken, "db down"},
		{"no model chosen", Target{Type: TypeOpenAI}, nil, "No model is set for this job."},
	} {
		t.Run(c.name, func(t *testing.T) {
			asked := 0
			s := NewService(&utils.Config{LLMTimeoutSeconds: 5, OpenRouterProviderOrder: []string{"a"}}, func(context.Context) (Target, error) {
				asked++
				return c.target, c.err
			})
			msgs := []Message{{Role: "user", Content: "hi"}}
			resp, err := s.Generate(context.Background(), msgs, Params{})
			stream, err2 := s.OpenStream(context.Background(), msgs, Params{})
			for _, e := range []error{err, err2} {
				if (e == nil) != (c.want == "") || e != nil && e.Error() != c.want {
					t.Fatalf("errors %v, %v; want %q", err, err2, c.want)
				}
			}
			if asked != 2 {
				t.Fatalf("asked Settings %d times, want 2", asked)
			}
			if c.want == "" {
				if resp.Content != nil {
					t.Fatalf("a null content became %q", *resp.Content)
				}
				stream.Close()
			}
		})
	}
}

func TestNewProviderRefuses(t *testing.T) {
	for _, c := range []struct {
		name string
		s    spec
		want string
	}{
		{"claude without a key", spec{dialect: anthropicMessages, label: "anthropic"}, "anthropic provider: "},
		{"a timeout below zero", spec{label: "openai", apiKey: "k", baseURL: "http://x", timeout: -1}, "openai provider: "},
		{"options that are not JSON", spec{dialect: openRouter, label: "openrouter", apiKey: "k", options: map[string]any{"provider": make(chan int)}},
			"openrouter provider options: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := newProvider(c.s)
			var ce *ConfigError
			if !errors.As(err, &ce) || !strings.HasPrefix(err.Error(), c.want) {
				t.Fatalf("err = %v, want a ConfigError %q", err, c.want)
			}
		})
	}
}

// What a call sends beyond the usual: its own limits, tools whose schema
// cannot be sent, and a tool call with the provider's own data.
func TestRequest(t *testing.T) {
	state := &litellm.ProviderState{Provider: "gemini"}
	p := &provider{s: spec{maxTokens: 100, temperature: ptr(0.7)}}
	call := ToolCall{ID: "c", Name: "web_search", Arguments: "{}", state: state}
	for _, c := range []struct {
		name   string
		msgs   []Message
		params Params
		check  func(litellm.Request) bool
	}{
		{"a system turn stays one", []Message{{Role: "system", Content: "tutor"}}, Params{},
			func(r litellm.Request) bool {
				return reflect.DeepEqual(r.Messages, []litellm.Message{litellm.System("tutor")})
			}},
		{"the call's own limits win", nil, Params{Temperature: ptr(0.0), MaxTokens: ptr(5)},
			func(r litellm.Request) bool { return *r.Temperature == 0 && *r.MaxTokens == 5 }},
		{"a schema that is not JSON leaves its tool out", nil, Params{Tools: []Tool{{Name: "x", Parameters: map[string]any{"a": make(chan int)}}}},
			func(r litellm.Request) bool { return len(r.Tools) == 0 && r.ToolChoice == nil }},
		{"text goes before a tool call, with the provider's data", []Message{{Role: "assistant", Content: "Let me look.", ToolCalls: []ToolCall{call}}}, Params{},
			func(r litellm.Request) bool {
				return reflect.DeepEqual(r.Messages[0], litellm.Assistant(litellm.Text("Let me look."),
					litellm.ToolUseBlock{ID: "c", Name: "web_search", Arguments: "{}", State: state}))
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if r := p.request(c.msgs, c.params); !c.check(r) {
				t.Fatalf("request %+v", r)
			}
		})
	}
}

func TestListModelsRefuses(t *testing.T) {
	for _, c := range []struct {
		name   string
		target Target
		base   string
		want   string // as the connection table shows it
	}{
		{"no base URL", Target{Type: TypeCompatible}, "", "An OpenAI-compatible connection needs a base URL."},
		{"an address that is not a URL", Target{Type: TypeCompatible, BaseURL: "http://127.0.0.1:1"}, " my server ", "Could not reach my server."},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := ListModels(context.Background(), c.target, Options{Timeout: time.Second})
			if got := TestFailure(err, c.base); err == nil || got != c.want {
				t.Fatalf("TestFailure = %q (%v), want %q", got, err, c.want)
			}
		})
	}
}

func TestOpenRouterRouting(t *testing.T) {
	for _, c := range []struct {
		name            string
		order           []string
		allow, required bool
		want            string
	}{
		{"no providers named: not sent", nil, true, true, `null`},
		{"named, others allowed", []string{"a"}, true, false, `{"provider":{"allow_fallbacks":true,"order":["a"]}}`},
		{"named, every parameter required", []string{"a"}, false, true, `{"provider":{"allow_fallbacks":false,"order":["a"],"require_parameters":true}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got, _ := json.Marshal(openRouterRouting(c.order, c.allow, c.required)); string(got) != c.want {
				t.Fatalf("got %s, want %s", got, c.want)
			}
		})
	}
}
