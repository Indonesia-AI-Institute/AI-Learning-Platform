package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

// A provider that never answers must not use up the job's whole timeout:
// Asynq archives a job that times out on its last try, and the outcome
// could no longer be saved. The call ends early enough to store Failed.
func TestJobsSaveBeforeTimeout(t *testing.T) {
	hang := func(ctx context.Context, _ llm.Target, _ []llm.Message) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}
	for _, tc := range []struct {
		name string
		run  func(ctx context.Context) (status, code string, err error)
		want string
		code string
	}{
		{"classify_chat", func(ctx context.Context) (string, string, error) {
			repo := &fakeICAPRepo{src: icapSource(model.ICAPPending, true)}
			err := NewICAPService(repo, icapTargets(nil), hang).Classify(ctx, uuid.New(), true)
			return string(repo.src.Chat.AIStatus), deref(repo.src.Chat.AIError), err
		}, string(model.ICAPFailed), model.ICAPErrProvider},
		{"grade_essay", func(ctx context.Context) (string, string, error) {
			repo := essayAttempt(nil, nil)
			err := NewEssayGradingService(repo, essayTargets(nil), hang).Grade(ctx, repo.answers[1].ID, true)
			return repo.answers[1].Status(), deref(repo.answers[1].AIError), err
		}, model.EssayFailed, model.EssayErrProvider},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), jobSaveTime+100*time.Millisecond)
			defer cancel()
			status, code, err := tc.run(ctx)
			if err != nil || status != tc.want || code != tc.code {
				t.Errorf("status %q, code %q, err %v; want %q, %q", status, code, err, tc.want, tc.code)
			}
			if ctx.Err() != nil {
				t.Error("the job used up its whole timeout")
			}
		})
	}
}
