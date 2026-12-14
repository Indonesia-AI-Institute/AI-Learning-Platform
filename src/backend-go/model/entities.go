package model

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// These structs map the tables created by the Python backend's Alembic
// migrations (src/backend/alembic). This service never creates or alters
// them, so every column is listed explicitly and nothing relies on GORM
// defaults: the schema has no database default for ids, flags, status or
// token counts (SQLAlchemy supplied them in Python), so the code here does.

// UserRole is stored as the enum member name (STUDENT/TEACHER/ADMIN), the
// way SQLAlchemy's Enum type stores it; the API uses the lowercase value.
type UserRole string

const (
	RoleStudent UserRole = "STUDENT"
	RoleTeacher UserRole = "TEACHER"
	RoleAdmin   UserRole = "ADMIN"
)

func (r UserRole) APIValue() string { return strings.ToLower(string(r)) }

// RoleFromAPI converts "student"/"teacher"/"admin" to the stored form.
func RoleFromAPI(v string) UserRole { return UserRole(strings.ToUpper(v)) }

// UserStatus is an account's approval state. Only ACTIVE accounts can sign
// in; a registration starts PENDING until an admin approves it.
type UserStatus string

const (
	StatusPending   UserStatus = "PENDING"
	StatusActive    UserStatus = "ACTIVE"
	StatusRejected  UserStatus = "REJECTED"
	StatusSuspended UserStatus = "SUSPENDED"
)

func (s UserStatus) APIValue() string { return strings.ToLower(string(s)) }

func StatusFromAPI(v string) UserStatus { return UserStatus(strings.ToUpper(v)) }

type MessageRole string

const (
	MessageRoleUser      MessageRole = "USER"
	MessageRoleAssistant MessageRole = "ASSISTANT"
	MessageRoleSystem    MessageRole = "SYSTEM"
)

func (r MessageRole) APIValue() string { return strings.ToLower(string(r)) }

type MessageStatus string

const (
	MessageCompleted MessageStatus = "COMPLETED"
	MessageStreaming MessageStatus = "STREAMING"
	MessageAborted   MessageStatus = "ABORTED"
)

type User struct {
	ID                 uuid.UUID `gorm:"type:uuid;primaryKey"`
	FullName           string
	Email              string
	HashedPassword     string
	Role               UserRole
	Status             UserStatus
	IDNumber           *string
	MustChangePassword bool
	// Audit trail for the last status change: which admin made it, and when.
	StatusChangedBy *uuid.UUID
	StatusChangedAt *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	IsDeleted       bool
	DeletedAt       *time.Time
}

func (User) TableName() string { return "users" }

func (u *User) IsAdmin() bool { return u.Role == RoleAdmin }

// ManagesClasses is true for the roles that create and run classes and
// tasks: teachers (their own) and admins (everyone's).
func (u *User) ManagesClasses() bool { return u.Role == RoleTeacher || u.Role == RoleAdmin }

// Manages reports whether the user may manage a class: its owner, or any
// admin.
func (u *User) Manages(c *Class) bool {
	return c != nil && (u.Role == RoleAdmin || (u.Role == RoleTeacher && c.OwnerID == u.ID))
}

// TeacherScope is the owner_id that queries over classes must be limited
// to for this user, or nil when an admin may see every teacher's data.
func (u *User) TeacherScope() *uuid.UUID {
	if u.Role == RoleAdmin {
		return nil
	}
	id := u.ID
	return &id
}

// Class is the unit of everything (PRD p.5): it owns its students, tasks,
// materials and chats. Its state comes from the dates (see ClassState).
type Class struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	Number      int       `gorm:"->"` // identity, assigned by Postgres; shown as CLS-0001
	OwnerID     uuid.UUID `gorm:"type:uuid"`
	Name        string
	Description *string
	// StartDate and EndDate are DATE columns: a day in the school's time
	// zone, held as midnight UTC.
	StartDate time.Time `gorm:"type:date"`
	EndDate   time.Time `gorm:"type:date"`
	// InviteCode is what students join with until InviteExpiresAt.
	InviteCode      *string
	InviteExpiresAt *time.Time
	CreatedAt       *time.Time

	Owner *User `gorm:"foreignKey:OwnerID"`
}

func (Class) TableName() string { return "classes" }

type Enrollment struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey"`
	StudentID  uuid.UUID `gorm:"type:uuid"`
	ClassID    uuid.UUID `gorm:"type:uuid"`
	EnrolledAt *time.Time
}

func (Enrollment) TableName() string { return "enrollments" }

type Task struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	ClassID     uuid.UUID `gorm:"type:uuid"`
	Title       string
	Description *string
	DueDate     *time.Time
	IsActive    bool
	// AgentID is the tutor agent its chats use (required).
	AgentID uuid.UUID `gorm:"type:uuid"`
	// EndedProcessedAt is set once the ended-task check's job has locked
	// the task's chats (E-2..E-4), and cleared when its end moves into
	// the future (E-5).
	EndedProcessedAt *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func (Task) TableName() string { return "tasks" }

