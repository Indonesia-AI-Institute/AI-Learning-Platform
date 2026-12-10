package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// SchedulerRunRepository is the scheduler's run log (SC-4).
type SchedulerRunRepository interface {
	// Start records a run as running and returns its id.
	Start(ctx context.Context, job string, at time.Time) (uuid.UUID, error)
	// Finish sets how a started run ended.
	Finish(ctx context.Context, id uuid.UUID, status string, found, enqueued int, errText *string, at time.Time) error
	// Paused records a tick a pause flag skipped (SC-7).
	Paused(ctx context.Context, job string, at time.Time) error
	// ConsecutiveFailures is how many of the job's latest finished runs
	// failed in a row (SC-5), counted up to model.SchedulerAlertAfter.
	ConsecutiveFailures(ctx context.Context, job string) (int, error)
}

type schedulerRunRepository struct{ db *gorm.DB }

func NewSchedulerRunRepository(db *gorm.DB) SchedulerRunRepository {
	return &schedulerRunRepository{db: db}
}

func (r *schedulerRunRepository) Start(ctx context.Context, job string, at time.Time) (uuid.UUID, error) {
	run := model.SchedulerRun{ID: uuid.New(), JobName: job, StartedAt: at, Status: model.RunRunning}
	return run.ID, r.db.WithContext(ctx).Create(&run).Error
}

func (r *schedulerRunRepository) Finish(ctx context.Context, id uuid.UUID, status string, found, enqueued int, errText *string, at time.Time) error {
	return r.db.WithContext(ctx).Model(&model.SchedulerRun{}).Where("id = ?", id).Updates(map[string]any{
		"status": status, "items_found": found, "items_enqueued": enqueued, "error": errText, "finished_at": at,
	}).Error
}

func (r *schedulerRunRepository) Paused(ctx context.Context, job string, at time.Time) error {
	run := model.SchedulerRun{ID: uuid.New(), JobName: job, StartedAt: at, FinishedAt: &at, Status: model.RunPaused}
	return r.db.WithContext(ctx).Create(&run).Error
}

func (r *schedulerRunRepository) ConsecutiveFailures(ctx context.Context, job string) (int, error) {
	var statuses []string
	err := r.db.WithContext(ctx).Model(&model.SchedulerRun{}).
		Where("job_name = ? AND status IN ?", job, []string{model.RunSucceeded, model.RunFailed}).
		Order("started_at DESC").Limit(model.SchedulerAlertAfter).Pluck("status", &statuses).Error
	if err != nil {
		return 0, err
	}
	return model.LeadingFailures(statuses), nil
}
