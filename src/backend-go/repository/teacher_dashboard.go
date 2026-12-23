package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// DashboardClassRow is a class on the teacher dashboard.
type DashboardClassRow struct {
	ID          uuid.UUID
	Name        string
	Description *string
	StartDate   time.Time
	EndDate     time.Time
	Tasks       int64
	Students    int64
}

// DashboardChatRow is a recent student chat: a session and when it last
// changed.
type DashboardChatRow struct {
	SessionID   uuid.UUID
	StudentName string
	TaskTitle   string
	ClassName   string
	At          time.Time
}

// TeacherDashboardRepository reads the teacher dashboard (D-013). owner
// scopes every query to the classes a teacher owns; nil is every class.
type TeacherDashboardRepository interface {
	// Classes is every class in scope, newest first.
	Classes(ctx context.Context, owner *uuid.UUID) ([]DashboardClassRow, error)
	// Students counts distinct, undeleted students enrolled in scope.
	Students(ctx context.Context, owner *uuid.UUID) (int64, error)
	// ChatsSince counts chat sessions started at or after since.
	ChatsSince(ctx context.Context, owner *uuid.UUID, since time.Time) (int64, error)
	RecentChats(ctx context.Context, owner *uuid.UUID, limit int) ([]DashboardChatRow, error)
	// LiteracyAverage is the mean final literacy percentage of the students
	// in scope, each once, and how many there are.
	LiteracyAverage(ctx context.Context, owner *uuid.UUID) (*float64, int64, error)
}

type teacherDashboardRepository struct{ db *gorm.DB }

func NewTeacherDashboardRepository(db *gorm.DB) TeacherDashboardRepository {
	return &teacherDashboardRepository{db: db}
}

func ownedBy(q *gorm.DB, col string, owner *uuid.UUID) *gorm.DB {
	if owner == nil {
		return q
	}
	return q.Where(col+" = ?", *owner)
}

func (r *teacherDashboardRepository) Classes(ctx context.Context, owner *uuid.UUID) ([]DashboardClassRow, error) {
	var out []DashboardClassRow
	q := r.db.WithContext(ctx).Table("classes AS c").
		Select(`c.id, c.name, c.description, c.start_date, c.end_date,
			(SELECT count(*) FROM tasks t WHERE t.class_id = c.id) AS tasks,
			(SELECT count(*) FROM enrollments e JOIN users u ON u.id = e.student_id AND NOT u.is_deleted
				WHERE e.class_id = c.id) AS students`).
		Order("c.created_at DESC NULLS LAST, c.number DESC")
	err := ownedBy(q, "c.owner_id", owner).Scan(&out).Error
	return out, err
}

func (r *teacherDashboardRepository) Students(ctx context.Context, owner *uuid.UUID) (int64, error) {
	var n int64
	q := r.db.WithContext(ctx).Table("enrollments AS e").
		Joins("JOIN classes c ON c.id = e.class_id").
		Joins("JOIN users u ON u.id = e.student_id AND NOT u.is_deleted").
		Distinct("e.student_id")
	err := ownedBy(q, "c.owner_id", owner).Count(&n).Error
	return n, err
}

func (r *teacherDashboardRepository) ChatsSince(ctx context.Context, owner *uuid.UUID, since time.Time) (int64, error) {
	var n int64
	q := r.db.WithContext(ctx).Table("chat_sessions AS s").
		Joins("JOIN tasks t ON t.id = s.task_id").
		Joins("JOIN classes c ON c.id = t.class_id").
		Where(startedSince, since)
	err := ownedBy(q, "c.owner_id", owner).Count(&n).Error
	return n, err
}

func (r *teacherDashboardRepository) RecentChats(ctx context.Context, owner *uuid.UUID, limit int) ([]DashboardChatRow, error) {
	var out []DashboardChatRow
	q := r.db.WithContext(ctx).Table("chat_sessions AS s").
		Select(`s.id AS session_id, u.full_name AS student_name, t.title AS task_title,
			c.name AS class_name, s.updated_at AS at`).
		Joins("JOIN tasks t ON t.id = s.task_id").
		Joins("JOIN classes c ON c.id = t.class_id").
		Joins("JOIN users u ON u.id = s.student_id AND NOT u.is_deleted").
		Where(fmt.Sprintf(hasMessage, "s")).
		Order("s.updated_at DESC, s.id").Limit(limit)
	err := ownedBy(q, "c.owner_id", owner).Scan(&out).Error
	return out, err
}

func (r *teacherDashboardRepository) LiteracyAverage(ctx context.Context, owner *uuid.UUID) (*float64, int64, error) {
	var row struct {
		Avg *float64
		N   int64
	}
	students := r.db.WithContext(ctx).Table("enrollments AS e").
		Joins("JOIN classes c ON c.id = e.class_id").Select("e.student_id")
	students = ownedBy(students, "c.owner_id", owner)
	err := r.db.WithContext(ctx).Table("literacy_attempts AS a").
		Select(`avg(round((a.mc_score + a.essay_score) * 100.0 / (a.mc_max + a.essay_max))) AS avg,
			count(*) AS n`).
		Joins("JOIN users u ON u.id = a.student_id AND NOT u.is_deleted").
		Where("a.status = 'SUBMITTED' AND a.is_final AND a.mc_max + a.essay_max > 0").
		Where("a.student_id IN (?)", students).
		Scan(&row).Error
	return row.Avg, row.N, err
}
