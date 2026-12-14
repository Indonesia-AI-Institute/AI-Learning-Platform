package llm

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/voocel/litellm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// Connection types (PRD P-2): the values stored in ai_connections.type.
const (
	TypeOpenAI     = "openai"
	TypeGemini     = "gemini"
	TypeClaude     = "claude"
	TypeOpenRouter = "openrouter"
	TypeCompatible = "compatible"
)

// DefaultBaseURL is the address a connection of each type uses when the
// admin leaves Base URL empty. An OpenAI-compatible server has none.
var DefaultBaseURL = map[string]string{
	TypeOpenAI:     "https://api.openai.com/v1",
	TypeGemini:     "https://generativelanguage.googleapis.com/v1beta/openai",
	TypeClaude:     "https://api.anthropic.com",
	TypeOpenRouter: "https://openrouter.ai/api/v1",
	TypeCompatible: "",
}

// Target is one job's model on one connection, as Admin Settings chose
// them (PRD P-4, P-5; D-027).
type Target struct {
	Type    string
	APIKey  string
	BaseURL string
	Model   string
	// Temperature and MaxTokens are the defaults of every call on this
	// target; nil and zero send none.
	Temperature *float64
	MaxTokens   int
}

// Options are the server-wide settings that stay in .env.be: the request
// timeout and OpenRouter's provider routing.
type Options struct {
	Timeout           time.Duration
	OpenRouterRouting map[string]any
}

func OptionsFromConfig(cfg *utils.Config) Options {
	return Options{
		Timeout:           time.Duration(cfg.LLMTimeoutSeconds) * time.Second,
		OpenRouterRouting: openRouterRouting(cfg.OpenRouterProviderOrder, cfg.OpenRouterAllowFallbacks, cfg.OpenRouterRequireProvider),
	}
}

// NewTargetProvider builds the provider for a target. The label in events
// and errors is the protocol's, as before Settings existed.
func NewTargetProvider(t Target, o Options) (Provider, error) {
	return newTargetProvider(t, o)
}

func newTargetProvider(t Target, o Options) (*provider, error) {
	if t.Model == "" {
		return nil, &ConfigError{"No model is set for this job."}
	}
	base := t.BaseURL
	if base == "" {
		base = DefaultBaseURL[t.Type]
	}
	s := spec{dialect: chatCompletions, model: t.Model, apiKey: t.APIKey, baseURL: base,
		maxTokens: t.MaxTokens, timeout: o.Timeout, temperature: t.Temperature}
	if s.timeout <= 0 {
		s.timeout = 60 * time.Second
	}
	switch t.Type {
	case TypeOpenAI, TypeGemini:
		s.label = t.Type
	case TypeOpenRouter:
		s.dialect, s.label, s.options = openRouter, "openrouter", o.OpenRouterRouting
	case TypeClaude:
		s.dialect, s.label = anthropicMessages, "anthropic"
	case TypeCompatible:
		if base == "" {
			return nil, &ConfigError{"An OpenAI-compatible connection needs a base URL."}
		}
		s.label = "custom"
		// The compat client wants a key; a server without auth ignores it.
		if s.apiKey == "" {
			s.apiKey = "custom"
		}
	default:
		return nil, &ConfigError{"Unknown connection type: '" + t.Type + "'."}
	}
	return newProvider(s)
}

// ListModels is the connection test (PRD p.31, D-027 Q-5): it lists the
// provider's models, which proves the address and the key and spends no
// tokens. It returns how long the provider took to answer.
func ListModels(ctx context.Context, t Target, o Options) (time.Duration, error) {
	if t.Model == "" {
		t.Model = "test"
	}
	p, err := newTargetProvider(t, o)
	if err != nil {
		return 0, err
	}
	lister, ok := p.vendor.(litellm.ModelLister)
	if !ok {
		return 0, &ConfigError{"This connection type cannot be tested."}
	}
	ctx, cancel := context.WithTimeout(ctx, p.s.timeout)
	defer cancel()
	start := time.Now()
	_, err = lister.ListModels(ctx)
	return time.Since(start), err
}

// TestFailure is what the connection table shows for a failed test: a
// refused key, or the host that could not be reached (PRD p.31).
func TestFailure(err error, baseURL string) string {
	var le *litellm.Error
	if errors.As(err, &le) {
		if le.Type == litellm.ErrorTypeAuth || le.StatusCode == 401 || le.StatusCode == 403 {
			return "The provider refused the key."
		}
		if le.StatusCode > 0 {
			return "The provider answered HTTP " + strconv.Itoa(le.StatusCode) + "."
		}
	}
	var ce *ConfigError
	if errors.As(err, &ce) {
		return ce.Msg
	}
	return "Could not reach " + hostOf(baseURL) + "."
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return strings.TrimSpace(raw)
	}
	return u.Host
}

// openRouterRouting is the request's "provider" object, sent only when
// OPENROUTER_PROVIDER_ORDER names providers.
func openRouterRouting(order []string, allowFallbacks, requireParameters bool) map[string]any {
	if len(order) == 0 {
		return nil
	}
	routing := map[string]any{"order": order, "allow_fallbacks": allowFallbacks}
	if requireParameters {
		routing["require_parameters"] = true
	}
	return map[string]any{"provider": routing}
}

// EnvTarget is the provider .env.be configured before Admin Settings
// existed (DEFAULT_LLM_*), for the one-time import (D-027 Q-2). ok is
// false when .env.be names no usable provider.
func EnvTarget(cfg *utils.Config) (t Target, ok bool) {
	temp := cfg.LLMTemperature
	t = Target{Model: cfg.LLMModel, Temperature: &temp, MaxTokens: cfg.LLMMaxTokens}
	switch cfg.LLMProvider {
	case "openai":
		t.Type, t.APIKey, t.BaseURL = TypeOpenAI, cfg.OpenAIAPIKey, cfg.OpenAIAPIBase
	case "openrouter":
		t.Type, t.APIKey, t.BaseURL = TypeOpenRouter, cfg.OpenRouterAPIKey, cfg.OpenRouterAPIBase
	case "gemini":
		t.Type, t.APIKey, t.BaseURL = TypeGemini, cfg.GeminiAPIKey, cfg.GeminiAPIBase
	case "anthropic":
		t.Type, t.APIKey = TypeClaude, cfg.AnthropicAPIKey
	case "custom":
		t.Type, t.APIKey, t.BaseURL = TypeCompatible, cfg.CustomLLMAPIKey, cfg.CustomLLMBaseURL
		return t, t.BaseURL != "" && t.Model != ""
	default:
		return t, false
	}
	return t, t.APIKey != "" && t.Model != ""
}
