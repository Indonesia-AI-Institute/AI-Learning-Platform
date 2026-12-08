package repository

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

type TaskRepository interface {
	Create(ctx context.Context, t *model.Task) error
	Get(ctx context.Context, id uuid.UUID) (*model.Task, error)
	// ListByClass is the class's tasks, newest first (PRD: no manual order).
	ListByClass(ctx context.Context, classID uuid.UUID, skip, limit int) ([]model.Task, error)
	// CountByAgent is how many tasks use the agent.
	CountByAgent(ctx context.Context, agentID uuid.UUID) (int64, error)
	Update(ctx context.Context, t *model.Task, fields map[string]any) error
	// Delete removes the task; the schema cascades to its sessions, their
	// messages, analytics and classifications.
	Delete(ctx context.Context, id uuid.UUID) error
}

type taskRepository struct{ db *gorm.DB }

func NewTaskRepository(db *gorm.DB) TaskRepository { return &taskRepository{db: db} }

// TaskOrder is newest first, the only order a class's tasks have.
const TaskOrder = "created_at DESC, id DESC"

func (r *taskRepository) Create(ctx context.Context, t *model.Task) error {
	if err := r.db.WithContext(ctx).Create(t).Error; err != nil {
		return err
	}
	fresh, err := r.Get(ctx, t.ID)
	if err == nil && fresh != nil {
		*t = *fresh
	}
	return err
}

func (r *taskRepository) Get(ctx context.Context, id uuid.UUID) (*model.Task, error) {
	return findOne[model.Task](r.db.WithContext(ctx).Where("id = ?", id))
}

func (r *taskRepository) ListByClass(ctx context.Context, classID uuid.UUID, skip, limit int) ([]model.Task, error) {
	var out []model.Task
	err := page(r.db.WithContext(ctx).Where("class_id = ?", classID).Order(TaskOrder), skip, limit).Find(&out).Error
	return out, err
}

func (r *taskRepository) CountByAgent(ctx context.Context, agentID uuid.UUID) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&model.Task{}).Where("agent_id = ?", agentID).Count(&n).Error
	return n, err
}

func (r *taskRepository) Update(ctx context.Context, t *model.Task, fields map[string]any) error {
	if err := r.db.WithContext(ctx).Model(&model.Task{}).Where("id = ?", t.ID).Updates(fields).Error; err != nil {
		return err
	}
	fresh, err := r.Get(ctx, t.ID)
	if err == nil && fresh != nil {
		*t = *fresh
	}
	return err
}

func (r *taskRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.Task{}).Error
}
