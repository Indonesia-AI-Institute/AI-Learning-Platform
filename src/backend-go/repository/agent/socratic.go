package agent

import (
	"context"
	"regexp"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

// SocraticTutor guides with questions for a few turns, then explains. It
// is registered but, as in the Python backend, no route uses it yet.
type SocraticTutor struct {
	cfg config
	llm *llm.Service
}

func NewSocraticTutor(svc *llm.Service) (*SocraticTutor, error) {
	cfg, err := loadConfig("socratic_tutor")
	if err != nil {
		return nil, err
	}
	return &SocraticTutor{cfg: cfg, llm: svc}, nil
}

var (
	levelRe  = regexp.MustCompile(`UNDERSTANDING_LEVEL:\s*(LOW|MEDIUM|HIGH)`)
	actionRe = regexp.MustCompile(`NEXT_ACTION:\s*(QUESTION|HINT|FINALIZE)`)
)

// parseReflection reads the reflection reply; it defaults to QUESTION.
func parseReflection(text string) (level, action string) {
	level, action = "LOW", "QUESTION"
	if m := levelRe.FindStringSubmatch(text); m != nil {
		level = m[1]
	}
	if m := actionRe.FindStringSubmatch(text); m != nil {
		action = m[1]
	}
	return level, action
}

func (a *SocraticTutor) maxIterations() int {
	if a.cfg.Behavior.MaxIterations != nil {
		return *a.cfg.Behavior.MaxIterations
	}
	return 3
}

// stage picks QUESTION, HINT or FINALIZE from the conversation so far.
func (a *SocraticTutor) stage(ctx context.Context, msgs []llm.Message) (string, error) {
	assistantTurns := 0
	for _, m := range msgs {
		if m.Role == "assistant" {
			assistantTurns++
		}
	}
	switch {
	case assistantTurns == 0:
		return "QUESTION", nil
	case assistantTurns >= a.maxIterations():
		return "FINALIZE", nil
	}
	temp, maxTokens := 0.0, 200
	resp, err := a.llm.Generate(ctx, injectSystemPrompt(msgs, a.cfg.Prompts["reflection_prompt"]),
		llm.Params{Temperature: &temp, MaxTokens: &maxTokens})
	if err != nil {
		return "", err
	}
	text := ""
	if resp.Content != nil {
		text = *resp.Content
	}
	_, action := parseReflection(text)
	return action, nil
}

func (a *SocraticTutor) promptFor(stage string) string {
	if stage == "FINALIZE" {
		return a.cfg.Prompts["finalization_prompt"]
	}
	return a.cfg.Prompts["system_role"]
}

func (a *SocraticTutor) Generate(ctx context.Context, msgs []llm.Message) (*llm.Response, error) {
	stage, err := a.stage(ctx, msgs)
	if err != nil {
		return nil, err
	}
	return a.llm.Generate(ctx, injectSystemPrompt(msgs, a.promptFor(stage)), a.cfg.params())
}

func (a *SocraticTutor) OpenStream(ctx context.Context, msgs []llm.Message) (llm.Stream, error) {
	stage, err := a.stage(ctx, msgs)
	if err != nil {
		return nil, err
	}
	return a.llm.OpenStream(ctx, injectSystemPrompt(msgs, a.promptFor(stage)), a.cfg.params())
}
