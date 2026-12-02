package repository

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

type CourseRepository interface {
	Create(ctx context.Context, c *model.Course) error
	// Get loads the course with its teacher.
	Get(ctx context.Context, id uuid.UUID) (*model.Course, error)
	ListByTeacher(ctx context.Context, teacherID uuid.UUID, skip, limit int) ([]model.Course, error)
	// ListAll is every course, for an admin.
	ListAll(ctx context.Context, skip, limit int) ([]model.Course, error)
	Count(ctx context.Context) (int64, error)
	ListActive(ctx context.Context, skip, limit int) ([]model.Course, error)
	ListByIDs(ctx context.Context, ids []uuid.UUID, skip, limit int) ([]model.Course, error)
	Update(ctx context.Context, c *model.Course, fields map[string]any) error
	// HasChildren reports whether any class or task still belongs to the course.
	HasChildren(ctx context.Context, id uuid.UUID) (bool, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type courseRepository struct{ db *gorm.DB }

func NewCourseRepository(db *gorm.DB) CourseRepository { return &courseRepository{db: db} }

func (r *courseRepository) Create(ctx context.Context, c *model.Course) error {
	return r.db.WithContext(ctx).Omit("Teacher").Create(c).Error
}

func (r *courseRepository) Get(ctx context.Context, id uuid.UUID) (*model.Course, error) {
	return findOne[model.Course](r.db.WithContext(ctx).Preload("Teacher").Where("id = ?", id))
}

func (r *courseRepository) list(q *gorm.DB, skip, limit int) ([]model.Course, error) {
	var out []model.Course
	err := page(q.Preload("Teacher").Order("created_at DESC"), skip, limit).Find(&out).Error
	return out, err
}

func (r *courseRepository) ListByTeacher(ctx context.Context, teacherID uuid.UUID, skip, limit int) ([]model.Course, error) {
	return r.list(r.db.WithContext(ctx).Where("teacher_id = ?", teacherID), skip, limit)
}

func (r *courseRepository) ListAll(ctx context.Context, skip, limit int) ([]model.Course, error) {
	return r.list(r.db.WithContext(ctx), skip, limit)
}

func (r *courseRepository) Count(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&model.Course{}).Count(&n).Error
	return n, err
}

func (r *courseRepository) ListActive(ctx context.Context, skip, limit int) ([]model.Course, error) {
	return r.list(r.db.WithContext(ctx).Where("is_active IS true"), skip, limit)
}

func (r *courseRepository) ListByIDs(ctx context.Context, ids []uuid.UUID, skip, limit int) ([]model.Course, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return r.list(r.db.WithContext(ctx).Where("id IN ?", ids), skip, limit)
}

func (r *courseRepository) Update(ctx context.Context, c *model.Course, fields map[string]any) error {
	if len(fields) > 0 {
		if err := r.db.WithContext(ctx).Model(&model.Course{}).Where("id = ?", c.ID).Updates(fields).Error; err != nil {
			return err
		}
	}
	fresh, err := r.Get(ctx, c.ID)
	if err != nil || fresh == nil {
		return err
	}
	*c = *fresh
	return nil
}

func (r *courseRepository) HasChildren(ctx context.Context, id uuid.UUID) (bool, error) {
	var found bool
	err := r.db.WithContext(ctx).Raw(
		`SELECT EXISTS (SELECT 1 FROM classes WHERE course_id = ?) OR EXISTS (SELECT 1 FROM tasks WHERE course_id = ?)`,
		id, id).Scan(&found).Error
	return found, err
}

func (r *courseRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.Course{}).Error
}
