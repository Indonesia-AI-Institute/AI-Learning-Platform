package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

// The background AI jobs (ICAP classification, WP-6; essay grading, WP-7)
// share this: one call on the job's target from Admin Settings
// (`AISettingsService.JobTarget`, D-027), a JSON reply decoded into a
// struct, and a clear line between output the model got wrong (retried)
// and a missing configuration (not retried, the sweep tries later).

// JobTargets is AISettingsService.JobTarget: the target, prompt text and
// prompt version of a job kind (model.PromptICAP or model.PromptEssay).
type JobTargets func(ctx context.Context, kind string) (llm.Target, string, int, error)

// JobCaller sends the messages to the target and returns the reply text.
type JobCaller func(ctx context.Context, t llm.Target, msgs []llm.Message) (string, error)

// NewJobCaller calls the target through Go LiteLLM (D-023).
func NewJobCaller(o llm.Options) JobCaller {
	return func(ctx context.Context, t llm.Target, msgs []llm.Message) (string, error) {
		p, err := llm.NewTargetProvider(t, o)
		if err != nil {
			return "", err
		}
		resp, err := p.Generate(ctx, msgs, llm.Params{})
		if err != nil {
			return "", err
		}
		if resp.Content == nil {
			return "", nil
		}
		return *resp.Content, nil
	}
}

// jobSaveTime is what a job keeps of its timeout to save the outcome. At
// the timeout Asynq gives up on the job, and on the last try it archives
// it: the item would stay Pending with nothing stored.
const jobSaveTime = 15 * time.Second

// callContext is ctx for the job's AI calls: it ends jobSaveTime earlier.
func callContext(ctx context.Context) (context.Context, context.CancelFunc) {
	end, ok := ctx.Deadline()
	if !ok {
		return context.WithCancel(ctx)
	}
	return context.WithDeadline(ctx, end.Add(-jobSaveTime))
}

// ErrInvalidOutput is a reply that is not the JSON the job asked for.
var ErrInvalidOutput = errors.New("the model's reply is not the expected JSON")

func invalidOutput(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidOutput, fmt.Sprintf(format, a...))
}

// decodeJobJSON reads the object in a model's reply into v. It accepts a
// ```json fence and text around the object, since models add both.
func decodeJobJSON(reply string, v any) error {
	raw := strings.TrimFunc(reply, unicode.IsSpace)
	start, end := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if start < 0 || end < start {
		return invalidOutput("no JSON object")
	}
	if err := json.Unmarshal([]byte(raw[start:end+1]), v); err != nil {
		return invalidOutput("%v", err)
	}
	return nil
}

// isConfigError is a job that cannot run until an Admin sets its model.
func isConfigError(err error) bool {
	var ce *llm.ConfigError
	return errors.As(err, &ce)
}

// cutText trims s and keeps at most n characters.
func cutText(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > n {
		return strings.TrimSpace(string(r[:n]))
	}
	return s
}
