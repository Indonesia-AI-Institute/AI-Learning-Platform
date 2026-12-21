package repository

import (
	"context"
	"time"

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
	// UpdateIfUnchanged applies fields only while the stored updated_at is
	// still at; ok is false when someone saved the task in between (PRD
	// p.35 edit conflict, WP-13).
	UpdateIfUnchanged(ctx context.Context, t *model.Task, fields map[string]any, at time.Time) (ok bool, err error)
	// Delete removes the task; the schema cascades to its sessions, their
	// messages, analytics and classifications.
	Delete(ctx context.Context, id uuid.UUID) error
	// EndedUnprocessed is every task that has ended at now (E-1) and whose
	// chats are not yet locked (E-2), with its class.
	EndedUnprocessed(ctx context.Context, now time.Time) ([]TaskWithClass, error)
	// SetEndProcessed sets ended_processed_at (E-4), or clears it (E-5).
	SetEndProcessed(ctx context.Context, id uuid.UUID, at *time.Time) error
	// ListWithoutDueDate is the class's tasks that end with the class.
	ListWithoutDueDate(ctx context.Context, classID uuid.UUID) ([]model.Task, error)
}

// TaskWithClass is a task with the class it belongs to.
type TaskWithClass struct {
	Task  model.Task
	Class model.Class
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

func (r *taskRepository) UpdateIfUnchanged(ctx context.Context, t *model.Task, fields map[string]any, at time.Time) (bool, error) {
	res := r.db.WithContext(ctx).Model(&model.Task{}).Where("id = ? AND updated_at = ?", t.ID, at).Updates(fields)
	if res.Error != nil {
		return false, res.Error
	}
	if res.RowsAffected == 0 {
		return false, nil
	}
	fresh, err := r.Get(ctx, t.ID)
	if err == nil && fresh != nil {
		*t = *fresh
	}
	return true, err
}

func (r *taskRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.Task{}).Error
}

// EndedUnprocessed selects by E-1 in SQL: the due date has passed, or there
// is none and the class's end date (a day in the school's zone) is over at
// 23:59 WIB. model.TaskEnded is the same rule in Go; the job re-checks it.
func (r *taskRepository) EndedUnprocessed(ctx context.Context, now time.Time) ([]TaskWithClass, error) {
	var tasks []model.Task
	err := r.db.WithContext(ctx).Model(&model.Task{}).
		Joins("JOIN classes c ON c.id = tasks.class_id").
		Where("tasks.ended_processed_at IS NULL").
		Where("(tasks.due_date IS NOT NULL AND tasks.due_date < ?) OR "+
			"(tasks.due_date IS NULL AND (c.end_date + time '23:59') AT TIME ZONE 'Asia/Jakarta' < ?)", now, now).
		Order("tasks.created_at, tasks.id").Find(&tasks).Error
	if err != nil || len(tasks) == 0 {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(tasks))
	for _, t := range tasks {
		ids = append(ids, t.ClassID)
	}
	var classes []model.Class
	if err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&classes).Error; err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]model.Class{}
	for _, c := range classes {
		byID[c.ID] = c
	}
	out := make([]TaskWithClass, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, TaskWithClass{Task: t, Class: byID[t.ClassID]})
	}
	return out, nil
}

func (r *taskRepository) SetEndProcessed(ctx context.Context, id uuid.UUID, at *time.Time) error {
	return r.db.WithContext(ctx).Model(&model.Task{}).Where("id = ?", id).
		Update("ended_processed_at", at).Error
}

func (r *taskRepository) ListWithoutDueDate(ctx context.Context, classID uuid.UUID) ([]model.Task, error) {
	var out []model.Task
	err := r.db.WithContext(ctx).Where("class_id = ? AND due_date IS NULL", classID).Order(TaskOrder).Find(&out).Error
	return out, err
}
