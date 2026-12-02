package repository

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

type EnrollmentRepository interface {
	Create(ctx context.Context, e *model.Enrollment) error
	Get(ctx context.Context, id uuid.UUID) (*model.Enrollment, error)
	Find(ctx context.Context, studentID, classID uuid.UUID) (*model.Enrollment, error)
	ListByStudent(ctx context.Context, studentID uuid.UUID, skip, limit int) ([]model.Enrollment, error)
	ListAllByStudent(ctx context.Context, studentID uuid.UUID) ([]model.Enrollment, error)
	ListByClass(ctx context.Context, classID uuid.UUID, skip, limit int) ([]model.Enrollment, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type enrollmentRepository struct{ db *gorm.DB }

func NewEnrollmentRepository(db *gorm.DB) EnrollmentRepository { return &enrollmentRepository{db: db} }

func (r *enrollmentRepository) Create(ctx context.Context, e *model.Enrollment) error {
	if err := r.db.WithContext(ctx).Omit("EnrolledAt").Create(e).Error; err != nil {
		return err
	}
	fresh, err := r.Get(ctx, e.ID)
	if err == nil && fresh != nil {
		*e = *fresh
	}
	return err
}

func (r *enrollmentRepository) Get(ctx context.Context, id uuid.UUID) (*model.Enrollment, error) {
	return findOne[model.Enrollment](r.db.WithContext(ctx).Where("id = ?", id))
}

func (r *enrollmentRepository) Find(ctx context.Context, studentID, classID uuid.UUID) (*model.Enrollment, error) {
	return findOne[model.Enrollment](r.db.WithContext(ctx).Where("student_id = ? AND class_id = ?", studentID, classID))
}

func (r *enrollmentRepository) ListByStudent(ctx context.Context, studentID uuid.UUID, skip, limit int) ([]model.Enrollment, error) {
	var out []model.Enrollment
	err := page(r.db.WithContext(ctx).Where("student_id = ?", studentID), skip, limit).Find(&out).Error
	return out, err
}

func (r *enrollmentRepository) ListAllByStudent(ctx context.Context, studentID uuid.UUID) ([]model.Enrollment, error) {
	var out []model.Enrollment
	err := r.db.WithContext(ctx).Where("student_id = ?", studentID).Find(&out).Error
	return out, err
}

func (r *enrollmentRepository) ListByClass(ctx context.Context, classID uuid.UUID, skip, limit int) ([]model.Enrollment, error) {
	var out []model.Enrollment
	err := page(r.db.WithContext(ctx).Where("class_id = ?", classID), skip, limit).Find(&out).Error
	return out, err
}

func (r *enrollmentRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.Enrollment{}).Error
}
