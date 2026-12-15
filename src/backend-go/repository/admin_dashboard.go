package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// ClassDates is one class's start and end, from which its state is made
// on the school day (rule 8); the state itself is never stored.
type ClassDates struct {
	StartDate time.Time
	EndDate   time.Time
}

// AdminAttemptRow is a submitted literacy attempt on the admin dashboard.
type AdminAttemptRow struct {
	AttemptID   uuid.UUID
	StudentID   uuid.UUID
	StudentName string
	MCScore     int `gorm:"column:mc_score"`
	MCMax       int `gorm:"column:mc_max"`
	EssayScore  int
	EssayMax    int
	IsFinal     bool
	SubmittedAt time.Time
}

// UserChatRow is one of a student's chats on the admin user detail.
type UserChatRow struct {
	SessionID uuid.UUID
	TaskTitle string
	ClassName string
	At        time.Time
	Messages  int64
}

// RoleData is what holds an account to its role (PRD p.4): classes it
// owns and classes it is enrolled in.
type RoleData struct {
	OwnedClasses int64
	Enrollments  int64
}

// AdminInsightsRepository reads what the admin Dashboard and the admin
// user detail need beyond the user table (WP-14, D-021).
type AdminInsightsRepository interface {
	// ClassDates is every class's dates.
	ClassDates(ctx context.Context) ([]ClassDates, error)
	// ChatsSince counts chat sessions started at or after since, school-wide.
	ChatsSince(ctx context.Context, since time.Time) (int64, error)
	// AttemptsWaitingGrading counts submitted attempts that are not final
	// (an essay is Pending or Failed), of undeleted students.
	AttemptsWaitingGrading(ctx context.Context) (int64, error)
	// UnreachableProviders counts AI provider connections whose last test
	// failed (DASH, P-1).
	UnreachableProviders(ctx context.Context) (int64, error)
	// FailingClassifications counts chats whose ICAP job failed after its
	// retries (DASH, JOB: the Admin alert).
	FailingClassifications(ctx context.Context) (int64, error)
	// RecentAttempts is the newest submitted attempts, newest first.
	RecentAttempts(ctx context.Context, limit int) ([]AdminAttemptRow, error)
	// ClassNames is each student's class names, by name.
	ClassNames(ctx context.Context, studentIDs []uuid.UUID) (map[uuid.UUID][]string, error)
	// UserAttempt is a student's attempt, nil when they have none.
	UserAttempt(ctx context.Context, studentID uuid.UUID) (*model.LiteracyAttempt, error)
	// UserChats is a student's newest chats with their message counts.
	UserChats(ctx context.Context, studentID uuid.UUID, limit int) ([]UserChatRow, error)
	// RoleData counts the classes the user owns and is enrolled in.
	RoleData(ctx context.Context, userID uuid.UUID) (RoleData, error)
}

type adminInsightsRepository struct{ db *gorm.DB }

func NewAdminInsightsRepository(db *gorm.DB) AdminInsightsRepository {
	return &adminInsightsRepository{db: db}
}

func (r *adminInsightsRepository) ClassDates(ctx context.Context) ([]ClassDates, error) {
	var out []ClassDates
	err := r.db.WithContext(ctx).Table("classes").Select("start_date, end_date").Scan(&out).Error
	return out, err
}

func (r *adminInsightsRepository) ChatsSince(ctx context.Context, since time.Time) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Table("chat_sessions").Where("created_at >= ?", since).Count(&n).Error
	return n, err
}

func (r *adminInsightsRepository) AttemptsWaitingGrading(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Table("literacy_attempts AS a").
		Joins("JOIN users u ON u.id = a.student_id AND NOT u.is_deleted").
		Where("a.status = 'SUBMITTED' AND NOT a.is_final").Count(&n).Error
	return n, err
}

func (r *adminInsightsRepository) UnreachableProviders(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Table("ai_connections").Where("status = 'unreachable'").Count(&n).Error
	return n, err
}

func (r *adminInsightsRepository) FailingClassifications(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Table("chat_sessions").Where("ai_status = 'failed'").Count(&n).Error
	return n, err
}

func (r *adminInsightsRepository) RecentAttempts(ctx context.Context, limit int) ([]AdminAttemptRow, error) {
	var out []AdminAttemptRow
	err := r.db.WithContext(ctx).Table("literacy_attempts AS a").
		Select(`a.id AS attempt_id, a.student_id, u.full_name AS student_name, a.mc_score, a.mc_max,
			a.essay_score, a.essay_max, a.is_final, a.submitted_at`).
		Joins("JOIN users u ON u.id = a.student_id AND NOT u.is_deleted").
		Where("a.status = 'SUBMITTED'").
		Order("a.submitted_at DESC, a.id").Limit(limit).Scan(&out).Error
	return out, err
}

func (r *adminInsightsRepository) ClassNames(ctx context.Context, studentIDs []uuid.UUID) (map[uuid.UUID][]string, error) {
	out := make(map[uuid.UUID][]string, len(studentIDs))
	if len(studentIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		StudentID uuid.UUID
		Name      string
	}
	err := r.db.WithContext(ctx).Table("enrollments AS e").
		Select("e.student_id, c.name").
		Joins("JOIN classes c ON c.id = e.class_id").
		Where("e.student_id IN ?", studentIDs).
		Order("c.name").Scan(&rows).Error
	for _, row := range rows {
		out[row.StudentID] = append(out[row.StudentID], row.Name)
	}
	return out, err
}

func (r *adminInsightsRepository) UserAttempt(ctx context.Context, studentID uuid.UUID) (*model.LiteracyAttempt, error) {
	return findOne[model.LiteracyAttempt](r.db.WithContext(ctx).Where("student_id = ?", studentID))
}

func (r *adminInsightsRepository) UserChats(ctx context.Context, studentID uuid.UUID, limit int) ([]UserChatRow, error) {
	var out []UserChatRow
	err := r.db.WithContext(ctx).Table("chat_sessions AS s").
		Select(`s.id AS session_id, t.title AS task_title, c.name AS class_name, s.updated_at AS at,
			(SELECT count(*) FROM chat_histories h WHERE h.session_id = s.id) AS messages`).
		Joins("JOIN tasks t ON t.id = s.task_id").
		Joins("JOIN classes c ON c.id = t.class_id").
		Where("s.student_id = ?", studentID).
		Order("s.updated_at DESC, s.id").Limit(limit).Scan(&out).Error
	return out, err
}

func (r *adminInsightsRepository) RoleData(ctx context.Context, userID uuid.UUID) (RoleData, error) {
	var out RoleData
	db := r.db.WithContext(ctx)
	if err := db.Model(&model.Class{}).Where("owner_id = ?", userID).Count(&out.OwnedClasses).Error; err != nil {
		return out, err
	}
	err := db.Model(&model.Enrollment{}).Where("student_id = ?", userID).Count(&out.Enrollments).Error
	return out, err
}
