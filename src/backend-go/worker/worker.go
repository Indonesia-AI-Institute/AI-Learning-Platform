// Package worker runs queued jobs (PRD p.9, ARCH-W): the `worker` command.
// Each task type has one handler here; the scheduler and the API only
// enqueue.
package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
)

// Sweeper deletes task images nobody saved (D-012 E-4).
type Sweeper interface {
	Sweep(ctx context.Context) (int, error)
}

// TaskEnder locks an ended task's chats (E-3, E-4).
type TaskEnder interface {
	Process(ctx context.Context, taskID uuid.UUID) (int, error)
}

// Classifier runs the classify_chat job (PRD p.27, WP-6); lastTry says
// no retry is left, so a failure is stored rather than returned.
type Classifier interface {
	Classify(ctx context.Context, chatID uuid.UUID, lastTry bool) error
}

// EssayGrader runs the grade_essay job (PRD p.17, WP-7); lastTry as for
// Classifier.
type EssayGrader interface {
	Grade(ctx context.Context, answerID uuid.UUID, lastTry bool) error
}

// isLastTry is whether Asynq will not retry this run: the retries done
// have reached the task's maximum. Outside a worker it is false.
var isLastTry = func(ctx context.Context) bool {
	retried, ok := asynq.GetRetryCount(ctx)
	max, ok2 := asynq.GetMaxRetry(ctx)
	return ok && ok2 && retried >= max
}

// NewMux registers the handler of every task type the worker runs.
func NewMux(images Sweeper, ends TaskEnder, icap Classifier, essays EssayGrader) *asynq.ServeMux {
	mux := asynq.NewServeMux()
	mux.HandleFunc(queue.TypePing, handlePing)
	mux.HandleFunc(queue.TypeClassifyChat, func(ctx context.Context, t *asynq.Task) error {
		var p queue.ClassifyChat
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("classify_chat payload: %v: %w", err, asynq.SkipRetry)
		}
		return icap.Classify(ctx, p.ChatID, isLastTry(ctx))
	})
	mux.HandleFunc(queue.TypeGradeEssay, func(ctx context.Context, t *asynq.Task) error {
		var p queue.GradeEssay
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("grade_essay payload: %v: %w", err, asynq.SkipRetry)
		}
		return essays.Grade(ctx, p.AnswerID, isLastTry(ctx))
	})
	mux.HandleFunc(queue.TypeTaskEnd, func(ctx context.Context, t *asynq.Task) error {
		var p queue.TaskEnd
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			// A payload that does not decode never will: do not retry it.
			return fmt.Errorf("task:end payload: %v: %w", err, asynq.SkipRetry)
		}
		n, err := ends.Process(ctx, p.TaskID)
		if err != nil {
			return err
		}
		log.Info().Str("task_id", p.TaskID.String()).Int("chats_locked", n).Msg("task_end.processed")
		return nil
	})
	mux.HandleFunc(queue.TypeTaskImageSweep, func(ctx context.Context, _ *asynq.Task) error {
		n, err := images.Sweep(ctx)
		if err != nil {
			return err
		}
		log.Info().Int("deleted", n).Msg("task_image.swept")
		return nil
	})
	return mux
}

// handlePing is the test job: it proves a task goes from the queue to a
// worker and back, by writing "pong" as its result.
func handlePing(_ context.Context, t *asynq.Task) error {
	log.Info().Str("source", t.Headers()["source"]).Msg("system.ping")
	if w := t.ResultWriter(); w != nil {
		_, err := w.Write([]byte("pong"))
		return err
	}
	return nil
}

// Config is the worker's tuning.
type Config struct {
	Concurrency     int
	ShutdownTimeout time.Duration
}

// NewServer serves the worker queues by weight.
func NewServer(rdb redis.UniversalClient, cfg Config) *asynq.Server {
	return asynq.NewServerFromRedisClient(rdb, asynq.Config{
		Concurrency:     cfg.Concurrency,
		Queues:          queue.WorkerQueues,
		ShutdownTimeout: cfg.ShutdownTimeout,
		Logger:          queue.NewLogger("worker"),
		ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, t *asynq.Task, err error) {
			retried, _ := asynq.GetRetryCount(ctx)
			log.Error().Err(err).Str("type", t.Type()).Int("retried", retried).Msg("job.failed")
		}),
	})
}

// Run serves until ctx ends, then stops gracefully: running jobs get
// ShutdownTimeout to finish, and the rest go back to the queue.
func Run(ctx context.Context, srv *asynq.Server, mux *asynq.ServeMux) error {
	if err := srv.Start(mux); err != nil {
		return err
	}
	log.Info().Interface("queues", queue.WorkerQueues).Msg("worker started")
	<-ctx.Done()
	srv.Shutdown()
	log.Info().Msg("worker stopped")
	return nil
}
