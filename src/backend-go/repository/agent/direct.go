package agent

import (
	"context"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

// DirectTutor answers in a single pass with the direct_tutor prompt.
type DirectTutor struct {
	cfg config
	llm *llm.Service
}

func NewDirectTutor(svc *llm.Service) (*DirectTutor, error) {
	cfg, err := loadConfig("direct_tutor")
	if err != nil {
		return nil, err
	}
	return &DirectTutor{cfg: cfg, llm: svc}, nil
}

func (a *DirectTutor) Generate(ctx context.Context, msgs []llm.Message) (*llm.Response, error) {
	return a.llm.Generate(ctx, injectSystemPrompt(msgs, a.cfg.SystemPrompt), llm.Params{})
}

func (a *DirectTutor) OpenStream(ctx context.Context, msgs []llm.Message) (llm.Stream, error) {
	return a.llm.OpenStream(ctx, injectSystemPrompt(msgs, a.cfg.SystemPrompt), llm.Params{})
}

func (a *DirectTutor) GenerateTools(ctx context.Context, msgs []llm.Message, tools []llm.Tool) (*llm.Response, error) {
	return a.llm.Generate(ctx, injectSystemPrompt(msgs, a.cfg.SystemPrompt), llm.Params{Tools: tools})
}

// WithPrompt is this agent with a task's tutor-agent prompt in place of the
// YAML one; same model settings. The prompt still goes in through
// injectSystemPrompt, first, like any agent's.
func (a *DirectTutor) WithPrompt(prompt string) Agent {
	c := *a
	c.cfg.SystemPrompt = prompt
	return &c
}
