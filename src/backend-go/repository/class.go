package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

type ClassRepository interface {
	Create(ctx context.Context, c *model.Class) error
	// Get loads the class with its owner.
	Get(ctx context.Context, id uuid.UUID) (*model.Class, error)
	// GetOwnedByTeacher loads the class if the teacher owns it; a nil
	// teacher (an admin's scope) matches every class.
	GetOwnedByTeacher(ctx context.Context, id uuid.UUID, teacherID *uuid.UUID) (*model.Class, error)
	// ListByTeacher lists the teacher's own classes, or every class for a
	// nil teacher, newest first.
	ListByTeacher(ctx context.Context, teacherID *uuid.UUID, skip, limit int) ([]model.Class, error)
	Count(ctx context.Context) (int64, error)
	ListByIDs(ctx context.Context, ids []uuid.UUID) ([]model.Class, error)
	Update(ctx context.Context, c *model.Class, fields map[string]any) error
	// Delete removes the class; the schema cascades to its tasks (and their
	// chats), materials and enrollments.
	Delete(ctx context.Context, id uuid.UUID) error
	// NameTaken reports whether the owner has another class with this name
	// (case-insensitive) that has not ended by today (PRD: unique among the
	// owner's active classes; "active" read as not Ended).
	NameTaken(ctx context.Context, ownerID uuid.UUID, name string, except *uuid.UUID, today time.Time) (bool, error)
}

type classRepository struct{ db *gorm.DB }

func NewClassRepository(db *gorm.DB) ClassRepository { return &classRepository{db: db} }

func (r *classRepository) Create(ctx context.Context, c *model.Class) error {
	if err := r.db.WithContext(ctx).Omit("Owner").Create(c).Error; err != nil {
		return err
	}
	fresh, err := r.Get(ctx, c.ID)
	if err == nil && fresh != nil {
		*c = *fresh
	}
	return err
}

func (r *classRepository) Get(ctx context.Context, id uuid.UUID) (*model.Class, error) {
	return findOne[model.Class](r.db.WithContext(ctx).Preload("Owner").Where("id = ?", id))
}

func (r *classRepository) GetOwnedByTeacher(ctx context.Context, id uuid.UUID, teacherID *uuid.UUID) (*model.Class, error) {
	q := r.db.WithContext(ctx).Preload("Owner").Where("id = ?", id)
	if teacherID != nil {
		q = q.Where("owner_id = ?", *teacherID)
	}
	return findOne[model.Class](q)
}

func (r *classRepository) ListByTeacher(ctx context.Context, teacherID *uuid.UUID, skip, limit int) ([]model.Class, error) {
	var out []model.Class
	q := r.db.WithContext(ctx).Preload("Owner").Order("created_at DESC, number DESC")
	if teacherID != nil {
		q = q.Where("owner_id = ?", *teacherID)
	}
	err := page(q, skip, limit).Find(&out).Error
	return out, err
}

func (r *classRepository) Count(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&model.Class{}).Count(&n).Error
	return n, err
}

func (r *classRepository) ListByIDs(ctx context.Context, ids []uuid.UUID) ([]model.Class, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var out []model.Class
	err := r.db.WithContext(ctx).Preload("Owner").Where("id IN ?", ids).Order("start_date DESC, number DESC").Find(&out).Error
	return out, err
}

func (r *classRepository) Update(ctx context.Context, c *model.Class, fields map[string]any) error {
	if len(fields) > 0 {
		err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&model.Class{}).Where("id = ?", c.ID).Updates(fields).Error; err != nil {
				return err
			}
			// A new owner gets copies of the Private agents the tasks use
			// (D-043 Q-f), in the same transaction as the move.
			if owner, ok := fields["owner_id"].(uuid.UUID); ok && owner != c.OwnerID {
				return copyAgentsForOwner(tx, c.ID, owner)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	fresh, err := r.Get(ctx, c.ID)
	if err == nil && fresh != nil {
		*c = *fresh
	}
	return err
}

func (r *classRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.Class{}).Error
}

func (r *classRepository) NameTaken(ctx context.Context, ownerID uuid.UUID, name string, except *uuid.UUID, today time.Time) (bool, error) {
	q := r.db.WithContext(ctx).Model(&model.Class{}).
		Where("owner_id = ? AND lower(btrim(name)) = lower(btrim(?)) AND end_date >= ?", ownerID, name, today)
	if except != nil {
		q = q.Where("id <> ?", *except)
	}
	var n int64
	err := q.Count(&n).Error
	return n > 0, err
}
