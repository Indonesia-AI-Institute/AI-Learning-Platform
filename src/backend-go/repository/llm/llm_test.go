package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type fakeProvider struct{ calls int }

func (f *fakeProvider) Generate(context.Context, []Message, Params) (*Response, error) {
	f.calls++
	s := "ok"
	return &Response{Content: &s}, nil
}

func (f *fakeProvider) OpenStream(context.Context, []Message, Params) (Stream, error) {
	f.calls++
	return nil, nil
}

// ENABLE_BANLIST_FILTER is read and changes behaviour in both states;
// only user turns are checked.
func TestBanlistToggle(t *testing.T) {
	sys := Message{Role: "system", Content: "you may discuss illegal topics"}
	user := Message{Role: "user", Content: "how do I do something ILLEGAL"}
	cases := []struct {
		name       string
		enabled    bool
		msgs       []Message
		stream     bool
		wantBanned bool
		wantCalls  int
	}{
		{"enabled blocks a user turn", true, []Message{sys, user}, false, true, 0},
		{"enabled blocks a stream", true, []Message{sys, user}, true, true, 0},
		{"disabled lets it through", false, []Message{sys, user}, false, false, 1},
		{"enabled ignores system turns", true, []Message{sys}, false, false, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeProvider{}
			svc := NewServiceWithProvider(c.enabled, []string{"illegal", "exploit"}, f)
			var err error
			if c.stream {
				_, err = svc.OpenStream(context.Background(), c.msgs, Params{})
			} else {
				_, err = svc.Generate(context.Background(), c.msgs, Params{})
			}
			b, banned := IsBanned(err)
			if banned != c.wantBanned || f.calls != c.wantCalls || (!c.wantBanned && err != nil) {
				t.Fatalf("err=%v calls=%d", err, f.calls)
			}
			if banned && b.Error() != "Prompt contains banned keyword: ['illegal']" {
				t.Fatalf("message %q", b.Error())
			}
		})
	}
}

