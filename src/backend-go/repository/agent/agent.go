// Package agent holds the tutoring agents. Each wraps the LLM service with
// its own system prompt and model parameters, loaded from the same YAML
// files as the Python agents (copied into prompts/ and embedded).
package agent

import (
	"context"
	"embed"
	"fmt"

	"gopkg.in/yaml.v3"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

//go:embed prompts/*.yaml
var promptFiles embed.FS

type Agent interface {
	Generate(ctx context.Context, msgs []llm.Message) (*llm.Response, error)
	OpenStream(ctx context.Context, msgs []llm.Message) (llm.Stream, error)
}

type config struct {
	ModelConfig struct {
		Temperature *float64 `yaml:"temperature"`
		MaxTokens   *int     `yaml:"max_tokens"`
	} `yaml:"model_config"`
	Behavior struct {
		MaxIterations *int `yaml:"max_iterations"`
	} `yaml:"behavior"`
	SystemPrompt string            `yaml:"system_prompt"`
	Prompts      map[string]string `yaml:"prompts"`
}

func loadConfig(name string) (config, error) {
	var c config
	raw, err := promptFiles.ReadFile("prompts/" + name + ".yaml")
	if err != nil {
		return c, fmt.Errorf("agent config not found: %s", name)
	}
	if err := yaml.Unmarshal(raw, &c); err != nil {
		return c, fmt.Errorf("agent config %s: %w", name, err)
	}
	return c, nil
}

// params are the agent's model settings. top_p is in the YAML too, but no
// provider sends it, here or in the Python backend.
func (c config) params() llm.Params {
	return llm.Params{Temperature: c.ModelConfig.Temperature, MaxTokens: c.ModelConfig.MaxTokens}
}

// injectSystemPrompt always puts the agent's own prompt first, whatever
// the caller sent, so a client-supplied system message can add to the
// tutor's instructions but never replace them. It is the only place
// agents add their prompt; do not reimplement it per agent.
func injectSystemPrompt(msgs []llm.Message, prompt string) []llm.Message {
	return append([]llm.Message{{Role: "system", Content: prompt}}, msgs...)
}

// Registry resolves agents by id, like the Python AgentRegistry.
type Registry struct{ agents map[string]Agent }

func NewRegistry(svc *llm.Service) (*Registry, error) {
	direct, err := NewDirectTutor(svc)
	if err != nil {
		return nil, err
	}
	socratic, err := NewSocraticTutor(svc)
	if err != nil {
		return nil, err
	}
	return &Registry{agents: map[string]Agent{"direct_tutor": direct, "socratic_tutor": socratic}}, nil
}

func (r *Registry) Get(id string) (Agent, error) {
	a, ok := r.agents[id]
	if !ok {
		return nil, fmt.Errorf("Invalid agent_id: %s", id)
	}
	return a, nil
}

// Prompted is an agent whose system prompt can be supplied per chat, from
// the task's tutor agent.
type Prompted interface {
	WithPrompt(prompt string) Agent
}