// ClassMaterial is a file in a class's Materials tab: download only (PRD
// T-11). The bytes live in object storage under ObjectKey (D-010).
type ClassMaterial struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	ClassID     uuid.UUID `gorm:"type:uuid"`
	FileName    string
	FileType    string
	SizeBytes   int64
	ObjectKey   string
	ContentType string
	UploadedBy  *uuid.UUID `gorm:"type:uuid"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (ClassMaterial) TableName() string { return "class_materials" }

// TaskImage is an image in a task's instructions (PRD p.7: PNG, JPG or
// WebP, up to 5 MB, at most 10 per task), stored under ObjectKey (D-010).
// TaskID is nil until a save uses it; unattached images are swept after a
// day (D-012).
type TaskImage struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey"`
	ClassID     uuid.UUID  `gorm:"type:uuid"`
	TaskID      *uuid.UUID `gorm:"type:uuid"`
	ObjectKey   string
	ContentType string
	SizeBytes   int64
	UploadedBy  *uuid.UUID `gorm:"type:uuid"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (TaskImage) TableName() string { return "task_images" }

// TutorAgent is a named set of instructions for the AI tutor; a task picks
// one. Number is shown as AGT-0001.
type TutorAgent struct {
	ID            uuid.UUID `gorm:"type:uuid;primaryKey"`
	Number        int       `gorm:"->"` // identity, assigned by Postgres
	Name          string
	Description   *string
	Persona       string
	Approach      string
	Guardrails    string
	ResponseStyle string
	OwnerID       *uuid.UUID `gorm:"type:uuid"`
	IsShared      bool
	IsDefault     bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (TutorAgent) TableName() string { return "tutor_agents" }

// ChatSession is the chat of one student on one task (PRD p.6: one per
// student per task, unique in the schema, D-024). Its status is derived
// (ChatStatusOf). Title, IsActive and EndedAt belong to the retired session
// model: still in the table, no longer written or read.
type ChatSession struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	StudentID uuid.UUID `gorm:"type:uuid"`
	TaskID    uuid.UUID `gorm:"type:uuid"`
	Title     *string
	IsActive  bool
	EndedAt   *time.Time
	// CompletedAt and CompletedBy are set together: by the student's
	// Complete task (final) or by the task's end (undone by an extension).
	CompletedAt *time.Time
	CompletedBy *ChatCompletedBy
	CreatedAt   time.Time
	UpdatedAt   time.Time

	Task *Task `gorm:"foreignKey:TaskID"`
}

func (ChatSession) TableName() string { return "chat_sessions" }

type ChatHistory struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey"`
	SessionID    uuid.UUID  `gorm:"type:uuid"`
	UserID       *uuid.UUID `gorm:"type:uuid"`
	Role         MessageRole
	Content      string
	TokenCount   *int
	MessageIndex *int
	Status       MessageStatus
	ModelName    *string
	ProviderName *string
	InputTokens  int
	OutputTokens int
	LatencyMs    int
	// MessageMetadata is a JSON column; kept as text so it round-trips
	// exactly as written.
	MessageMetadata *string `gorm:"type:json"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (ChatHistory) TableName() string { return "chat_histories" }

type PromptClassification struct {
	ID             uuid.UUID `gorm:"type:uuid;primaryKey"`
	ChatHistoryID  uuid.UUID `gorm:"type:uuid"`
	SessionID      uuid.UUID `gorm:"type:uuid"`
	StudentID      uuid.UUID `gorm:"type:uuid"`
	TaskID         uuid.UUID `gorm:"type:uuid"`
	IsDirectAnswer bool
	IsExplanation  bool
	IsStepByStep   bool
	IsExample      bool
	IsRewrite      bool
	IsFeedback     bool
	IsSummary      bool
	IsTranslation  bool
	IsBrainstorm   bool
	CreatedAt      *time.Time
}

func (PromptClassification) TableName() string { return "prompt_classifications" }

type SessionAnalytics struct {
	ID                     uuid.UUID `gorm:"type:uuid;primaryKey"`
	ChatSessionID          uuid.UUID `gorm:"type:uuid"`
	UserID                 uuid.UUID `gorm:"type:uuid"`
	TaskID                 uuid.UUID `gorm:"type:uuid"`
	PromptTokens           int
	CompletionTokens       int
	TotalTokens            int
	FinishReason           *string
	TotalPrompts           int
	AvgPromptLength        float64
	SessionDurationSeconds int
	CreatedAt              *time.Time
	UpdatedAt              *time.Time
}

func (SessionAnalytics) TableName() string { return "session_analytics" }

// TokenBlacklist.revoked_at is "timestamp without time zone" holding UTC.
type TokenBlacklist struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	Token     string
	RevokedAt *time.Time `gorm:"type:timestamp"`
}

func (TokenBlacklist) TableName() string { return "token_blacklist" }

// ClassificationFlags are the nine prompt categories.
type ClassificationFlags struct {
	DirectAnswer bool
	Explanation  bool
	StepByStep   bool
	Example      bool
	Rewrite      bool
	Feedback     bool
	Summary      bool
	Translation  bool
	Brainstorm   bool
}
