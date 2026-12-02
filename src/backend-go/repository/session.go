package repository

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

type SessionRepository interface {
	Create(ctx context.Context, s *model.ChatSession) error
	Get(ctx context.Context, id uuid.UUID) (*model.ChatSession, error)
	ListByStudent(ctx context.Context, studentID uuid.UUID, skip, limit int) ([]model.ChatSession, error)
	ListByStudentAndTask(ctx context.Context, studentID, taskID uuid.UUID, skip, limit int) ([]model.ChatSession, error)
	// ListForTeacher returns a student's sessions on tasks in the teacher's
	// courses, optionally for one task, with the task loaded.
	// ListForTeacher and GetForTeacher only see sessions on the teacher's
	// courses; a nil teacher (an admin's scope) sees all of them.
	ListForTeacher(ctx context.Context, teacherID *uuid.UUID, studentID uuid.UUID, taskID *uuid.UUID, skip, limit int) ([]model.ChatSession, error)
	// GetForTeacher returns the session only if its task is in one of the
	// teacher's courses.
	GetForTeacher(ctx context.Context, id uuid.UUID, teacherID *uuid.UUID) (*model.ChatSession, error)
	Update(ctx context.Context, s *model.ChatSession, fields map[string]any) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type sessionRepository struct{ db *gorm.DB }

func NewSessionRepository(db *gorm.DB) SessionRepository { return &sessionRepository{db: db} }

func (r *sessionRepository) Create(ctx context.Context, s *model.ChatSession) error {
	if err := r.db.WithContext(ctx).Omit("Task").Create(s).Error; err != nil {
		return err
	}
	fresh, err := r.Get(ctx, s.ID)
	if err == nil && fresh != nil {
		*s = *fresh
	}
	return err
}

func (r *sessionRepository) Get(ctx context.Context, id uuid.UUID) (*model.ChatSession, error) {
	return findOne[model.ChatSession](r.db.WithContext(ctx).Where("id = ?", id))
}

func (r *sessionRepository) ListByStudent(ctx context.Context, studentID uuid.UUID, skip, limit int) ([]model.ChatSession, error) {
	var out []model.ChatSession
	q := r.db.WithContext(ctx).Where("student_id = ?", studentID).Order("created_at DESC")
	err := page(q, skip, limit).Find(&out).Error
	return out, err
}

func (r *sessionRepository) ListByStudentAndTask(ctx context.Context, studentID, taskID uuid.UUID, skip, limit int) ([]model.ChatSession, error) {
	var out []model.ChatSession
	q := r.db.WithContext(ctx).Where("student_id = ? AND task_id = ?", studentID, taskID).Order("created_at DESC")
	err := page(q, skip, limit).Find(&out).Error
	return out, err
}

func (r *sessionRepository) ownedByTeacher(ctx context.Context, teacherID *uuid.UUID) *gorm.DB {
	q := r.db.WithContext(ctx).Model(&model.ChatSession{}).
		Joins("JOIN tasks ON chat_sessions.task_id = tasks.id").
		Joins("JOIN courses ON tasks.course_id = courses.id")
	if teacherID != nil {
		q = q.Where("courses.teacher_id = ?", *teacherID)
	}
	return q
}

func (r *sessionRepository) ListForTeacher(ctx context.Context, teacherID *uuid.UUID, studentID uuid.UUID, taskID *uuid.UUID, skip, limit int) ([]model.ChatSession, error) {
	q := r.ownedByTeacher(ctx, teacherID).Preload("Task").Where("chat_sessions.student_id = ?", studentID)
	if taskID != nil {
		q = q.Where("chat_sessions.task_id = ?", *taskID)
	}
	var out []model.ChatSession
	err := page(q.Order("chat_sessions.created_at DESC"), skip, limit).Find(&out).Error
	return out, err
}

func (r *sessionRepository) GetForTeacher(ctx context.Context, id uuid.UUID, teacherID *uuid.UUID) (*model.ChatSession, error) {
	return findOne[model.ChatSession](r.ownedByTeacher(ctx, teacherID).Where("chat_sessions.id = ?", id))
}

func (r *sessionRepository) Update(ctx context.Context, s *model.ChatSession, fields map[string]any) error {
	if err := r.db.WithContext(ctx).Model(&model.ChatSession{}).Where("id = ?", s.ID).Updates(fields).Error; err != nil {
		return err
	}
	fresh, err := r.Get(ctx, s.ID)
	if err == nil && fresh != nil {
		*s = *fresh
	}
	return err
}

func (r *sessionRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.ChatSession{}).Error
}
