package agent

import (
	"context"
	"strings"
	"unicode"

	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

const classifierSystemPrompt = `You are a prompt classification system for an AI learning platform.

Your task is to classify a student's message into one or more of these categories:

- direct_answer: Student wants a direct answer without explanation ("Give me the answer", "What is X?", "Tell me the result")
- explanation: Student wants concept explanation ("Explain", "What does X mean?", "Why is X?")
- step_by_step: Student wants step-by-step guidance ("How to solve", "Walk me through", "Show the steps")
- example: Student wants an example ("Give me an example", "Show similar case", "Can you illustrate?")
- rewrite: Student wants their work rewritten or improved ("Rewrite this", "Fix my answer", "Improve my text")
- feedback: Student wants feedback on their work ("Check my answer", "Is this correct?", "Review my work")
- summary: Student wants a summary ("Summarize", "TL;DR", "Give me the key points")
- translation: Student wants translation ("Translate this", "In English:", "What is this in Indonesian?")
- brainstorm: Student wants ideas ("Give me ideas", "Brainstorm", "What are some options?")

Respond ONLY with a valid JSON object. No explanation, no markdown, no extra text.

Example output:
{"direct_answer": false, "explanation": true, "step_by_step": false, "example": false, "rewrite": false, "feedback": false, "summary": false, "translation": false, "brainstorm": false}
`

// Classifier sorts a student prompt into the nine categories with a
// separate LLM call, outside the chat's context. It runs alongside the
// chat response and never fails the chat: any error means "no category".
type Classifier struct{ llm *llm.Service }

func NewClassifier(svc *llm.Service) *Classifier { return &Classifier{llm: svc} }

func (c *Classifier) Classify(ctx context.Context, prompt string) model.ClassificationFlags {
	resp, err := c.llm.Generate(ctx, []llm.Message{
		{Role: "system", Content: classifierSystemPrompt},
		{Role: "user", Content: "Classify this student message:\n\n" + prompt},
	}, llm.Params{})
	if err != nil {
		log.Warn().Err(err).Msg("prompt_classifier.failed")
		return model.ClassificationFlags{}
	}
	if resp.Content == nil {
		return model.ClassificationFlags{}
	}
	flags, err := parseClassification(*resp.Content)
	if err != nil {
		log.Warn().Err(err).Msg("prompt_classifier.failed")
	}
	return flags
}

// parseClassification reads the model's JSON reply, tolerating a markdown
// code fence, and applies Python truthiness to each flag.
func parseClassification(content string) (model.ClassificationFlags, error) {
	raw := strings.TrimFunc(content, unicode.IsSpace)
	if strings.HasPrefix(raw, "```") {
		raw = strings.Split(raw, "```")[1]
		raw = strings.TrimPrefix(raw, "json")
		raw = strings.TrimFunc(raw, unicode.IsSpace)
	}
	v, err := utils.ParsePythonJSON(raw)
	if err != nil {
		return model.ClassificationFlags{}, err
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return model.ClassificationFlags{}, errNotObject
	}
	t := func(k string) bool { return utils.PyTruthy(obj[k]) }
	return model.ClassificationFlags{
		DirectAnswer: t("direct_answer"), Explanation: t("explanation"), StepByStep: t("step_by_step"),
		Example: t("example"), Rewrite: t("rewrite"), Feedback: t("feedback"), Summary: t("summary"),
		Translation: t("translation"), Brainstorm: t("brainstorm"),
	}, nil
}

type classifierError string

func (e classifierError) Error() string { return string(e) }

const errNotObject = classifierError("classifier reply is not a JSON object")
