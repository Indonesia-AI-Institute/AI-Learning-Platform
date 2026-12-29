// Package agent holds the tutoring agents. Each wraps the LLM service with
// its own system prompt and model parameters, loaded from the same YAML
// files as the Python agents (copied into prompts/ and embedded).
package agent

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"gopkg.in/yaml.v3"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

//go:embed prompts/*.yaml
var promptFiles embed.FS

type Agent interface {
	Generate(ctx context.Context, msgs []llm.Message) (*llm.Response, error)
	OpenStream(ctx context.Context, msgs []llm.Message) (llm.Stream, error)
}

// ToolUser is an agent that can be offered tools (the web tools, D-035):
// its answer may be tool calls instead of text. Its prompt goes first, as
// in every call (injectSystemPrompt).
type ToolUser interface {
	GenerateTools(ctx context.Context, msgs []llm.Message, tools []llm.Tool) (*llm.Response, error)
}

// config is an agent's YAML file. Temperature and max tokens are not in
// it: every tutor reply uses the Chat model's from Admin Settings (PRD P-4,
// D-027 Q-3).
type config struct {
	Behavior struct {
		MaxIterations *int `yaml:"max_iterations"`
	} `yaml:"behavior"`
	SystemPrompt string            `yaml:"system_prompt"`
	Prompts      map[string]string `yaml:"prompts"`
}

// loadConfig reads an agent's file, which is part of the binary: a file
// that is missing or not YAML is a mistake in the build, so it panics.
func loadConfig(files fs.FS, name string) config {
	var c config
	raw, err := fs.ReadFile(files, "prompts/"+name+".yaml")
	if err == nil {
		err = yaml.Unmarshal(raw, &c)
	}
	if err != nil {
		panic(fmt.Sprintf("agent config %s: %v", name, err))
	}
	return c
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

func NewRegistry(svc *llm.Service) *Registry {
	return &Registry{agents: map[string]Agent{"direct_tutor": NewDirectTutor(svc), "socratic_tutor": NewSocraticTutor(svc)}}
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
