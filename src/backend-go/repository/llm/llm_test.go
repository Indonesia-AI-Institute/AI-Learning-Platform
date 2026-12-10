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

func TestFactoryMessages(t *testing.T) {
	cases := []struct {
		provider, want string
	}{
		{"openai", "OPENAI_API_KEY is not set."},
		{"openrouter", "OPENROUTER_API_KEY is not set."},
		{"gemini", "GEMINI_API_KEY is not set."},
		{"anthropic", "ANTHROPIC_API_KEY is not set."},
		{"custom", "CUSTOM_LLM_BASE_URL is not set."},
		{"bogus", "Unknown provider: 'bogus'. Valid: openai | openrouter | gemini | anthropic | custom"},
	}
	for _, c := range cases {
		t.Run(c.provider, func(t *testing.T) {
			if _, err := NewProvider(&utils.Config{LLMProvider: c.provider}); err == nil || err.Error() != c.want {
				t.Fatalf("got %v, want %q", err, c.want)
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

// Each provider's stream becomes the same events, and its request carries
// the provider's own headers and settings.
func TestProviderStreams(t *testing.T) {
	stop, endTurn := "stop", "end_turn"
	temp := 0.3
	cases := []struct {
		name     string
		events   []string
		provider func(url string) Provider
		msgs     []Message
		params   Params
		check    func(t *testing.T, body map[string]any, r *http.Request)
		want     []Event
	}{
		{
			name: "openai-compatible with routing",
			events: []string{
				"data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n",
				": keep-alive\n\n",
				"data: {\"choices\":[{\"delta\":{\"content\":\"Hel\"}}]}\n\n",
				"data: {\"choices\":[{\"delta\":{\"content\":\"lo\\n\\nworld\"}}]}\n\n",
				"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n",
				"data: [DONE]\n\n",
			},
			provider: func(url string) Provider {
				return newOpenAICompatible(openAICompatible{label: "openrouter", model: "m", apiKey: "k", baseURL: url + "/v1/",
					temperature: 0.7, maxTokens: 100, timeout: 5 * time.Second,
					providerOrder: []string{"a", "b"}, allowFallbacks: false, requireParameters: true})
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
			name: "anthropic, system turns joined",
			events: []string{
				"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":12}}}\n\n",
				"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Hi\"}}\n\n",
				"event: ping\ndata: {\"type\":\"ping\"}\n\n",
				"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":3}}\n\n",
				"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n",
			},
			provider: func(url string) Provider {
				p := newAnthropic("k", "claude-x", 50, 5*time.Second)
				p.url = url
				return p
			},
			msgs: []Message{{Role: "system", Content: "tutor"}, {Role: "system", Content: "extra"}, {Role: "user", Content: "hi"}},
			check: func(t *testing.T, sent map[string]any, r *http.Request) {
				if r.Header.Get("x-api-key") != "k" || r.Header.Get("anthropic-version") == "" {
					t.Error("missing anthropic headers")
				}
				if sent["system"] != "tutor\n\nextra" || sent["temperature"] != nil || len(sent["messages"].([]any)) != 1 {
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
			s, err := c.provider(srv.URL).OpenStream(context.Background(), c.msgs, c.params)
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

// A refused request fails at once; only timeouts, conflicts, rate limits
// and server errors are retried.
func TestOpenAIErrorsBeforeStreaming(t *testing.T) {
	cases := []struct {
		name   string
		status int
	}{
		{"bad key", http.StatusUnauthorized},
		{"bad request", http.StatusBadRequest},
		{"forbidden", http.StatusForbidden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				http.Error(w, `{"error":"refused"}`, c.status)
			}))
			defer srv.Close()
			p := newOpenAICompatible(openAICompatible{label: "openai", model: "m", baseURL: srv.URL, timeout: time.Second})
			_, err := p.OpenStream(context.Background(), []Message{{Role: "user", Content: "hi"}}, Params{})
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.Status != c.status || calls != 1 {
				t.Fatalf("got %v after %d calls; want one call failing with %d", err, calls, c.status)
			}
		})
	}
}

func TestRetryable(t *testing.T) {
	cases := []struct {
		status int
		want   bool
	}{
		{400, false}, {401, false}, {403, false}, {404, false},
		{408, true}, {409, true}, {429, true}, {500, true}, {502, true}, {503, true},
	}
	for _, c := range cases {
		t.Run(fmt.Sprint(c.status), func(t *testing.T) {
			if got := retryable(c.status); got != c.want {
				t.Fatalf("retryable(%d) = %v, want %v", c.status, got, c.want)
			}
		})
	}
}

// A stream that stalls after its first token times out with a streaming
// error rather than hanging the chat.
func TestSSEReaderIdleTimeout(t *testing.T) {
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
				fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n")
				w.(http.Flusher).Flush()
				<-r.Context().Done()
			}))
			defer srv.Close()
			p := newOpenAICompatible(openAICompatible{label: "custom", model: "m", baseURL: srv.URL, timeout: c.timeout})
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

// Task images (PRD p.26) in each provider's format: OpenAI-style parts
// with a data URL, Anthropic image blocks before the text; a message
// without images stays a plain string.
func TestImagesInPayloads(t *testing.T) {
	img := Image{ContentType: "image/png", Data: []byte("png!")}
	m := Message{Role: "user", Content: "look", Images: []Image{img}}
	anthropic := func() string {
		p := newAnthropic("k", "m", 100, time.Second)
		b, _ := json.Marshal(p.body([]Message{{Role: "system", Content: "tutor"}, m, {Role: "assistant", Content: "ok"}}, Params{}, false))
		return string(b)
	}
	marshal := func(m Message) func() string {
		return func() string { b, _ := json.Marshal(m); return string(b) }
	}
	cases := []struct {
		name  string
		got   func() string
		wants []string // substrings; the whole value when exact
		exact bool
	}{
		{"openai parts with a data URL", marshal(m), []string{
			`{"content":[{"text":"look","type":"text"},{"image_url":{"url":"data:image/png;base64,cG5nIQ=="},"type":"image_url"}],"role":"user"}`,
		}, true},
		{"plain message", marshal(Message{Role: "user", Content: "hi"}), []string{`{"role":"user","content":"hi"}`}, true},
		{"anthropic image blocks first", anthropic, []string{
			`"messages":[{"content":[{"source":{"data":"cG5nIQ==","media_type":"image/png","type":"base64"},"type":"image"},{"text":"look","type":"text"}],"role":"user"},{"role":"assistant","content":"ok"}]`,
			`"system":"tutor"`,
		}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.got()
			for _, w := range c.wants {
				if (c.exact && got != w) || (!c.exact && !strings.Contains(got, w)) {
					t.Fatalf("got\n%s\nwant\n%s", got, w)
				}
			}
		})
	}
}
