package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// The admin classes screens (Go only). Lists carry the counts the cards
// show, computed in one query each so a page of cards is one round trip.

// ErrNotFound is a row that disappeared under a write.
var ErrNotFound = errors.New("not found")

type ClassRow struct {
	ID            uuid.UUID
	Number        int
	Name          string
	Description   *string
	CreatedAt     *time.Time
	StartDate     time.Time
	EndDate       time.Time
	OwnerID       uuid.UUID
	OwnerName     *string
	StudentCount  int64
	TaskCount     int64
	MaterialCount int64
}

// ClassFilter narrows the class cards: a state (upcoming, active, ended;
// "" for all) on Today, and a search over the name, code and owner.
type ClassFilter struct {
	State string
	Query string
	Today time.Time
}

type AdminTaskRow struct {
	ID          uuid.UUID
	ClassID     uuid.UUID
	Title       string
	Description *string
	DueDate     *time.Time
	AgentID     uuid.UUID
	AgentName   string
	ChatsCount  int64
	CreatedAt   time.Time
}

type ClassStudentRow struct {
	StudentID  uuid.UUID
	FullName   string
	Email      string
	IDNumber   *string
	Status     model.UserStatus
	EnrolledAt *time.Time
	ChatsCount int64
	// LiteracyScore is the final literacy percentage (PRD T-5), nil when
	// the student has not submitted or grading is not finished
	// (LiteracyGrading).
	LiteracyScore   *int
	LiteracyGrading bool
}

// ClassChatRow is one (student, task) pair with every session the student
// had on the task taken together.
type ClassChatRow struct {
	StudentID   uuid.UUID
	StudentName string
	IDNumber    *string
	TaskID      uuid.UUID
	TaskTitle   string
	Sessions    int64
	Prompts     int64
	LastAt      *time.Time
}

type TranscriptMessage struct {
	SessionID uuid.UUID
	Role      model.MessageRole
	Content   string
	Status    model.MessageStatus
	CreatedAt time.Time
}

type AdminCatalogRepository interface {
	Classes(ctx context.Context, f ClassFilter) ([]ClassRow, error)
	Class(ctx context.Context, id uuid.UUID) (*ClassRow, error)
	// Tasks is a class's tasks, newest first, with the agent's name and the
	// number of chats.
	Tasks(ctx context.Context, classID uuid.UUID) ([]AdminTaskRow, error)
	// SetInviteCode stores a code; false when another class already has it.
	SetInviteCode(ctx context.Context, classID uuid.UUID, code string, expires time.Time) (bool, error)
	ClassByInviteCode(ctx context.Context, code string) (*model.Class, error)

	Students(ctx context.Context, classID uuid.UUID) ([]ClassStudentRow, error)
	RemoveStudent(ctx context.Context, classID, studentID uuid.UUID) (bool, error)
	Chats(ctx context.Context, classID uuid.UUID) ([]ClassChatRow, error)
	// Transcript is every user and assistant message of a student's
	// sessions on a task, sessions in order, messages in order.
	Transcript(ctx context.Context, studentID, taskID uuid.UUID) ([]TranscriptMessage, error)
}

type adminCatalogRepository struct{ db *gorm.DB }

func NewAdminCatalogRepository(db *gorm.DB) AdminCatalogRepository {
	return &adminCatalogRepository{db: db}
}

const classRowSelect = `
	k.id, k.number, k.name, k.description, k.created_at, k.start_date, k.end_date,
	k.owner_id, u.full_name AS owner_name,
	(SELECT count(*) FROM enrollments e WHERE e.class_id = k.id) AS student_count,
	(SELECT count(*) FROM tasks t WHERE t.class_id = k.id) AS task_count,
	(SELECT count(*) FROM class_materials m WHERE m.class_id = k.id) AS material_count`

func (r *adminCatalogRepository) classQuery(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Table("classes AS k").Select(classRowSelect).
		Joins("LEFT JOIN users u ON u.id = k.owner_id")
}

func (r *adminCatalogRepository) Classes(ctx context.Context, f ClassFilter) ([]ClassRow, error) {
	q := r.classQuery(ctx)
	switch f.State {
	case model.ClassUpcoming:
		q = q.Where("k.start_date > ?", f.Today)
	case model.ClassEnded:
		q = q.Where("k.end_date < ?", f.Today)
	case model.ClassActive:
		q = q.Where("k.start_date <= ? AND k.end_date >= ?", f.Today, f.Today)
	}
	if f.Query != "" {
		like := "%" + escapeLike(f.Query) + "%"
		q = q.Where(`k.name ILIKE ? OR u.full_name ILIKE ? OR 'CLS-' || lpad(k.number::text, 4, '0') ILIKE ?`,
			like, like, like)
	}
	var out []ClassRow
	err := q.Order("k.created_at DESC, k.number DESC").Scan(&out).Error
	return out, err
}

