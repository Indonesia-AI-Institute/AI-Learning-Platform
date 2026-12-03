package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// openAICompatible serves openai, openrouter, gemini (through its OpenAI
// endpoint) and custom endpoints.
type openAICompatible struct {
	label, model, apiKey, baseURL string
	temperature                   float64
	maxTokens                     int
	timeout                       time.Duration

	// OpenRouter provider routing, sent only when providerOrder is set.
	providerOrder     []string
	allowFallbacks    bool
	requireParameters bool

	client *http.Client
}

func newOpenAICompatible(p openAICompatible) *openAICompatible {
	p.client = newHTTPClient(p.timeout)
	return &p
}

func (p *openAICompatible) body(msgs []Message, params Params, stream bool) map[string]any {
	temp, maxTokens := p.temperature, p.maxTokens
	if params.Temperature != nil {
		temp = *params.Temperature
	}
	if params.MaxTokens != nil {
		maxTokens = *params.MaxTokens
	}
	b := map[string]any{"model": p.model, "messages": msgs, "temperature": temp, "max_tokens": maxTokens}
	if stream {
		b["stream"] = true
	}
	if len(p.providerOrder) > 0 {
		routing := map[string]any{"order": p.providerOrder, "allow_fallbacks": p.allowFallbacks}
		if p.requireParameters {
			routing["require_parameters"] = true
		}
		b["provider"] = routing
	}
	return b
}

func (p *openAICompatible) url() string {
	return strings.TrimRight(p.baseURL, "/") + "/chat/completions"
}

func (p *openAICompatible) headers() map[string]string {
	return map[string]string{"Authorization": "Bearer " + p.apiKey}
}

func (p *openAICompatible) Generate(ctx context.Context, msgs []Message, params Params) (*Response, error) {
	ctx, cancel := context.WithTimeout(ctx, p.timeout*time.Duration(maxRetries+1))
	defer cancel()
	resp, err := postJSON(ctx, p.client, p.label, p.url(), p.headers(), p.body(msgs, params, false))
	if err != nil {
		return nil, fmt.Errorf("%s generate error: %w", p.label, err)
	}
	defer resp.Body.Close()
	var out struct {
		Choices []struct {
			Message struct {
				Content *string `json:"content"`
			} `json:"message"`
			FinishReason *string `json:"finish_reason"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("%s generate error: invalid response: %w", p.label, err)
	}
	r := &Response{}
	if len(out.Choices) > 0 {
		r.Content = out.Choices[0].Message.Content
		r.FinishReason = out.Choices[0].FinishReason
	} else {
		empty := ""
		r.Content = &empty
	}
	if out.Usage != nil {
		r.Usage = &Usage{out.Usage.PromptTokens, out.Usage.CompletionTokens, out.Usage.TotalTokens}
	}
	return r, nil
}

func (p *openAICompatible) OpenStream(ctx context.Context, msgs []Message, params Params) (Stream, error) {
	ctx, cancel := context.WithCancel(ctx)
	resp, err := postJSON(ctx, p.client, p.label, p.url(), p.headers(), p.body(msgs, params, true))
	if err != nil {
		cancel()
		return nil, fmt.Errorf("%s streaming error: %w", p.label, err)
	}
	return &openAIStream{p: p, sse: newSSEReader(resp.Body, p.timeout, cancel)}, nil
}

type openAIStream struct {
	p        *openAICompatible
	sse      *sseReader
	started  bool
	finished bool
	tokens   int
	finish   *string
	pending  []Event
}

// Recv yields "start", then one "token" per content delta, then "done".
// As in the Python provider, the stream's usage is not requested: prompt
// tokens are 0 and completion tokens count the content chunks.
func (s *openAIStream) Recv() (Event, error) {
	if !s.started {
		s.started = true
		return Event{Type: "start", Model: s.p.model, Provider: s.p.label}, nil
	}
	if len(s.pending) > 0 {
		ev := s.pending[0]
		s.pending = s.pending[1:]
		return ev, nil
	}
	if s.finished {
		return Event{}, io.EOF
	}
	for {
		_, data, err := s.sse.next()
		if err == io.EOF || data == "[DONE]" {
			s.finished = true
			return Event{Type: "done", FinishReason: s.finish,
				Usage: Usage{PromptTokens: 0, CompletionTokens: s.tokens, TotalTokens: s.tokens}}, nil
		}
		if err != nil {
			return Event{}, fmt.Errorf("%s streaming error: %w", s.p.label, err)
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content *string `json:"content"`
				} `json:"delta"`
				FinishReason *string `json:"finish_reason"`
			} `json:"choices"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return Event{}, fmt.Errorf("%s streaming error: invalid chunk: %w", s.p.label, err)
		}
		if chunk.Error != nil {
			return Event{}, fmt.Errorf("%s streaming error: %s", s.p.label, chunk.Error.Message)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		c := chunk.Choices[0]
		if c.FinishReason != nil && *c.FinishReason != "" {
			s.finish = c.FinishReason
		}
		if c.Delta.Content != nil && *c.Delta.Content != "" {
			s.tokens++
			return Event{Type: "token", Content: *c.Delta.Content}, nil
		}
	}
}

func (s *openAIStream) Close() error { return s.sse.Close() }
