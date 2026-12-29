package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/voocel/litellm"
	"github.com/voocel/litellm/provider/anthropic"
	"github.com/voocel/litellm/provider/compat"
	"github.com/voocel/litellm/provider/openrouter"
	"github.com/voocel/litellm/retry"
)

// maxRetries: a 429 or 5xx is retried twice with backoff. A dropped
// connection or a 409 is not retried: the request may have reached the
// provider, and sending it again could bill twice (D-023 Q-2).
const maxRetries = 2

// dialect is the wire protocol a provider speaks.
type dialect int

const (
	// chatCompletions is OpenAI's Chat Completions, which OpenAI, Gemini
	// (through its OpenAI-compatible endpoint, the default Gemini base URL)
	// and any OpenAI-compatible server speak, through litellm's compat
	// provider.
	chatCompletions dialect = iota
	openRouter
	anthropicMessages
)

// spec is one configured provider.
type spec struct {
	dialect   dialect
	label     string // the connection's protocol, reported in events and errors
	model     string
	apiKey    string
	baseURL   string
	maxTokens int
	timeout   time.Duration
	// temperature is the default sent when a call sets none; nil sends
	// none.
	temperature *float64
	// options are copied into the request body as they are (OpenRouter's
	// provider routing).
	options map[string]any
}

// provider runs every call through a litellm client (PRD p.9, D-023).
// litellm owns the vendor protocols, SSE parsing and retries; this keeps
// the package's own types, events and error wording, which the rest of
// the service relies on, so a later swap touches this file only.
type provider struct {
	s       spec
	vendor  vendorClient
	client  *litellm.Client
	options litellm.ProviderOptions
}

// vendorClient is a litellm provider that can also list its models, which
// is the connection test (ListModels).
type vendorClient interface {
	litellm.Provider
	litellm.ModelLister
}

func newProvider(s spec) (*provider, error) {
	httpClient := retry.NewHTTPClient(newHTTPClient(s.timeout), &retry.Policy{
		MaxAttempts:   maxRetries + 1,
		InitialDelay:  500 * time.Millisecond,
		MaxDelay:      8 * time.Second,
		Multiplier:    2,
		MaxRetryAfter: time.Minute,
	})
	var (
		vendor vendorClient
		err    error
	)
	switch s.dialect {
	case anthropicMessages:
		vendor, err = anthropic.New(anthropic.Config{Name: s.label, APIKey: s.apiKey, BaseURL: s.baseURL, HTTPClient: httpClient})
	case openRouter:
		vendor, err = openrouter.New(openrouter.Config{Name: s.label, APIKey: s.apiKey, BaseURL: s.baseURL, HTTPClient: httpClient})
	default:
		vendor, err = compat.New(compat.Config{Name: s.label, APIKey: s.apiKey, BaseURL: s.baseURL, HTTPClient: httpClient})
	}
	if err != nil {
		return nil, &ConfigError{Msg: s.label + " provider: " + err.Error()}
	}
	client, err := litellm.New(vendor, litellm.WithStreamIdleTimeout(s.timeout))
	if err != nil {
		return nil, &ConfigError{Msg: s.label + " provider: " + err.Error()}
	}
	p := &provider{s: s, vendor: vendor, client: client}
	if len(s.options) > 0 {
		if p.options, err = litellm.NewProviderOptions(s.options); err != nil {
			return nil, &ConfigError{Msg: s.label + " provider options: " + err.Error()}
		}
	}
	return p, nil
}

// newHTTPClient bounds each connection step by the timeout, like the SDKs'
// connect and read timeouts; the body of a stream is bounded by the idle
// timeout instead, so a long reply is not cut off.
func newHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: timeout}).DialContext,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
	}}
}

func (p *provider) request(msgs []Message, params Params) litellm.Request {
	req := litellm.Request{Model: p.s.model, Temperature: p.s.temperature, ProviderOptions: p.options}
	// Zero means unset: the vendor's default applies.
	if p.s.maxTokens > 0 {
		maxTokens := p.s.maxTokens
		req.MaxTokens = &maxTokens
	}
	if params.Temperature != nil {
		req.Temperature = params.Temperature
	}
	if params.MaxTokens != nil {
		req.MaxTokens = params.MaxTokens
	}
	if p.s.dialect == anthropicMessages {
		req.Messages = joinSystem(msgs)
	} else {
		req.Messages = convert(msgs)
	}
	for _, t := range params.Tools {
		schema, err := litellm.SchemaFrom(t.Parameters)
		if err != nil {
			continue
		}
		req.Tools = append(req.Tools, litellm.Tool{Name: t.Name, Description: t.Description, Parameters: schema})
	}
	if len(req.Tools) > 0 {
		req.ToolChoice = &litellm.ToolChoice{Mode: litellm.ToolChoiceAuto}
	}
	return req
}

func convert(msgs []Message) []litellm.Message {
	out := make([]litellm.Message, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, message(m, false))
	}
	return out
}