func (r *adminCatalogRepository) Class(ctx context.Context, id uuid.UUID) (*ClassRow, error) {
	var out []ClassRow
	if err := r.classQuery(ctx).Where("k.id = ?", id).Scan(&out).Error; err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	return &out[0], nil
}

func (r *adminCatalogRepository) Tasks(ctx context.Context, classID uuid.UUID) ([]AdminTaskRow, error) {
	var out []AdminTaskRow
	err := r.db.WithContext(ctx).Table("tasks AS t").
		Select(`t.id, t.class_id, t.title, t.description, t.due_date, t.agent_id, t.created_at,
			a.name AS agent_name,
			(SELECT count(*) FROM chat_sessions s WHERE s.task_id = t.id) AS chats_count`).
		Joins("JOIN tutor_agents a ON a.id = t.agent_id").
		Where("t.class_id = ?", classID).Order("t.created_at DESC, t.id DESC").Scan(&out).Error
	return out, err
}

func (r *adminCatalogRepository) SetInviteCode(ctx context.Context, classID uuid.UUID, code string, expires time.Time) (bool, error) {
	err := r.db.WithContext(ctx).Model(&model.Class{}).Where("id = ?", classID).
		Updates(map[string]any{"invite_code": code, "invite_expires_at": expires}).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return false, nil
	}
	return err == nil, err
}

func (r *adminCatalogRepository) ClassByInviteCode(ctx context.Context, code string) (*model.Class, error) {
	return findOne[model.Class](r.db.WithContext(ctx).Omit("Owner").Where("invite_code = ?", code))
}

func (r *adminCatalogRepository) Students(ctx context.Context, classID uuid.UUID) ([]ClassStudentRow, error) {
	var out []ClassStudentRow
	err := r.db.WithContext(ctx).Table("enrollments AS e").
		Select(`u.id AS student_id, u.full_name, u.email, u.id_number, u.status, e.enrolled_at,
			(SELECT count(DISTINCT s.task_id) FROM chat_sessions s JOIN tasks t ON t.id = s.task_id
				WHERE s.student_id = u.id AND t.class_id = e.class_id) AS chats_count,
			CASE WHEN la.is_final AND la.mc_max + la.essay_max > 0
				THEN round((la.mc_score + la.essay_score) * 100.0 / (la.mc_max + la.essay_max))::int END AS literacy_score,
			COALESCE(NOT la.is_final, false) AS literacy_grading`).
		Joins("JOIN users u ON u.id = e.student_id").
		Joins("LEFT JOIN literacy_attempts la ON la.student_id = u.id AND la.status = 'SUBMITTED'").
		Where("e.class_id = ?", classID).
		Order("u.full_name ASC, u.id ASC").Scan(&out).Error
	return out, err
}

func (r *adminCatalogRepository) RemoveStudent(ctx context.Context, classID, studentID uuid.UUID) (bool, error) {
	res := r.db.WithContext(ctx).Where("class_id = ? AND student_id = ?", classID, studentID).Delete(&model.Enrollment{})
	return res.RowsAffected > 0, res.Error
}

func (r *adminCatalogRepository) Chats(ctx context.Context, classID uuid.UUID) ([]ClassChatRow, error) {
	var out []ClassChatRow
	err := r.db.WithContext(ctx).Table("chat_sessions AS s").
		Select(`s.student_id, u.full_name AS student_name, u.id_number, s.task_id, t.title AS task_title,
			count(DISTINCT s.id) AS sessions,
			count(h.id) FILTER (WHERE h.role = 'USER') AS prompts,
			max(COALESCE(h.created_at, s.created_at)) AS last_at`).
		Joins("JOIN tasks t ON t.id = s.task_id").
		Joins("JOIN users u ON u.id = s.student_id").
		Joins("LEFT JOIN chat_histories h ON h.session_id = s.id").
		Where("t.class_id = ?", classID).
		Group("s.student_id, u.full_name, u.id_number, s.task_id, t.title, t.created_at").
		Order("u.full_name ASC, s.student_id, t.created_at DESC, s.task_id").
		Scan(&out).Error
	return out, err
}

func (r *adminCatalogRepository) Transcript(ctx context.Context, studentID, taskID uuid.UUID) ([]TranscriptMessage, error) {
	var out []TranscriptMessage
	err := r.db.WithContext(ctx).Table("chat_histories AS h").
		Select("h.session_id, h.role, h.content, h.status, h.created_at").
		Joins("JOIN chat_sessions s ON s.id = h.session_id").
		Where("s.student_id = ? AND s.task_id = ? AND h.role IN ('USER', 'ASSISTANT')", studentID, taskID).
		// A reply that failed before any text arrived is an empty row: not
		// something the admin should see as a message.
		Where("h.role = 'USER' OR btrim(h.content) <> ''").
		Order("s.created_at ASC, s.id, h.message_index ASC NULLS LAST, h.created_at ASC").
		Scan(&out).Error
	return out, err
}
