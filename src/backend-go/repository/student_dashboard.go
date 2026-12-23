package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// StudentClassRow is a class the student is enrolled in.
type StudentClassRow struct {
	ID        uuid.UUID
	Name      string
	StartDate time.Time
	EndDate   time.Time
}

// StudentTaskRow is an active task of one of the student's classes, and
// whether the student has started a chat on it.
type StudentTaskRow struct {
	ID        uuid.UUID
	Title     string
	ClassID   uuid.UUID
	ClassName string
	DueDate   *time.Time
	Started   bool
}

// StudentChatRow is one of the student's chats, with its message count.
type StudentChatRow struct {
	SessionID uuid.UUID
	TaskID    uuid.UUID
	TaskTitle string
	ClassID   uuid.UUID
	ClassName string
	Messages  int64
	At        time.Time
}

// StudentDashboardRepository reads the student Dashboard (D-019). Every
// query is the student's own enrolments and chats.
type StudentDashboardRepository interface {
	Classes(ctx context.Context, studentID uuid.UUID) ([]StudentClassRow, error)
	// Tasks is every active task of the student's classes.
	Tasks(ctx context.Context, studentID uuid.UUID) ([]StudentTaskRow, error)
	RecentChats(ctx context.Context, studentID uuid.UUID, limit int) ([]StudentChatRow, error)
}

type studentDashboardRepository struct{ db *gorm.DB }

func NewStudentDashboardRepository(db *gorm.DB) StudentDashboardRepository {
	return &studentDashboardRepository{db: db}
}

func (r *studentDashboardRepository) Classes(ctx context.Context, studentID uuid.UUID) ([]StudentClassRow, error) {
	var out []StudentClassRow
	err := r.db.WithContext(ctx).Table("enrollments AS e").
		Select("c.id, c.name, c.start_date, c.end_date").
		Joins("JOIN classes c ON c.id = e.class_id").
		Where("e.student_id = ?", studentID).
		Order("c.name ASC, c.id").Scan(&out).Error
	return out, err
}

func (r *studentDashboardRepository) Tasks(ctx context.Context, studentID uuid.UUID) ([]StudentTaskRow, error) {
	var out []StudentTaskRow
	err := r.db.WithContext(ctx).Table("enrollments AS e").
		Select(`t.id, t.title, c.id AS class_id, c.name AS class_name, t.due_date,
			EXISTS (SELECT 1 FROM chat_sessions s WHERE s.task_id = t.id AND s.student_id = e.student_id
				AND `+fmt.Sprintf(hasMessage, "s")+`) AS started`).
		Joins("JOIN classes c ON c.id = e.class_id").
		Joins("JOIN tasks t ON t.class_id = c.id AND t.is_active").
		Where("e.student_id = ?", studentID).
		Order("t.due_date ASC NULLS LAST, t.title ASC, t.id").Scan(&out).Error
	return out, err
}

func (r *studentDashboardRepository) RecentChats(ctx context.Context, studentID uuid.UUID, limit int) ([]StudentChatRow, error) {
	var out []StudentChatRow
	err := r.db.WithContext(ctx).Table("chat_sessions AS s").
		Select(`s.id AS session_id, t.id AS task_id, t.title AS task_title, c.id AS class_id,
			c.name AS class_name, s.updated_at AS at,
			(SELECT count(*) FROM chat_histories h WHERE h.session_id = s.id) AS messages`).
		Joins("JOIN tasks t ON t.id = s.task_id").
		Joins("JOIN classes c ON c.id = t.class_id").
		// Only classes the student is still in: a removed student's old
		// chats are not theirs to open from here.
		Joins("JOIN enrollments e ON e.class_id = c.id AND e.student_id = s.student_id").
		Where("s.student_id = ? AND "+fmt.Sprintf(hasMessage, "s"), studentID).
		Order("s.updated_at DESC, s.id").Limit(limit).Scan(&out).Error
	return out, err
}