// message converts one turn. A user turn with images (task images, D-012)
// becomes text plus inline image blocks; litellm writes them as
// `image_url` data URLs for Chat Completions and as base64 sources for
// Anthropic, which wants the images first.
func message(m Message, imagesFirst bool) litellm.Message {
	switch m.Role {
	case "system":
		return litellm.System(m.Content)
	case "tool":
		return litellm.ToolResultText(m.ToolCallID, m.Content)
	case "assistant":
		if len(m.ToolCalls) == 0 {
			return litellm.AssistantText(m.Content)
		}
		var blocks []litellm.Block
		if m.Content != "" {
			blocks = append(blocks, litellm.Text(m.Content))
		}
		for _, c := range m.ToolCalls {
			b := litellm.ToolUseBlock{ID: c.ID, Name: c.Name, Arguments: c.Arguments}
			if st, ok := c.state.(*litellm.ProviderState); ok {
				b.State = st
			}
			blocks = append(blocks, b)
		}
		return litellm.Assistant(blocks...)
	}
	if len(m.Images) == 0 {
		return litellm.UserText(m.Content)
	}
	images := make([]litellm.Block, 0, len(m.Images))
	for _, img := range m.Images {
		images = append(images, litellm.ImageBlock{Data: img.Data, MIME: img.ContentType})
	}
	if imagesFirst {
		return litellm.User(append(images, litellm.Text(m.Content))...)
	}
	return litellm.User(append([]litellm.Block{litellm.Text(m.Content)}, images...)...)
}

// joinSystem sends every system message as one leading system prompt,
// joined in order: Anthropic takes one system prompt, and keeping only the
// last would let a request's system_prompt replace the tutor's own.
func joinSystem(msgs []Message) []litellm.Message {
	var system []string
	out := make([]litellm.Message, 0, len(msgs)+1)
	for _, m := range msgs {
		if m.Role == "system" {
			system = append(system, m.Content)
			continue
		}
		out = append(out, message(m, true))
	}
	if s := strings.Join(system, "\n\n"); s != "" {
		out = append([]litellm.Message{litellm.System(s)}, out...)
	}
	return out
}

// apiError keeps an HTTP failure as *APIError, the type callers check, and
// any other failure as it is.
func (p *provider) apiError(err error) error {
	var le *litellm.Error
	if errors.As(err, &le) && le.StatusCode > 0 {
		return &APIError{Provider: p.s.label, Status: le.StatusCode, Body: le.Message}
	}
	return err
}

func (p *provider) Generate(ctx context.Context, msgs []Message, params Params) (*Response, error) {
	ctx, cancel := context.WithTimeout(ctx, p.s.timeout*time.Duration(maxRetries+1))
	defer cancel()
	resp, err := p.client.Chat(ctx, p.request(msgs, params))
	if err != nil {
		return nil, fmt.Errorf("%s generate error: %w", p.s.label, p.apiError(err))
	}
	out := &Response{Model: p.s.model, Provider: p.s.label}
	for _, c := range resp.ToolCalls() {
		out.ToolCalls = append(out.ToolCalls, ToolCall{ID: c.ID, Name: c.Name, Arguments: c.Arguments, state: c.State})
	}
	// Content stays nil when the reply carries no text, as a null content
	// did before.
	for _, b := range resp.Blocks {
		if _, ok := b.(litellm.TextBlock); ok {
			text := resp.Text()
			out.Content = &text
			break
		}
	}
	if u := resp.Usage; u.InputTokens != 0 || u.OutputTokens != 0 {
		out.Usage = &Usage{u.InputTokens, u.OutputTokens, u.InputTokens + u.OutputTokens}
	}
	if resp.FinishReasonRaw != "" {
		reason := resp.FinishReasonRaw
		out.FinishReason = &reason
	}
	return out, nil
}

func (p *provider) OpenStream(ctx context.Context, msgs []Message, params Params) (Stream, error) {
	ctx, cancel := context.WithCancel(ctx)
	st, err := p.client.Stream(ctx, p.request(msgs, params))
	if err != nil {
		cancel()
		return nil, fmt.Errorf("%s streaming error: %w", p.s.label, p.apiError(err))
	}
	return &stream{p: p, st: st, cancel: cancel}, nil
}

type stream struct {
	p        *provider
	st       litellm.Stream
	cancel   context.CancelFunc
	started  bool
	finished bool
	tokens   int
	usage    litellm.Usage
}

// Recv yields "start", then one "token" per text delta, then "done" with
// the provider's usage. A provider that reports none (some
// OpenAI-compatible servers ignore stream_options.include_usage) gets
// completion tokens counted as content chunks, as before.
func (s *stream) Recv() (Event, error) {
	if !s.started {
		s.started = true
		return Event{Type: "start", Model: s.p.s.model, Provider: s.p.s.label}, nil
	}
	if s.finished {
		return Event{}, io.EOF
	}
	for {
		ev, err := s.st.Next()
		if err != nil {
			return Event{}, fmt.Errorf("%s streaming error: %w", s.p.s.label, s.p.apiError(err))
		}
		switch e := ev.(type) {
		case litellm.TextDelta:
			if e.Text != "" {
				s.tokens++
				return Event{Type: "token", Content: e.Text}, nil
			}
		case litellm.UsageEvent:
			s.usage = e.Usage
		case litellm.DoneEvent:
			s.finished = true
			done := Event{Type: "done", Usage: Usage{0, s.tokens, s.tokens}}
			if in, out := s.usage.InputTokens, s.usage.OutputTokens; in != 0 || out != 0 {
				done.Usage = Usage{in, out, in + out}
			}
			if e.FinishReasonRaw != "" {
				reason := e.FinishReasonRaw
				done.FinishReason = &reason
			}
			return done, nil
		}
	}
}

func (s *stream) Close() error {
	defer s.cancel()
	return s.st.Close()
}
