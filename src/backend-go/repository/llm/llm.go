// Package llm talks to the model providers. The connection and model of
// each job come from Admin Settings (PRD P-1..P-5, D-027), and every call
// is checked against the banlist first.
package llm

import (
	"context"
	"errors"
	"fmt"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	// Images go with the text to a multimodal model (task images, PRD
	// p.26, D-012). Only user turns carry them; litellm writes them in each
	// provider's format (provider.go).
	Images []Image `json:"-"`
	// ToolCalls are an assistant turn's calls to the tutor's web tools
	// (D-035); ToolCallID is the call a "tool" turn answers.
	ToolCalls  []ToolCall `json:"-"`
	ToolCallID string     `json:"-"`
}

// Tool is a function the model may call. Parameters is its JSON Schema.
type Tool struct {
	Name        string
	Description string
	Parameters  map[string]any
}

// ToolCall is one call the model made. Arguments is the JSON it wrote,
// which may not be valid.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
	// state is the provider's own data for the call (such as Gemini's
	// thought signature), sent back with it unchanged.
	state any
}

// Image is a picture sent inline (base64): the providers cannot reach
// the private storage bucket.
type Image struct {
	ContentType string
	Data        []byte
}

// Params override the target's temperature and max tokens when set.
type Params struct {
	Temperature *float64
	MaxTokens   *int
	// Tools are offered to the model, which may answer with ToolCalls.
	Tools []Tool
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
	ToolCalls    []ToolCall
	// Model and Provider name what answered, as a stream's "start" does.
	Model    string
	Provider string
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
