package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const anthropicURL = "https://api.anthropic.com/v1/messages"

// anthropicProvider uses the native Messages API. Like the Python provider
// it sends no temperature.
type anthropicProvider struct {
	apiKey, model string
	maxTokens     int
	timeout       time.Duration
	url           string
	client        *http.Client
}

func newAnthropic(apiKey, model string, maxTokens int, timeout time.Duration) *anthropicProvider {
	return &anthropicProvider{apiKey: apiKey, model: model, maxTokens: maxTokens, timeout: timeout,
		url: anthropicURL, client: newHTTPClient(timeout)}
}

// body moves system messages to the top-level system field. The Python
// provider kept only the last one, which let a request's system_prompt
// replace the tutor's own prompt; here they are joined in order.
func (p *anthropicProvider) body(msgs []Message, params Params, stream bool) map[string]any {
	var system []string
	turns := make([]any, 0, len(msgs))
	for _, m := range msgs {
		switch {
		case m.Role == "system":
			system = append(system, m.Content)
		case len(m.Images) > 0:
			// Anthropic's image blocks; images first, as its docs advise.
			var parts []map[string]any
			for _, img := range m.Images {
				parts = append(parts, map[string]any{"type": "image", "source": map[string]string{
					"type": "base64", "media_type": img.ContentType, "data": base64.StdEncoding.EncodeToString(img.Data),
				}})
			}
			parts = append(parts, map[string]any{"type": "text", "text": m.Content})
			turns = append(turns, map[string]any{"role": m.Role, "content": parts})
		default:
			turns = append(turns, m)
		}
	}
	maxTokens := p.maxTokens
	if params.MaxTokens != nil {
		maxTokens = *params.MaxTokens
	}
	b := map[string]any{"model": p.model, "max_tokens": maxTokens, "messages": turns}
	if s := strings.Join(system, "\n\n"); s != "" {
		b["system"] = s
	}
	if stream {
		b["stream"] = true
	}
	return b
}

func (p *anthropicProvider) headers() map[string]string {
	return map[string]string{"x-api-key": p.apiKey, "anthropic-version": "2023-06-01"}
}

func (p *anthropicProvider) Generate(ctx context.Context, msgs []Message, params Params) (*Response, error) {
	ctx, cancel := context.WithTimeout(ctx, p.timeout*time.Duration(maxRetries+1))
	defer cancel()
	resp, err := postJSON(ctx, p.client, "anthropic", p.url, p.headers(), p.body(msgs, params, false))
	if err != nil {
		return nil, fmt.Errorf("Anthropic generate error: %w", err)
	}
	defer resp.Body.Close()
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StopReason *string `json:"stop_reason"`
		Usage      struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("Anthropic generate error: invalid response: %w", err)
	}
	text := ""
	if len(out.Content) > 0 {
		text = out.Content[0].Text
	}
	u := out.Usage
	return &Response{
		Content:      &text,
		FinishReason: out.StopReason,
		Usage:        &Usage{u.InputTokens, u.OutputTokens, u.InputTokens + u.OutputTokens},
	}, nil
}

func (p *anthropicProvider) OpenStream(ctx context.Context, msgs []Message, params Params) (Stream, error) {
	ctx, cancel := context.WithCancel(ctx)
	resp, err := postJSON(ctx, p.client, "anthropic", p.url, p.headers(), p.body(msgs, params, true))
	if err != nil {
		cancel()
		return nil, fmt.Errorf("Anthropic streaming error: %w", err)
	}
	return &anthropicStream{model: p.model, sse: newSSEReader(resp.Body, p.timeout, cancel)}, nil
}

type anthropicStream struct {
	model    string
	sse      *sseReader
	started  bool
	finished bool
	usage    Usage
	stop     *string
}

func (s *anthropicStream) Recv() (Event, error) {
	if !s.started {
		s.started = true
		return Event{Type: "start", Model: s.model, Provider: "anthropic"}, nil
	}
	if s.finished {
		return Event{}, io.EOF
	}
	for {
		_, data, err := s.sse.next()
		if err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return Event{}, fmt.Errorf("Anthropic streaming error: %w", err)
		}
		var ev struct {
			Type    string `json:"type"`
			Message struct {
				Usage struct {
					InputTokens int `json:"input_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Delta struct {
				Type       string  `json:"type"`
				Text       string  `json:"text"`
				StopReason *string `json:"stop_reason"`
			} `json:"delta"`
			Usage struct {
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			return Event{}, fmt.Errorf("Anthropic streaming error: invalid event: %w", err)
		}
		switch ev.Type {
		case "message_start":
			s.usage.PromptTokens = ev.Message.Usage.InputTokens
		case "content_block_delta":
			if ev.Delta.Type == "text_delta" && ev.Delta.Text != "" {
				return Event{Type: "token", Content: ev.Delta.Text}, nil
			}
		case "message_delta":
			s.stop = ev.Delta.StopReason
			s.usage.CompletionTokens = ev.Usage.OutputTokens
		case "message_stop":
			s.finished = true
			s.usage.TotalTokens = s.usage.PromptTokens + s.usage.CompletionTokens
			return Event{Type: "done", Usage: s.usage, FinishReason: s.stop}, nil
		case "error":
			return Event{}, fmt.Errorf("Anthropic streaming error: %s", ev.Error.Message)
		}
	}
}

func (s *anthropicStream) Close() error { return s.sse.Close() }