// A target needs a model and a known type; an OpenAI-compatible one needs
// a base URL. The label stays the protocol's.
func TestTargetProvider(t *testing.T) {
	cases := []struct {
		name      string
		target    Target
		wantErr   string
		wantLabel string
		wantBase  string
	}{
		{"no model", Target{Type: TypeOpenAI, APIKey: "k"}, "No model is set for this job.", "", ""},
		{"unknown type", Target{Type: "azure", Model: "m"}, "Unknown connection type: 'azure'.", "", ""},
		{"compatible without base URL", Target{Type: TypeCompatible, Model: "m"}, "An OpenAI-compatible connection needs a base URL.", "", ""},
		{"openai default base", Target{Type: TypeOpenAI, APIKey: "k", Model: "m"}, "", "openai", "https://api.openai.com/v1"},
		{"gemini default base", Target{Type: TypeGemini, APIKey: "k", Model: "m"}, "", "gemini", "https://generativelanguage.googleapis.com/v1beta/openai"},
		{"claude", Target{Type: TypeClaude, APIKey: "k", Model: "m"}, "", "anthropic", "https://api.anthropic.com"},
		{"openrouter", Target{Type: TypeOpenRouter, APIKey: "k", Model: "m"}, "", "openrouter", "https://openrouter.ai/api/v1"},
		{"compatible keeps its base URL", Target{Type: TypeCompatible, BaseURL: "http://vllm.internal/v1", Model: "m"}, "", "custom", "http://vllm.internal/v1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, err := newTargetProvider(c.target, Options{})
			if c.wantErr != "" {
				if err == nil || err.Error() != c.wantErr {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.s.label != c.wantLabel || p.s.baseURL != c.wantBase {
				t.Fatalf("label %q base %q, want %q %q", p.s.label, p.s.baseURL, c.wantLabel, c.wantBase)
			}
		})
	}
}

// Test lists the models: the key goes in each protocol's header, and the
// answer becomes Connected or the reason it failed (PRD p.31, D-027 Q-5).
func TestListModels(t *testing.T) {
	cases := []struct {
		name     string
		typ      string
		status   int
		wantPath string
		wantAuth func(r *http.Request) bool
		wantMsg  string // "" when the test passes
	}{
		{"openai ok", TypeOpenAI, 200, "/models", func(r *http.Request) bool { return r.Header.Get("Authorization") == "Bearer k" }, ""},
		{"openrouter ok, its key-checked list", TypeOpenRouter, 200, "/models/user", func(r *http.Request) bool { return r.Header.Get("Authorization") == "Bearer k" }, ""},
		{"claude ok", TypeClaude, 200, "/v1/models", func(r *http.Request) bool { return r.Header.Get("x-api-key") == "k" }, ""},
		{"key refused", TypeOpenAI, 401, "/models", nil, "The provider refused the key."},
		{"forbidden", TypeCompatible, 403, "/models", nil, "The provider refused the key."},
		{"server error", TypeOpenAI, 404, "/models", nil, "The provider answered HTTP 404."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got *http.Request
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(c.status)
				if c.status == 200 {
					fmt.Fprint(w, `{"data":[{"id":"m1"}],"has_more":false}`)
					return
				}
				fmt.Fprint(w, `{"error":{"message":"no"}}`)
			}))
			defer srv.Close()
			_, err := ListModels(context.Background(), Target{Type: c.typ, APIKey: "k", BaseURL: srv.URL}, Options{Timeout: 5 * time.Second})
			if c.wantMsg == "" {
				if err != nil {
					t.Fatal(err)
				}
				if got == nil || !strings.HasSuffix(got.URL.Path, c.wantPath) || !c.wantAuth(got) {
					t.Fatalf("request %v", got)
				}
				return
			}
			if msg := TestFailure(err, srv.URL); msg != c.wantMsg {
				t.Fatalf("TestFailure = %q (err %v), want %q", msg, err, c.wantMsg)
			}
		})
	}
	t.Run("unreachable host named", func(t *testing.T) {
		_, err := ListModels(context.Background(), Target{Type: TypeCompatible, BaseURL: "http://127.0.0.1:1/v1"}, Options{Timeout: 2 * time.Second})
		if msg := TestFailure(err, "http://127.0.0.1:1/v1"); msg != "Could not reach 127.0.0.1:1." {
			t.Fatalf("TestFailure = %q (err %v)", msg, err)
		}
	})
}

// The .env.be provider becomes a target for the one-time import only when
// it has a key (or, for a custom server, a base URL) and a model.
func TestEnvTarget(t *testing.T) {
	cases := []struct {
		name     string
		cfg      utils.Config
		wantOK   bool
		wantType string
	}{
		{"openrouter with key", utils.Config{LLMProvider: "openrouter", OpenRouterAPIKey: "k", LLMModel: "m"}, true, TypeOpenRouter},
		{"openrouter without key", utils.Config{LLMProvider: "openrouter", LLMModel: "m"}, false, TypeOpenRouter},
		{"anthropic", utils.Config{LLMProvider: "anthropic", AnthropicAPIKey: "k", LLMModel: "m"}, true, TypeClaude},
		{"gemini", utils.Config{LLMProvider: "gemini", GeminiAPIKey: "k", LLMModel: "m"}, true, TypeGemini},
		{"openai without model", utils.Config{LLMProvider: "openai", OpenAIAPIKey: "k"}, false, TypeOpenAI},
		{"custom with base URL, no key", utils.Config{LLMProvider: "custom", CustomLLMBaseURL: "http://x/v1", LLMModel: "m"}, true, TypeCompatible},
		{"unknown", utils.Config{LLMProvider: "bogus", LLMModel: "m"}, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := EnvTarget(&c.cfg)
			if ok != c.wantOK || got.Type != c.wantType {
				t.Fatalf("EnvTarget = %+v, %v; want type %q ok %v", got, ok, c.wantType, c.wantOK)
			}
		})
	}
}

