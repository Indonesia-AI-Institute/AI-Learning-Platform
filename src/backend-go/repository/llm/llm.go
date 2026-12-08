// Package llm talks to the configured model provider. Like the Python
// backend's LLMService, the provider is chosen by DEFAULT_LLM_PROVIDER and
// every call is checked against the banlist first.
package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	// Images go with the text to a multimodal model (task images, PRD
	// p.26). Only user turns carry them; each provider writes them in its
	// own format.
	Images []Image `json:"-"`
}

// Image is a picture sent inline (base64): the providers cannot reach
// the private storage bucket.
type Image struct {
	ContentType string
	Data        []byte
}

func (i Image) dataURL() string {
	return "data:" + i.ContentType + ";base64," + base64.StdEncoding.EncodeToString(i.Data)
}

// MarshalJSON writes the OpenAI chat format, which OpenRouter, Gemini's
// OpenAI endpoint and custom OpenAI-compatible servers share: plain text
// content, or a list of parts when there are images.
func (m Message) MarshalJSON() ([]byte, error) {
	if len(m.Images) == 0 {
		return json.Marshal(struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		}{m.Role, m.Content})
	}
	parts := []map[string]any{{"type": "text", "text": m.Content}}
	for _, img := range m.Images {
		parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]string{"url": img.dataURL()}})
	}
	return json.Marshal(map[string]any{"role": m.Role, "content": parts})
}

// Params override the provider defaults (DEFAULT_TEMPERATURE,
// DEFAULT_MAX_TOKENS) when set.
type Params struct {
	Temperature *float64
	MaxTokens   *int
}

type Usage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

type Response struct {
	// Content is nil when the provider returned no text.
	Content      *string
	Usage        *Usage
	FinishReason *string
}

// Event is one item of a stream: "start" (Model and Provider set), "token"
// (Content set) or "done" (Usage and FinishReason set).
type Event struct {
	Type         string
	Content      string
	Model        string
	Provider     string
	Usage        Usage
	FinishReason *string
}

// Stream yields events; Recv returns io.EOF after the "done" event.
type Stream interface {
	Recv() (Event, error)
	Close() error
}

type Provider interface {
	Generate(ctx context.Context, msgs []Message, p Params) (*Response, error)
	// OpenStream returns once the provider has accepted the request, so an
	// error here can still be reported as an HTTP status.
	OpenStream(ctx context.Context, msgs []Message, p Params) (Stream, error)
}

// BannedError is the banlist refusing a prompt. Its message is the Python
// backend's, which formats the matched keywords as a Python list.
type BannedError struct{ Keywords []string }

func (e *BannedError) Error() string {
	return "Prompt contains banned keyword: " + utils.PyReprList(e.Keywords)
}

// ConfigError is a provider that cannot be used as configured.
type ConfigError struct{ Msg string }

func (e *ConfigError) Error() string { return e.Msg }

// APIError is an error response from the provider.
type APIError struct {
	Provider string
	Status   int
	Body     string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s API error: HTTP %d: %s", e.Provider, e.Status, e.Body)
}

func IsBanned(err error) (*BannedError, bool) {
	var b *BannedError
	ok := errors.As(err, &b)
	return b, ok
}
