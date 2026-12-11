package llm

import (
	"time"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// NewProvider builds the provider named by DEFAULT_LLM_PROVIDER, with the
// same key checks and messages as the Python provider factory.
func NewProvider(cfg *utils.Config) (Provider, error) {
	temp := cfg.LLMTemperature
	base := spec{dialect: chatCompletions, model: cfg.LLMModel, maxTokens: cfg.LLMMaxTokens,
		timeout: time.Duration(cfg.LLMTimeoutSeconds) * time.Second, temperature: &temp}
	switch cfg.LLMProvider {
	case "openai":
		if cfg.OpenAIAPIKey == "" {
			return nil, &ConfigError{"OPENAI_API_KEY is not set."}
		}
		base.label, base.apiKey, base.baseURL = "openai", cfg.OpenAIAPIKey, cfg.OpenAIAPIBase
	case "openrouter":
		if cfg.OpenRouterAPIKey == "" {
			return nil, &ConfigError{"OPENROUTER_API_KEY is not set."}
		}
		base.dialect, base.label, base.apiKey, base.baseURL = openRouter, "openrouter", cfg.OpenRouterAPIKey, cfg.OpenRouterAPIBase
		base.options = openRouterRouting(cfg.OpenRouterProviderOrder, cfg.OpenRouterAllowFallbacks, cfg.OpenRouterRequireProvider)
	case "gemini":
		if cfg.GeminiAPIKey == "" {
			return nil, &ConfigError{"GEMINI_API_KEY is not set."}
		}
		base.label, base.apiKey, base.baseURL = "gemini", cfg.GeminiAPIKey, cfg.GeminiAPIBase
	case "anthropic":
		if cfg.AnthropicAPIKey == "" {
			return nil, &ConfigError{"ANTHROPIC_API_KEY is not set."}
		}
		base.dialect, base.label, base.apiKey, base.temperature = anthropicMessages, "anthropic", cfg.AnthropicAPIKey, nil
	case "custom":
		if cfg.CustomLLMBaseURL == "" {
			return nil, &ConfigError{"CUSTOM_LLM_BASE_URL is not set."}
		}
		key := cfg.CustomLLMAPIKey
		if key == "" {
			key = "custom"
		}
		base.label, base.apiKey, base.baseURL = "custom", key, cfg.CustomLLMBaseURL
	default:
		return nil, &ConfigError{"Unknown provider: '" + cfg.LLMProvider + "'. Valid: openai | openrouter | gemini | anthropic | custom"}
	}
	return newProvider(base)
}

// openRouterRouting is the request's "provider" object, sent only when
// OPENROUTER_PROVIDER_ORDER names providers, as the Python provider did.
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