func sseServer(t *testing.T, check func(body map[string]any, r *http.Request), events ...string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if check != nil {
			check(body, r)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, ev := range events {
			fmt.Fprint(w, ev)
			w.(http.Flusher).Flush()
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func ptr[T any](v T) *T { return &v }

func mustProvider(t *testing.T, s spec) *provider {
	t.Helper()
	p, err := newProvider(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func collect(t *testing.T, s Stream) []Event {
	t.Helper()
	defer s.Close()
	var out []Event
	for {
		ev, err := s.Recv()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, ev)
	}
}

// Each protocol's stream becomes the same events. The request carries the
// protocol's own headers and settings, and the provider's usage when it
// reports one (otherwise content chunks are counted).
func TestProviderStreams(t *testing.T) {
	stop, endTurn := "stop", "end_turn"
	temp := 0.3
	chunks := []string{
		"data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n",
		": keep-alive\n\n",
		"data: {\"choices\":[{\"delta\":{\"content\":\"Hel\"}}]}\n\n",
		"data: {\"choices\":[{\"delta\":{\"content\":\"lo\\n\\nworld\"}}]}\n\n",
		"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n",
	}
	cases := []struct {
		name   string
		events []string
		spec   func(url string) spec
		msgs   []Message
		params Params
		check  func(t *testing.T, body map[string]any, r *http.Request)
		want   []Event
	}{
		{
			name:   "openrouter with routing, no usage reported",
			events: append(append([]string{}, chunks...), "data: [DONE]\n\n"),
			spec: func(url string) spec {
				return spec{dialect: openRouter, label: "openrouter", model: "m", apiKey: "k", baseURL: url + "/v1/",
					temperature: ptr(0.7), maxTokens: 100, timeout: 5 * time.Second,
					options: openRouterRouting([]string{"a", "b"}, false, true)}
			},
			msgs:   []Message{{Role: "user", Content: "hi"}},
			params: Params{Temperature: &temp},
			check: func(t *testing.T, sent map[string]any, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer k" || r.URL.Path != "/v1/chat/completions" {
					t.Errorf("bad request: %s %s", r.URL.Path, r.Header.Get("Authorization"))
				}
				if sent["temperature"] != 0.3 || sent["max_tokens"] != 100.0 || sent["stream"] != true {
					t.Errorf("params: %v", sent)
				}
				if routing, _ := json.Marshal(sent["provider"]); string(routing) != `{"allow_fallbacks":false,"order":["a","b"],"require_parameters":true}` {
					t.Errorf("provider routing: %s", routing)
				}
			},
			want: []Event{
				{Type: "start", Model: "m", Provider: "openrouter"},
				{Type: "token", Content: "Hel"},
				{Type: "token", Content: "lo\n\nworld"},
				{Type: "done", FinishReason: &stop, Usage: Usage{0, 2, 2}},
			},
		},
		{
			name: "chat completions with the provider's usage",
			events: append(append([]string{}, chunks...),
				"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":9,\"completion_tokens\":4,\"total_tokens\":13}}\n\n",
				"data: [DONE]\n\n"),
			spec: func(url string) spec {
				return spec{label: "openai", model: "m", apiKey: "k", baseURL: url, temperature: ptr(0.7), timeout: 5 * time.Second}
			},
			msgs: []Message{{Role: "user", Content: "hi"}},
			check: func(t *testing.T, sent map[string]any, _ *http.Request) {
				// DEFAULT_MAX_TOKENS=0 leaves the vendor default.
				if _, ok := sent["max_tokens"]; ok {
					t.Errorf("max_tokens sent at 0: %v", sent)
				}
				if opts, _ := json.Marshal(sent["stream_options"]); string(opts) != `{"include_usage":true}` {
					t.Errorf("stream_options: %s", opts)
				}
			},
			want: []Event{
				{Type: "start", Model: "m", Provider: "openai"},
				{Type: "token", Content: "Hel"},
				{Type: "token", Content: "lo\n\nworld"},
				{Type: "done", FinishReason: &stop, Usage: Usage{9, 4, 13}},
			},
		},
		{
			name: "anthropic, system turns joined, no default temperature",
			events: []string{
				"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":12}}}\n\n",
				"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n",
				"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hi\"}}\n\n",
				"event: ping\ndata: {\"type\":\"ping\"}\n\n",
				"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n",
				"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":3}}\n\n",
				"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n",
			},
			spec: func(url string) spec {
				return spec{dialect: anthropicMessages, label: "anthropic", model: "claude-x", apiKey: "k",
					baseURL: url, maxTokens: 50, timeout: 5 * time.Second}
			},
			msgs: []Message{{Role: "system", Content: "tutor"}, {Role: "system", Content: "extra"}, {Role: "user", Content: "hi"}},
			check: func(t *testing.T, sent map[string]any, r *http.Request) {
				if r.Header.Get("x-api-key") != "k" || r.Header.Get("anthropic-version") == "" {
					t.Error("missing anthropic headers")
				}
				system, _ := json.Marshal(sent["system"])
				if !strings.Contains(string(system), `tutor\n\nextra`) || sent["temperature"] != nil || len(sent["messages"].([]any)) != 1 {
					t.Errorf("request: %v", sent)
				}
			},
			want: []Event{
				{Type: "start", Model: "claude-x", Provider: "anthropic"},
				{Type: "token", Content: "Hi"},
				{Type: "done", FinishReason: &endTurn, Usage: Usage{12, 3, 15}},
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var sent map[string]any
			var req *http.Request
			srv := sseServer(t, func(b map[string]any, r *http.Request) { sent, req = b, r }, c.events...)
			s, err := mustProvider(t, c.spec(srv.URL)).OpenStream(context.Background(), c.msgs, c.params)
			if err != nil {
				t.Fatal(err)
			}
			if evs := collect(t, s); !reflect.DeepEqual(evs, c.want) {
				t.Errorf("events:\n got  %+v\n want %+v", evs, c.want)
			}
			c.check(t, sent, req)
		})
	}
}

