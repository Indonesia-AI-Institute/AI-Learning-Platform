package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// TaskImageRepository is the rows of task images; their bytes are in the
// storage bucket under ObjectKey.
type TaskImageRepository interface {
	Create(ctx context.Context, img *model.TaskImage) error
	Get(ctx context.Context, id uuid.UUID) (*model.TaskImage, error)
	// Usable is which of ids a task's instructions may show: images of the
	// class that are unattached or already the task's (taskID nil for a
	// task not created yet).
	Usable(ctx context.Context, classID uuid.UUID, taskID *uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error)
	// Sync attaches ids to the task and deletes the task's other images,
	// in one transaction, returning the deleted rows' object keys.
	Sync(ctx context.Context, taskID uuid.UUID, ids []uuid.UUID) ([]string, error)
	ObjectKeysByClass(ctx context.Context, classID uuid.UUID) ([]string, error)
	ObjectKeysByTask(ctx context.Context, taskID uuid.UUID) ([]string, error)
	// DeleteUnattached deletes images with no task created before the
	// time, returning their object keys.
	DeleteUnattached(ctx context.Context, before time.Time) ([]string, error)
}

type taskImageRepository struct{ db *gorm.DB }

func NewTaskImageRepository(db *gorm.DB) TaskImageRepository { return &taskImageRepository{db: db} }

func (r *taskImageRepository) Create(ctx context.Context, img *model.TaskImage) error {
	return r.db.WithContext(ctx).Create(img).Error
}

func (r *taskImageRepository) Get(ctx context.Context, id uuid.UUID) (*model.TaskImage, error) {
	return findOne[model.TaskImage](r.db.WithContext(ctx).Where("id = ?", id))
}

func (r *taskImageRepository) Usable(ctx context.Context, classID uuid.UUID, taskID *uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	q := r.db.WithContext(ctx).Model(&model.TaskImage{}).Where("id IN ? AND class_id = ?", ids, classID)
	if taskID == nil {
		q = q.Where("task_id IS NULL")
	} else {
		q = q.Where("task_id IS NULL OR task_id = ?", *taskID)
	}
	var found []uuid.UUID
	if err := q.Pluck("id", &found).Error; err != nil {
		return nil, err
	}
	for _, id := range found {
		out[id] = true
	}
	return out, nil
}

func (r *taskImageRepository) Sync(ctx context.Context, taskID uuid.UUID, ids []uuid.UUID) ([]string, error) {
	var removed []string
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(ids) > 0 {
			if err := tx.Model(&model.TaskImage{}).Where("id IN ? AND task_id IS NULL", ids).
				Updates(map[string]any{"task_id": taskID, "updated_at": time.Now().UTC()}).Error; err != nil {
				return err
			}
		}
		gone := tx.Model(&model.TaskImage{}).Where("task_id = ?", taskID)
		if len(ids) > 0 {
			gone = gone.Where("id NOT IN ?", ids)
		}
		var rows []model.TaskImage
		if err := gone.Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			removed = append(removed, row.ObjectKey)
			if err := tx.Delete(&model.TaskImage{}, "id = ?", row.ID).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return removed, err
}

func (r *taskImageRepository) keys(ctx context.Context, where string, arg any) ([]string, error) {
	var keys []string
	err := r.db.WithContext(ctx).Model(&model.TaskImage{}).Where(where, arg).Pluck("object_key", &keys).Error
	return keys, err
}

func (r *taskImageRepository) ObjectKeysByClass(ctx context.Context, classID uuid.UUID) ([]string, error) {
	return r.keys(ctx, "class_id = ?", classID)
}

func (r *taskImageRepository) ObjectKeysByTask(ctx context.Context, taskID uuid.UUID) ([]string, error) {
	return r.keys(ctx, "task_id = ?", taskID)
}

func (r *taskImageRepository) DeleteUnattached(ctx context.Context, before time.Time) ([]string, error) {
	var rows []model.TaskImage
	err := r.db.WithContext(ctx).Raw(
		"DELETE FROM task_images WHERE task_id IS NULL AND created_at < ? RETURNING object_key", before,
	).Scan(&rows).Error
	keys := make([]string, len(rows))
	for i, row := range rows {
		keys[i] = row.ObjectKey
	}
	return keys, err
}
