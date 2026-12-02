package repository

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type ClassRepository interface {
	Create(ctx context.Context, c *model.Class) error
	// Get loads the class with its course.
	Get(ctx context.Context, id uuid.UUID) (*model.Class, error)
	// GetOwnedByTeacher loads the class if its course belongs to the
	// teacher; a nil teacher (an admin's scope) matches every class.
	GetOwnedByTeacher(ctx context.Context, id uuid.UUID, teacherID *uuid.UUID) (*model.Class, error)
	ListByCourse(ctx context.Context, courseID uuid.UUID, skip, limit int) ([]model.Class, error)
	// ListByTeacher lists the classes of the teacher's courses, or every
	// class for a nil teacher.
	ListByTeacher(ctx context.Context, teacherID *uuid.UUID, skip, limit int) ([]model.Class, error)
	Count(ctx context.Context) (int64, error)
	ListByIDs(ctx context.Context, ids []uuid.UUID) ([]model.Class, error)
	Update(ctx context.Context, c *model.Class, fields map[string]any) error
	// Delete removes the class and its enrollments and detaches its tasks,
	// as the Python ORM relationships did.
	Delete(ctx context.Context, id uuid.UUID) error
}

type classRepository struct{ db *gorm.DB }

func NewClassRepository(db *gorm.DB) ClassRepository { return &classRepository{db: db} }

func (r *classRepository) Create(ctx context.Context, c *model.Class) error {
	if err := r.db.WithContext(ctx).Omit("Course").Create(c).Error; err != nil {
		return err
	}
	fresh, err := r.Get(ctx, c.ID)
	if err == nil && fresh != nil {
		*c = *fresh
	}
	return err
}

func (r *classRepository) Get(ctx context.Context, id uuid.UUID) (*model.Class, error) {
	return findOne[model.Class](r.db.WithContext(ctx).Preload("Course").Where("id = ?", id))
}

func (r *classRepository) GetOwnedByTeacher(ctx context.Context, id uuid.UUID, teacherID *uuid.UUID) (*model.Class, error) {
	q := r.db.WithContext(ctx).Preload("Course").
		Joins("JOIN courses ON courses.id = classes.course_id").
		Where("classes.id = ?", id)
	if teacherID != nil {
		q = q.Where("courses.teacher_id = ?", *teacherID)
	}
	return findOne[model.Class](q)
}

func (r *classRepository) ListByCourse(ctx context.Context, courseID uuid.UUID, skip, limit int) ([]model.Class, error) {
	var out []model.Class
	err := page(r.db.WithContext(ctx).Preload("Course").Where("course_id = ?", courseID), skip, limit).Find(&out).Error
	return out, err
}

func (r *classRepository) ListByTeacher(ctx context.Context, teacherID *uuid.UUID, skip, limit int) ([]model.Class, error) {
	var out []model.Class
	q := r.db.WithContext(ctx).Preload("Course").
		Joins("JOIN courses ON courses.id = classes.course_id")
	if teacherID != nil {
		q = q.Where("courses.teacher_id = ?", *teacherID)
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
	err := page(r.db.WithContext(ctx).Where("id IN ?", ids), 0, 100).Find(&out).Error
	return out, err
}

func (r *classRepository) Update(ctx context.Context, c *model.Class, fields map[string]any) error {
	if len(fields) > 0 {
		if err := r.db.WithContext(ctx).Model(&model.Class{}).Where("id = ?", c.ID).Updates(fields).Error; err != nil {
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
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Task{}).Where("class_id = ?", id).
			Updates(map[string]any{"class_id": nil, "updated_at": utils.Now()}).Error; err != nil {
			return err
		}
		if err := tx.Where("class_id = ?", id).Delete(&model.Enrollment{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&model.Class{}).Error
	})
}