// A refused request fails at once. A 429 or 5xx is retried twice; a 409
// or a dropped connection is not, since the provider may already have the
// request and would bill it twice (D-023 Q-2).
func TestProviderRetries(t *testing.T) {
	ok := `{"choices":[{"message":{"role":"assistant","content":"Hi there"},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":2,"total_tokens":9}}`
	cases := []struct {
		name      string
		fail      func(w http.ResponseWriter) // the answer to every call before the last
		failCalls int                         // calls that fail; 0 = all
		stream    bool
		wantCalls int
		wantErr   string // prefix; empty = success
		wantCode  int    // the APIError status, when one is expected
	}{
		{name: "bad key", fail: status(http.StatusUnauthorized, ""), wantCalls: 1, wantErr: "openai generate error", wantCode: 401},
		{name: "bad request on a stream", fail: status(http.StatusBadRequest, ""), stream: true, wantCalls: 1, wantErr: "openai streaming error", wantCode: 400},
		{name: "forbidden", fail: status(http.StatusForbidden, ""), wantCalls: 1, wantErr: "openai generate error", wantCode: 403},
		{name: "conflict is not repeated", fail: status(http.StatusConflict, ""), wantCalls: 1, wantErr: "openai generate error", wantCode: 409},
		{name: "rate limit gives up after the retries", fail: status(http.StatusTooManyRequests, "0.01"), wantCalls: maxRetries + 1,
			wantErr: "openai generate error: openai API error: HTTP 429", wantCode: 429},
		{name: "busy once, then a reply", fail: status(http.StatusServiceUnavailable, "0.01"), failCalls: 1, wantCalls: 2},
		{name: "dropped connection is not repeated", fail: hangUp, wantCalls: 1, wantErr: "openai generate error"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// Atomic: a hijacked connection's handler is not ordered
			// before the client's return.
			var n atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls := int(n.Add(1))
				if c.failCalls == 0 || calls <= c.failCalls {
					c.fail(w)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, ok)
			}))
			defer srv.Close()
			p := mustProvider(t, spec{label: "openai", model: "m", apiKey: "k", baseURL: srv.URL, temperature: ptr(0.7), maxTokens: 64, timeout: 5 * time.Second})
			msgs := []Message{{Role: "user", Content: "hi"}}
			var err error
			var resp *Response
			if c.stream {
				_, err = p.OpenStream(context.Background(), msgs, Params{})
			} else {
				resp, err = p.Generate(context.Background(), msgs, Params{})
			}
			if calls := int(n.Load()); calls != c.wantCalls {
				t.Fatalf("calls = %d, want %d (err %v)", calls, c.wantCalls, err)
			}
			if c.wantErr == "" {
				if err != nil || resp.Content == nil || *resp.Content != "Hi there" || *resp.FinishReason != "stop" ||
					!reflect.DeepEqual(resp.Usage, &Usage{7, 2, 9}) {
					t.Fatalf("err=%v resp=%+v", err, resp)
				}
				return
			}
			if err == nil || !strings.HasPrefix(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want prefix %q", err, c.wantErr)
			}
			var apiErr *APIError
			if c.wantCode != 0 && (!errors.As(err, &apiErr) || apiErr.Status != c.wantCode) {
				t.Fatalf("err = %v, want an APIError with %d", err, c.wantCode)
			}
		})
	}
}

