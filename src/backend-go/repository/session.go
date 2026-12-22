package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// SessionRepository holds the chats: one per student per task (PRD p.6,
// unique in the schema, D-024).
type SessionRepository interface {
	// Open returns the student's chat on the task, creating it the first
	// time; created says which. Two concurrent calls get the same chat.
	Open(ctx context.Context, studentID, taskID uuid.UUID) (chat *model.ChatSession, created bool, err error)
	Get(ctx context.Context, id uuid.UUID) (*model.ChatSession, error)
	ListByStudent(ctx context.Context, studentID uuid.UUID, skip, limit int) ([]model.ChatSession, error)
	// ListByStudentTasks is the student's chats on these tasks.
	ListByStudentTasks(ctx context.Context, studentID uuid.UUID, taskIDs []uuid.UUID) ([]model.ChatSession, error)
	// WithMessages is the subset of these chats where the student has sent
	// at least one message.
	WithMessages(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error)
	// PromptCounts is how many messages the student has sent in each of
	// these chats (PRD S-8 "Prompts", D-031 Q-4); a chat with none is absent.
	PromptCounts(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]int, error)
	// SetContextSummary stores the summary of the chat's oldest turns.
	SetContextSummary(ctx context.Context, id uuid.UUID, summary string, until int) error
	// Complete marks the chat completed if it is not already and the
	// student has sent a message; false when it changed nothing, so a
	// double click completes once.
	Complete(ctx context.Context, id uuid.UUID, at time.Time, by model.ChatCompletedBy) (bool, error)
	// CompleteForTaskEnd completes every open chat of the task that has a
	// message (E-3) and returns them; chats without messages stay Not
	// started.
	CompleteForTaskEnd(ctx context.Context, taskID uuid.UUID, at time.Time) ([]model.ChatSession, error)
	// ReopenTaskEnd reopens the chats of these tasks that the task's end
	// completed (E-5); a student's completion stays.
	ReopenTaskEnd(ctx context.Context, taskIDs []uuid.UUID) (int64, error)
	// ListForTeacher returns a student's sessions on tasks in the teacher's
	// classes, optionally for one task, with the task loaded.
	// ListForTeacher and GetForTeacher only see sessions on the teacher's
	// classes; a nil teacher (an admin's scope) sees all of them.
	ListForTeacher(ctx context.Context, teacherID *uuid.UUID, studentID uuid.UUID, taskID *uuid.UUID, skip, limit int) ([]model.ChatSession, error)
	// GetForTeacher returns the session only if its task is in one of the
	// teacher's classes.
	GetForTeacher(ctx context.Context, id uuid.UUID, teacherID *uuid.UUID) (*model.ChatSession, error)
}

type sessionRepository struct{ db *gorm.DB }

func NewSessionRepository(db *gorm.DB) SessionRepository { return &sessionRepository{db: db} }

func (r *sessionRepository) Open(ctx context.Context, studentID, taskID uuid.UUID) (*model.ChatSession, bool, error) {
	c := &model.ChatSession{ID: uuid.New(), StudentID: studentID, TaskID: taskID, IsActive: true}
	res := r.db.WithContext(ctx).Omit("Task").
		Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "student_id"}, {Name: "task_id"}}, DoNothing: true}).
		Create(c)
	if res.Error != nil {
		return nil, false, res.Error
	}
	chat, err := findOne[model.ChatSession](r.db.WithContext(ctx).Where("student_id = ? AND task_id = ?", studentID, taskID))
	return chat, res.RowsAffected == 1, err
}

func (r *sessionRepository) Get(ctx context.Context, id uuid.UUID) (*model.ChatSession, error) {
	return findOne[model.ChatSession](r.db.WithContext(ctx).Where("id = ?", id))
}

func (r *sessionRepository) ListByStudent(ctx context.Context, studentID uuid.UUID, skip, limit int) ([]model.ChatSession, error) {
	var out []model.ChatSession
	q := r.db.WithContext(ctx).Where("student_id = ? AND "+fmt.Sprintf(hasMessage, "chat_sessions"), studentID).
		Order("created_at DESC")
	err := page(q, skip, limit).Find(&out).Error
	return out, err
}

