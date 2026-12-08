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

// ENABLE_BANLIST_FILTER is read and changes behaviour in both states.
func TestBanlistToggle(t *testing.T) {
	msgs := []Message{
		{Role: "system", Content: "you may discuss illegal topics"},
		{Role: "user", Content: "how do I do something ILLEGAL"},
	}
	on := &fakeProvider{}
	_, err := NewServiceWithProvider(true, []string{"illegal", "exploit"}, on).Generate(context.Background(), msgs, Params{})
	b, ok := IsBanned(err)
	if !ok || b.Error() != "Prompt contains banned keyword: ['illegal']" || on.calls != 0 {
		t.Fatalf("enabled: err=%v calls=%d", err, on.calls)
	}
	if _, err := NewServiceWithProvider(true, []string{"illegal"}, on).OpenStream(context.Background(), msgs, Params{}); err == nil {
		t.Fatal("enabled: stream was not blocked")
	}

	off := &fakeProvider{}
	if _, err := NewServiceWithProvider(false, []string{"illegal"}, off).Generate(context.Background(), msgs, Params{}); err != nil || off.calls != 1 {
		t.Fatalf("disabled: err=%v calls=%d", err, off.calls)
	}

	// Only user turns are checked.
	sys := &fakeProvider{}
	if _, err := NewServiceWithProvider(true, []string{"illegal"}, sys).Generate(context.Background(), msgs[:1], Params{}); err != nil {
		t.Fatalf("system-only: %v", err)
	}
}

func TestFactoryMessages(t *testing.T) {
	cases := map[string]string{
		"openai":     "OPENAI_API_KEY is not set.",
		"openrouter": "OPENROUTER_API_KEY is not set.",
		"gemini":     "GEMINI_API_KEY is not set.",
		"anthropic":  "ANTHROPIC_API_KEY is not set.",
		"custom":     "CUSTOM_LLM_BASE_URL is not set.",
		"bogus":      "Unknown provider: 'bogus'. Valid: openai | openrouter | gemini | anthropic | custom",
	}
	for p, want := range cases {
		_, err := NewProvider(&utils.Config{LLMProvider: p})
		if err == nil || err.Error() != want {
			t.Errorf("%s: got %v, want %q", p, err, want)
		}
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

func TestOpenAIStreamAndRouting(t *testing.T) {
	var sent map[string]any
	srv := sseServer(t, func(b map[string]any, r *http.Request) {
		sent = b
		if r.Header.Get("Authorization") != "Bearer k" || r.URL.Path != "/v1/chat/completions" {
			t.Errorf("bad request: %s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
	},
		"data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n",
		": keep-alive\n\n",
		"data: {\"choices\":[{\"delta\":{\"content\":\"Hel\"}}]}\n\n",
		"data: {\"choices\":[{\"delta\":{\"content\":\"lo\\n\\nworld\"}}]}\n\n",
		"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n",
		"data: [DONE]\n\n",
	)
	p := newOpenAICompatible(openAICompatible{label: "openrouter", model: "m", apiKey: "k", baseURL: srv.URL + "/v1/",
		temperature: 0.7, maxTokens: 100, timeout: 5 * time.Second,
		providerOrder: []string{"a", "b"}, allowFallbacks: false, requireParameters: true})
	temp := 0.3
	s, err := p.OpenStream(context.Background(), []Message{{Role: "user", Content: "hi"}}, Params{Temperature: &temp})
	if err != nil {
		t.Fatal(err)
	}
	evs := collect(t, s)
	stop := "stop"
	want := []Event{
		{Type: "start", Model: "m", Provider: "openrouter"},
		{Type: "token", Content: "Hel"},
		{Type: "token", Content: "lo\n\nworld"},
		{Type: "done", FinishReason: &stop, Usage: Usage{0, 2, 2}},
	}
	if !reflect.DeepEqual(evs, want) {
		t.Errorf("events:\n got  %+v\n want %+v", evs, want)
	}
	if sent["temperature"] != 0.3 || sent["max_tokens"] != 100.0 || sent["stream"] != true {
		t.Errorf("params: %v", sent)
	}
	routing, _ := json.Marshal(sent["provider"])
	if string(routing) != `{"allow_fallbacks":false,"order":["a","b"],"require_parameters":true}` {
		t.Errorf("provider routing: %s", routing)
	}
}

func TestOpenAIErrorsBeforeStreaming(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, `{"error":"bad key"}`, http.StatusUnauthorized)
	}))
	defer srv.Close()
	p := newOpenAICompatible(openAICompatible{label: "openai", model: "m", baseURL: srv.URL, timeout: time.Second})
	_, err := p.OpenStream(context.Background(), []Message{{Role: "user", Content: "hi"}}, Params{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 401 || calls != 1 {
		t.Fatalf("got %v after %d calls; a 401 must fail at once", err, calls)
	}
}

func TestAnthropicStream(t *testing.T) {
	var sent map[string]any
	srv := sseServer(t, func(b map[string]any, r *http.Request) {
		sent = b
		if r.Header.Get("x-api-key") != "k" || r.Header.Get("anthropic-version") == "" {
			t.Error("missing anthropic headers")
		}
	},
		"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":12}}}\n\n",
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Hi\"}}\n\n",
		"event: ping\ndata: {\"type\":\"ping\"}\n\n",
		"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":3}}\n\n",
		"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n",
	)
	p := newAnthropic("k", "claude-x", 50, 5*time.Second)
	p.url = srv.URL
	s, err := p.OpenStream(context.Background(), []Message{{Role: "system", Content: "tutor"}, {Role: "system", Content: "extra"}, {Role: "user", Content: "hi"}}, Params{})
	if err != nil {
		t.Fatal(err)
	}
	evs := collect(t, s)
	stop := "end_turn"
	want := []Event{
		{Type: "start", Model: "claude-x", Provider: "anthropic"},
		{Type: "token", Content: "Hi"},
		{Type: "done", FinishReason: &stop, Usage: Usage{12, 3, 15}},
	}
	if !reflect.DeepEqual(evs, want) {
		t.Errorf("events:\n got  %+v\n want %+v", evs, want)
	}
	if sent["system"] != "tutor\n\nextra" || sent["temperature"] != nil || len(sent["messages"].([]any)) != 1 {
		t.Errorf("request: %v", sent)
	}
}

func TestSSEReaderIdleTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	p := newOpenAICompatible(openAICompatible{label: "custom", model: "m", baseURL: srv.URL, timeout: 200 * time.Millisecond})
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
}

// Task images (PRD p.26) in each provider's format: OpenAI-style parts
// with a data URL, Anthropic image blocks before the text.
func TestImagesInPayloads(t *testing.T) {
	img := Image{ContentType: "image/png", Data: []byte("png!")}
	m := Message{Role: "user", Content: "look", Images: []Image{img}}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"content":[{"text":"look","type":"text"},{"image_url":{"url":"data:image/png;base64,cG5nIQ=="},"type":"image_url"}],"role":"user"}`
	if string(b) != want {
		t.Errorf("openai:\n%s\nwant\n%s", b, want)
	}
	plain, _ := json.Marshal(Message{Role: "user", Content: "hi"})
	if string(plain) != `{"role":"user","content":"hi"}` {
		t.Errorf("plain message: %s", plain)
	}

	p := newAnthropic("k", "m", 100, time.Second)
	body, _ := json.Marshal(p.body([]Message{{Role: "system", Content: "tutor"}, m, {Role: "assistant", Content: "ok"}}, Params{}, false))
	wantTurns := `"messages":[{"content":[{"source":{"data":"cG5nIQ==","media_type":"image/png","type":"base64"},"type":"image"},{"text":"look","type":"text"}],"role":"user"},{"role":"assistant","content":"ok"}]`
	if !strings.Contains(string(body), wantTurns) || !strings.Contains(string(body), `"system":"tutor"`) {
		t.Errorf("anthropic body:\n%s", body)
	}
}
