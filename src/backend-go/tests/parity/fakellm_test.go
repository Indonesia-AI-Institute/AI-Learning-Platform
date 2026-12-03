//go:build parity

package parity

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// fakeLLM is an OpenAI-compatible endpoint with fixed replies. Each
// backend is pointed at its own path prefix (/py/v1, /go/v1) so the
// requests it sends can be compared too.
type fakeLLM struct {
	mu       sync.Mutex
	requests map[string][]map[string]any
	srv      *http.Server
}

const classifierMarker = "You are a prompt classification system"

var streamTokens = []string{"Let's", " think", " it through", ":\n\n2 + 2", " = 4", ". Does", " that make", " sense?"}

func startFakeLLM(addr string) (*fakeLLM, error) {
	f := &fakeLLM{requests: map[string][]map[string]any{}}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	f.srv = &http.Server{Handler: http.HandlerFunc(f.handle)}
	go f.srv.Serve(ln)
	return f, nil
}

func (f *fakeLLM) close() { f.srv.Close() }

func (f *fakeLLM) take(backend string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.requests[backend]
	f.requests[backend] = nil
	return out
}

func (f *fakeLLM) handle(w http.ResponseWriter, r *http.Request) {
	backend, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	f.mu.Lock()
	f.requests[backend] = append(f.requests[backend], body)
	f.mu.Unlock()

	msgs, _ := body["messages"].([]any)
	first := ""
	if len(msgs) > 0 {
		first, _ = msgs[0].(map[string]any)["content"].(string)
	}
	base := map[string]any{"id": "chatcmpl-fake", "created": time.Now().Unix(), "model": body["model"]}

	if stream, _ := body["stream"].(bool); stream {
		w.Header().Set("Content-Type", "text/event-stream")
		chunk := func(delta map[string]any, finish any) {
			c := map[string]any{"object": "chat.completion.chunk",
				"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
			for k, v := range base {
				c[k] = v
			}
			b, _ := json.Marshal(c)
			fmt.Fprintf(w, "data: %s\n\n", b)
			w.(http.Flusher).Flush()
		}
		chunk(map[string]any{"role": "assistant", "content": ""}, nil)
		for _, tok := range streamTokens {
			chunk(map[string]any{"content": tok}, nil)
		}
		chunk(map[string]any{}, "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
		return
	}

	content := "Direct answer: 4."
	if strings.HasPrefix(first, classifierMarker) {
		// The Python backend saves the classification through the same
		// database session the stream writes through, and fails when the
		// two overlap; answering late keeps them apart.
		time.Sleep(time.Second)
		// Fenced, with non-boolean values, to exercise the parser.
		content = "```json\n{\"direct_answer\": false, \"explanation\": true, \"step_by_step\": 1, \"example\": 0, " +
			"\"rewrite\": \"\", \"feedback\": \"yes\", \"summary\": null, \"translation\": [], \"brainstorm\": false}\n```"
	}
	resp := map[string]any{"object": "chat.completion",
		"choices": []any{map[string]any{"index": 0, "finish_reason": "stop",
			"message": map[string]any{"role": "assistant", "content": content}}},
		"usage": map[string]any{"prompt_tokens": 11, "completion_tokens": 7, "total_tokens": 18}}
	for k, v := range base {
		resp[k] = v
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