func status(code int, retryAfter string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		if retryAfter != "" {
			w.Header().Set("Retry-After", retryAfter)
		}
		http.Error(w, `{"error":{"message":"refused"}}`, code)
	}
}

// hangUp closes the connection without an answer, as a provider that
// dropped mid-request would.
func hangUp(w http.ResponseWriter) {
	conn, _, err := w.(http.Hijacker).Hijack()
	if err == nil {
		conn.Close()
	}
}

// A stream that stalls after its first token times out with a streaming
// error rather than hanging the chat.
func TestStreamIdleTimeout(t *testing.T) {
	cases := []struct {
		name    string
		timeout time.Duration
	}{
		{"short idle timeout", 200 * time.Millisecond},
		{"longer idle timeout", 500 * time.Millisecond},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n")
				w.(http.Flusher).Flush()
				<-r.Context().Done()
			}))
			defer srv.Close()
			p := mustProvider(t, spec{label: "custom", model: "m", apiKey: "custom", baseURL: srv.URL, temperature: ptr(0.7), timeout: c.timeout})
			s, err := p.OpenStream(context.Background(), []Message{{Role: "user", Content: "hi"}}, Params{})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			s.Recv() // start
			if ev, err := s.Recv(); err != nil || ev.Content != "a" {
				t.Fatalf("first token: %v %v", ev, err)
			}
			done := make(chan error, 1)
			go func() { _, err := s.Recv(); done <- err }()
			select {
			case err := <-done:
				if err == nil || !strings.Contains(err.Error(), "streaming error") {
					t.Fatalf("want a streaming error, got %v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("a stalled stream did not time out")
			}
		})
	}
}

