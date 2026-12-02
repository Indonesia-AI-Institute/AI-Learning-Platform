package llm

import (
	"time"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// NewProvider builds the provider named by DEFAULT_LLM_PROVIDER, with the
// same key checks and messages as the Python provider factory.
func NewProvider(cfg *utils.Config) (Provider, error) {
	timeout := time.Duration(cfg.LLMTimeoutSeconds) * time.Second
	base := openAICompatible{
		model: cfg.LLMModel, temperature: cfg.LLMTemperature, maxTokens: cfg.LLMMaxTokens, timeout: timeout,
	}
	switch cfg.LLMProvider {
	case "openai":
		if cfg.OpenAIAPIKey == "" {
			return nil, &ConfigError{"OPENAI_API_KEY is not set."}
		}
		base.label, base.apiKey, base.baseURL = "openai", cfg.OpenAIAPIKey, cfg.OpenAIAPIBase
		return newOpenAICompatible(base), nil
	case "openrouter":
		if cfg.OpenRouterAPIKey == "" {
			return nil, &ConfigError{"OPENROUTER_API_KEY is not set."}
		}
		base.label, base.apiKey, base.baseURL = "openrouter", cfg.OpenRouterAPIKey, cfg.OpenRouterAPIBase
		base.providerOrder = cfg.OpenRouterProviderOrder
		base.allowFallbacks = cfg.OpenRouterAllowFallbacks
		base.requireParameters = cfg.OpenRouterRequireProvider
		return newOpenAICompatible(base), nil
	case "gemini":
		if cfg.GeminiAPIKey == "" {
			return nil, &ConfigError{"GEMINI_API_KEY is not set."}
		}
		base.label, base.apiKey, base.baseURL = "gemini", cfg.GeminiAPIKey, cfg.GeminiAPIBase
		return newOpenAICompatible(base), nil
	case "anthropic":
		if cfg.AnthropicAPIKey == "" {
			return nil, &ConfigError{"ANTHROPIC_API_KEY is not set."}
		}
		return newAnthropic(cfg.AnthropicAPIKey, cfg.LLMModel, cfg.LLMMaxTokens, timeout), nil
	case "custom":
		if cfg.CustomLLMBaseURL == "" {
			return nil, &ConfigError{"CUSTOM_LLM_BASE_URL is not set."}
		}
		key := cfg.CustomLLMAPIKey
		if key == "" {
			key = "custom"
		}
		base.label, base.apiKey, base.baseURL = "custom", key, cfg.CustomLLMBaseURL
		return newOpenAICompatible(base), nil
	}
	return nil, &ConfigError{"Unknown provider: '" + cfg.LLMProvider + "'. Valid: openai | openrouter | gemini | anthropic | custom"}
}