func (r *sessionRepository) ListByStudentTasks(ctx context.Context, studentID uuid.UUID, taskIDs []uuid.UUID) ([]model.ChatSession, error) {
	var out []model.ChatSession
	if len(taskIDs) == 0 {
		return out, nil
	}
	err := r.db.WithContext(ctx).Where("student_id = ? AND task_id IN ?", studentID, taskIDs).Find(&out).Error
	return out, err
}

// hasMessage is the SQL test for "the student sent a message" on the chat
// aliased s. A chat without one is not started (PRD p.8) and is left out
// of every count and list of chats (p.22: "n counts students who started";
// WP-17).
const hasMessage = "EXISTS (SELECT 1 FROM chat_histories h WHERE h.session_id = %s.id AND h.role = 'USER')"

// startedSince is the SQL test for a chat on alias s whose first student
// message is at or after a time (the one ? argument).
const startedSince = "(SELECT min(h.created_at) FROM chat_histories h WHERE h.session_id = s.id AND h.role = 'USER') >= ?"

func (r *sessionRepository) SetContextSummary(ctx context.Context, id uuid.UUID, summary string, until int) error {
	return r.db.WithContext(ctx).Model(&model.ChatSession{}).Where("id = ?", id).
		UpdateColumns(map[string]any{"context_summary": summary, "context_summary_until": until}).Error
}

func (r *sessionRepository) PromptCounts(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		SessionID uuid.UUID
		N         int
	}
	err := r.db.WithContext(ctx).Model(&model.ChatHistory{}).Select("session_id, count(*) AS n").
		Where("session_id IN ? AND role = ? AND status <> ?", ids, model.MessageRoleUser, model.MessageAborted).
		Group("session_id").Scan(&rows).Error
	for _, row := range rows {
		out[row.SessionID] = row.N
	}
	return out, err
}

func (r *sessionRepository) WithMessages(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	var found []uuid.UUID
	err := r.db.WithContext(ctx).Model(&model.ChatHistory{}).Distinct("session_id").
		Where("session_id IN ? AND role = ?", ids, model.MessageRoleUser).Pluck("session_id", &found).Error
	for _, id := range found {
		out[id] = true
	}
	return out, err
}

func (r *sessionRepository) Complete(ctx context.Context, id uuid.UUID, at time.Time, by model.ChatCompletedBy) (bool, error) {
	res := r.db.WithContext(ctx).Exec(
		"UPDATE chat_sessions s SET completed_at = ?, completed_by = ?, updated_at = ? "+
			"WHERE s.id = ? AND s.completed_at IS NULL AND "+fmt.Sprintf(hasMessage, "s"),
		at, by, at, id)
	return res.RowsAffected == 1, res.Error
}

func (r *sessionRepository) CompleteForTaskEnd(ctx context.Context, taskID uuid.UUID, at time.Time) ([]model.ChatSession, error) {
	var out []model.ChatSession
	err := r.db.WithContext(ctx).Raw(
		"UPDATE chat_sessions s SET completed_at = ?, completed_by = ?, updated_at = now() "+
			"WHERE s.task_id = ? AND s.completed_at IS NULL AND "+fmt.Sprintf(hasMessage, "s")+" RETURNING s.*",
		at, model.CompletedByTaskEnd, taskID).Scan(&out).Error
	return out, err
}

func (r *sessionRepository) ReopenTaskEnd(ctx context.Context, taskIDs []uuid.UUID) (int64, error) {
	if len(taskIDs) == 0 {
		return 0, nil
	}
	res := r.db.WithContext(ctx).Model(&model.ChatSession{}).
		Where("task_id IN ? AND completed_by = ?", taskIDs, model.CompletedByTaskEnd).
		Updates(map[string]any{"completed_at": nil, "completed_by": nil, "updated_at": gorm.Expr("now()")})
	return res.RowsAffected, res.Error
}

func (r *sessionRepository) ownedByTeacher(ctx context.Context, teacherID *uuid.UUID) *gorm.DB {
	q := r.db.WithContext(ctx).Model(&model.ChatSession{}).
		Joins("JOIN tasks ON chat_sessions.task_id = tasks.id").
		Joins("JOIN classes ON tasks.class_id = classes.id")
	if teacherID != nil {
		q = q.Where("classes.owner_id = ?", *teacherID)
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