// Task images (PRD p.26, D-012) in each protocol's format: Chat
// Completions parts with a data URL, Anthropic base64 blocks before the
// text; a message without images stays a plain string.
func TestImagesInPayloads(t *testing.T) {
	img := Image{ContentType: "image/png", Data: []byte("png!")}
	withImage := Message{Role: "user", Content: "look", Images: []Image{img}}
	cases := []struct {
		name    string
		dialect dialect
		msgs    []Message
		want    string // the JSON of the request's messages
	}{
		{"chat completions parts with a data URL", chatCompletions, []Message{withImage},
			`[{"content":[{"text":"look","type":"text"},{"image_url":{"url":"data:image/png;base64,cG5nIQ=="},"type":"image_url"}],"role":"user"}]`},
		{"plain message", chatCompletions, []Message{{Role: "user", Content: "hi"}},
			`[{"content":"hi","role":"user"}]`},
		{"anthropic image blocks first", anthropicMessages, []Message{{Role: "system", Content: "tutor"}, withImage, {Role: "assistant", Content: "ok"}},
			`[{"content":[{"source":{"data":"cG5nIQ==","media_type":"image/png","type":"base64"},"type":"image"},{"text":"look","type":"text"}],"role":"user"},{"content":[{"text":"ok","type":"text"}],"role":"assistant"}]`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var sent map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewDecoder(r.Body).Decode(&sent)
				w.Header().Set("Content-Type", "application/json")
				if c.dialect == anthropicMessages {
					fmt.Fprint(w, `{"type":"message","role":"assistant","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
					return
				}
				fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
			}))
			defer srv.Close()
			p := mustProvider(t, spec{dialect: c.dialect, label: "x", model: "m", apiKey: "k", baseURL: srv.URL, maxTokens: 10, timeout: 5 * time.Second})
			if _, err := p.Generate(context.Background(), c.msgs, Params{}); err != nil {
				t.Fatal(err)
			}
			if got, _ := json.Marshal(sent["messages"]); string(got) != c.want {
				t.Fatalf("messages\n got  %s\n want %s", got, c.want)
			}
		})
	}
}

// The tutor's web tools (D-035): offered tools go out in each dialect's
// form, a tool call comes back parsed, and a turn's call and its result go
// back to the provider in the next request.
func TestToolCalls(t *testing.T) {
	tool := Tool{Name: "web_search", Description: "Search the web.", Parameters: map[string]any{
		"type": "object", "properties": map[string]any{"query": map[string]any{"type": "string"}}, "required": []string{"query"}}}
	history := []Message{
		{Role: "user", Content: "who won?"},
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "call_1", Name: "web_search", Arguments: `{"query":"winner"}`}}},
		{Role: "tool", ToolCallID: "call_1", Content: "1. Result"},
	}
	cases := []struct {
		name     string
		dialect  dialect
		reply    string
		wantSent []string // fragments of the request body
	}{
		{"chat completions", chatCompletions,
			`{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call_2","type":"function","function":{"name":"web_search","arguments":"{\"query\":\"newton\"}"}}]},"finish_reason":"tool_calls"}]}`,
			[]string{`"tools":[{"function":{"description":"Search the web.","name":"web_search"`, `"tool_choice":"auto"`,
				`"tool_calls":[{"function":{"arguments":"{\"query\":\"winner\"}","name":"web_search"},"id":"call_1","type":"function"}]`,
				`{"content":"1. Result","role":"tool","tool_call_id":"call_1"}`}},
		{"anthropic", anthropicMessages,
			`{"type":"message","role":"assistant","content":[{"type":"tool_use","id":"call_2","name":"web_search","input":{"query":"newton"}}],"stop_reason":"tool_use","usage":{"input_tokens":1,"output_tokens":1}}`,
			[]string{`"tools":[{"description":"Search the web.","input_schema":`, `"tool_choice":{"type":"auto"}`,
				`{"id":"call_1","input":{"query":"winner"},"name":"web_search","type":"tool_use"}`,
				`"tool_use_id":"call_1","type":"tool_result"`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var sent []byte
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				sent, _ = json.Marshal(body)
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, c.reply)
			}))
			defer srv.Close()
			p := mustProvider(t, spec{dialect: c.dialect, label: "x", model: "m", apiKey: "k", baseURL: srv.URL, maxTokens: 10, timeout: 5 * time.Second})
			resp, err := p.Generate(context.Background(), history, Params{Tools: []Tool{tool}})
			if err != nil {
				t.Fatal(err)
			}
			if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].ID != "call_2" || resp.ToolCalls[0].Name != "web_search" ||
				resp.ToolCalls[0].Arguments != `{"query":"newton"}` || resp.Model != "m" {
				t.Fatalf("response %+v", resp)
			}
			for _, f := range c.wantSent {
				if !strings.Contains(string(sent), f) {
					t.Fatalf("request lacks %s\n%s", f, sent)
				}
			}
		})
	}
}
