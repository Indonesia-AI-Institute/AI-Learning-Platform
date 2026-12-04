package model

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// Response bodies, field for field and in the same order as the Python
// backend's pydantic response models (or, where a route returns a plain
// dict, that dict). PyTime renders like a pydantic datetime ("...Z"),
// IsoTime like datetime.isoformat() ("...+00:00").

// TokenResponse adds role and must_change_password to the Python body so
// the web app can route straight to the dashboard or to the set-password
// page after signing in.
type TokenResponse struct {
	AccessToken        string `json:"access_token"`
	TokenType          string `json:"token_type"`
	Role               string `json:"role"`
	MustChangePassword bool   `json:"must_change_password"`
}

type UserResponse struct {
	ID                 uuid.UUID    `json:"id"`
	FullName           string       `json:"full_name"`
	Email              string       `json:"email"`
	Role               string       `json:"role"`
	Status             string       `json:"status"`
	IDNumber           *string      `json:"id_number"`
	MustChangePassword bool         `json:"must_change_password"`
	CreatedAt          utils.PyTime `json:"created_at"`
	UpdatedAt          utils.PyTime `json:"updated_at"`
}

func NewUserResponse(u *User) UserResponse {
	return UserResponse{
		ID: u.ID, FullName: u.FullName, Email: u.Email, Role: u.Role.APIValue(), Status: u.Status.APIValue(),
		IDNumber: u.IDNumber, MustChangePassword: u.MustChangePassword,
		CreatedAt: utils.PyTime{Time: u.CreatedAt}, UpdatedAt: utils.PyTime{Time: u.UpdatedAt},
	}
}

func NewUserResponses(us []User) []UserResponse {
	out := make([]UserResponse, len(us))
	for i := range us {
		out[i] = NewUserResponse(&us[i])
	}
	return out
}

// AdminUserRow is one row of the admin users table: a user plus the two
// columns that table shows and /auth/* does not. It wraps UserResponse
// rather than extending it, so the auth contract stays unchanged.
//
// The columns are structured, not pre-formatted ("4 classes", "All
// classes"): the web app, not the API, decides the wording, which this
// Indonesian-market product needs. An admin's row carries neither column
// — the web app renders "every class" from the role alone.
type AdminUserRow struct {
	UserResponse
	// ClassCount is how many classes a teacher teaches. Zero for other roles.
	ClassCount int `json:"class_count"`
	// ClassNames are the classes a student is enrolled in. Empty for others.
	ClassNames []string `json:"class_names"`
	// LastActive is the most recent chat activity, null when there is none —
	// which is normal for teachers and admins, who do not chat.
	LastActive *utils.IsoTime `json:"last_active"`
}

// NewAdminUserRow is a row with no aggregates yet; ClassNames starts empty
// rather than nil, so it serialises as [] and never as null.
func NewAdminUserRow(u *User) AdminUserRow {
	return AdminUserRow{UserResponse: NewUserResponse(u), ClassNames: []string{}}
}

// AdminUserDetail is the admin user-detail screen's header: the account,
// the same class columns as the users table, who last changed the
// account's status, and a small activity rollup. It wraps UserResponse
// for the same reason AdminUserRow does — the auth contract stays
// unchanged.
//
// The screen's session list and prompt-category breakdown are not here.
// They are already served by GET /chat/teacher/student/:student_id/sessions
// and GET /analytics/student/:student_id/classifications, which an admin
// may call (TeacherGuard admits admins), so the web app asks those
// directly.
type AdminUserDetail struct {
	UserResponse
	// The class columns, as in AdminUserRow: a count for a teacher, names
	// for a student.
	ClassCount int      `json:"class_count"`
	ClassNames []string `json:"class_names"`
	// StatusChangedAt and StatusChangedByName are the last status change
	// an admin made to this account, and the name of the admin who made
	// it. Both are null for an account whose status no admin has changed
	// — every account created before the audit columns existed — and the
	// name alone is null when the admin's record can no longer be read.
	// The name, not the id: the screen shows a person.
	StatusChangedAt     *utils.IsoTime `json:"status_changed_at"`
	StatusChangedByName *string        `json:"status_changed_by_name"`
	// The activity rollup, as /analytics/me computes it for the user
	// themselves.
	TotalSessions int64 `json:"total_sessions"`
	TotalPrompts  int64 `json:"total_prompts"`
	// The literacy figures the screen has a place for. There is no
	// literacy backend yet, so both are always null; they are in the body
	// now so the web app needs no change when they start carrying a
	// score, and null is not 0, which would read as a real result.
	AILiteracyScore      *float64 `json:"ai_literacy_score"`
	GeneralLiteracyScore *float64 `json:"general_literacy_score"`
}

// AccountDetail is the "detail" of a 403 that the web app acts on by its
// code: account_pending, account_rejected, account_suspended or
// password_change_required.
type AccountDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// UserWithPassword answers an admin who created a user or reset a
// password: the temporary password is shown this once and never stored in
// clear.
type UserWithPassword struct {
	User              UserResponse `json:"user"`
	TemporaryPassword string       `json:"temporary_password"`
}

// ImportRow is one row of a bulk user import as the admin's preview
// shows it: what was read from the file, and the reason it cannot be
// imported — empty when the row is fine.
type ImportRow struct {
	Line     int    `json:"line"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	IDNumber string `json:"id_number"`
	Role     string `json:"role"`
	Problem  string `json:"problem"`
}

// ImportPreview answers the import wizard's dry run: the verdict on
// every row, and nothing created.
type ImportPreview struct {
	Rows []ImportRow `json:"rows"`
}

// ImportedPassword is one account an import created and the password it
// was given, shown this once and never stored in clear.
type ImportedPassword struct {
	Email             string `json:"email"`
	TemporaryPassword string `json:"temporary_password"`
}

// ImportResult is what an import did. Created and Skipped always add up
// to the number of rows, and every skipped row carries its reason, so a
// partly finished import cannot read as a complete one.
type ImportResult struct {
	Created   int                `json:"created"`
	Skipped   int                `json:"skipped"`
	Passwords []ImportedPassword `json:"passwords"`
	Rows      []ImportRow        `json:"rows"`
}

type UserSummary struct {
	Pending   int64 `json:"pending"`
	Active    int64 `json:"active"`
	Rejected  int64 `json:"rejected"`
	Suspended int64 `json:"suspended"`
	// Active accounts by role.
	Teachers int64 `json:"teachers"`
	Students int64 `json:"students"`
	Admins   int64 `json:"admins"`
	Courses  int64 `json:"courses"`
	Classes  int64 `json:"classes"`
}

type SetupStatus struct {
	SetupRequired bool `json:"setup_required"`
}

type TeacherInfo struct {
	ID       uuid.UUID `json:"id"`
	FullName string    `json:"full_name"`
}

type CourseResponse struct {
	ID          uuid.UUID     `json:"id"`
	TeacherID   uuid.UUID     `json:"teacher_id"`
	Title       string        `json:"title"`
	Description *string       `json:"description"`
	IsActive    bool          `json:"is_active"`
	CreatedAt   *utils.PyTime `json:"created_at"`
	Teacher     *TeacherInfo  `json:"teacher"`
}

func NewCourseResponse(c *Course) CourseResponse {
	r := CourseResponse{
		ID: c.ID, TeacherID: c.TeacherID, Title: c.Title, Description: c.Description,
		IsActive: deref(c.IsActive), CreatedAt: utils.PyTimePtr(c.CreatedAt),
	}
	if c.Teacher != nil {
		r.Teacher = &TeacherInfo{ID: c.Teacher.ID, FullName: c.Teacher.FullName}
	}
	return r
}

type CourseInfo struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
}

type ClassResponse struct {
	ID          uuid.UUID   `json:"id"`
	CourseID    uuid.UUID   `json:"course_id"`
	Name        string      `json:"name"`
	Description *string     `json:"description"`
	IsActive    bool        `json:"is_active"`
	Course      *CourseInfo `json:"course"`
}

func NewClassResponse(c *Class) ClassResponse {
	r := ClassResponse{
		ID: c.ID, CourseID: c.CourseID, Name: c.Name, Description: c.Description, IsActive: deref(c.IsActive),
	}
	if c.Course != nil {
		r.Course = &CourseInfo{ID: c.Course.ID, Title: c.Course.Title}
	}
	return r
}

type EnrollmentResponse struct {
	ID         uuid.UUID     `json:"id"`
	StudentID  uuid.UUID     `json:"student_id"`
	ClassID    uuid.UUID     `json:"class_id"`
	EnrolledAt *utils.PyTime `json:"enrolled_at"`
}

func NewEnrollmentResponse(e *Enrollment) EnrollmentResponse {
	return EnrollmentResponse{ID: e.ID, StudentID: e.StudentID, ClassID: e.ClassID, EnrolledAt: utils.PyTimePtr(e.EnrolledAt)}
}

type ClassInfo struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type TaskResponse struct {
	ID          uuid.UUID     `json:"id"`
	Title       string        `json:"title"`
	Description *string       `json:"description"`
	DueDate     *utils.PyTime `json:"due_date"`
	IsActive    bool          `json:"is_active"`
	CourseID    uuid.UUID     `json:"course_id"`
	ClassID     *uuid.UUID    `json:"class_id"`
	ClassInfo   *ClassInfo    `json:"class_info"`
	// AgentID is the task's tutor agent; null follows the default. Go only.
	AgentID *uuid.UUID `json:"agent_id"`
}

// NewTaskResponse renders a task with an explicit class (the Python
// _build_response); pass nil to use the task's own class_id and no
// class_info, which is what create and update return.
func NewTaskResponse(t *Task, class *Class, useClass bool) TaskResponse {
	r := TaskResponse{
		ID: t.ID, Title: t.Title, Description: t.Description, DueDate: utils.PyTimePtr(t.DueDate),
		IsActive: t.IsActive, CourseID: t.CourseID, ClassID: t.ClassID, AgentID: t.AgentID,
	}
	if useClass {
		r.ClassID = nil
		if class != nil {
			id := class.ID
			r.ClassID = &id
			r.ClassInfo = &ClassInfo{ID: class.ID, Name: class.Name}
		}
	}
	return r
}

type ChatSessionResponse struct {
	ID        uuid.UUID     `json:"id"`
	StudentID uuid.UUID     `json:"student_id"`
	TaskID    uuid.UUID     `json:"task_id"`
	Title     *string       `json:"title"`
	IsActive  bool          `json:"is_active"`
	EndedAt   *utils.PyTime `json:"ended_at"`
}

func NewChatSessionResponse(s *ChatSession) ChatSessionResponse {
	return ChatSessionResponse{
		ID: s.ID, StudentID: s.StudentID, TaskID: s.TaskID, Title: s.Title, IsActive: s.IsActive,
		EndedAt: utils.PyTimePtr(s.EndedAt),
	}
}

type ChatMessageItem struct {
	Role      string       `json:"role"`
	Content   string       `json:"content"`
	CreatedAt utils.PyTime `json:"created_at"`
}

type ChatHistoryResponse struct {
	SessionID uuid.UUID         `json:"session_id"`
	Messages  []ChatMessageItem `json:"messages"`
}

func NewChatHistoryResponse(sessionID uuid.UUID, msgs []ChatHistory) ChatHistoryResponse {
	items := make([]ChatMessageItem, len(msgs))
	for i, m := range msgs {
		items[i] = ChatMessageItem{Role: m.Role.APIValue(), Content: m.Content, CreatedAt: utils.PyTime{Time: m.CreatedAt}}
	}
	return ChatHistoryResponse{SessionID: sessionID, Messages: items}
}

// TeacherSessionItem is a plain dict in the Python route, hence IsoTime.
type TeacherSessionItem struct {
	ID        string         `json:"id"`
	StudentID string         `json:"student_id"`
	TaskID    string         `json:"task_id"`
	TaskTitle *string        `json:"task_title"`
	Title     *string        `json:"title"`
	IsActive  bool           `json:"is_active"`
	CreatedAt utils.IsoTime  `json:"created_at"`
	EndedAt   *utils.IsoTime `json:"ended_at"`
}

type ChatResponse struct {
	ResponseText string         `json:"response_text"`
	Usage        map[string]int `json:"usage"`
	FinishReason *string        `json:"finish_reason"`
}

type AnalyticsResponse struct {
	TotalSessions         int64         `json:"total_sessions"`
	TotalPrompts          int64         `json:"total_prompts"`
	TotalPromptTokens     int64         `json:"total_prompt_tokens"`
	TotalCompletionTokens int64         `json:"total_completion_tokens"`
	TotalTokens           int64         `json:"total_tokens"`
	AvgPromptLength       utils.PyFloat `json:"avg_prompt_length"`
	TotalDurationSeconds  int64         `json:"total_duration_seconds"`
	LastActive            *utils.PyTime `json:"last_active"`
}

type StudentAnalytics struct {
	StudentID            string         `json:"student_id"`
	TotalSessions        int64          `json:"total_sessions"`
	TotalPrompts         int64          `json:"total_prompts"`
	TotalTokens          int64          `json:"total_tokens"`
	AvgPromptLength      utils.PyFloat  `json:"avg_prompt_length"`
	TotalDurationSeconds int64          `json:"total_duration_seconds"`
	LastActive           *utils.IsoTime `json:"last_active"`
}

type ClassificationStats struct {
	TotalPrompts    int64         `json:"total_prompts"`
	DirectAnswerPct utils.PyFloat `json:"direct_answer_pct"`
	ExplanationPct  utils.PyFloat `json:"explanation_pct"`
	StepByStepPct   utils.PyFloat `json:"step_by_step_pct"`
	ExamplePct      utils.PyFloat `json:"example_pct"`
	RewritePct      utils.PyFloat `json:"rewrite_pct"`
	FeedbackPct     utils.PyFloat `json:"feedback_pct"`
	SummaryPct      utils.PyFloat `json:"summary_pct"`
	TranslationPct  utils.PyFloat `json:"translation_pct"`
	BrainstormPct   utils.PyFloat `json:"brainstorm_pct"`
	StudentID       *string       `json:"student_id,omitempty"`
	StudentName     *string       `json:"student_name,omitempty"`
}

type SessionAnalyticsDetail struct {
	SessionID              string         `json:"session_id"`
	StudentID              string         `json:"student_id"`
	TaskID                 string         `json:"task_id"`
	TotalPrompts           int            `json:"total_prompts"`
	AvgPromptLength        utils.PyFloat  `json:"avg_prompt_length"`
	SessionDurationSeconds int            `json:"session_duration_seconds"`
	PromptTokens           int            `json:"prompt_tokens"`
	CompletionTokens       int            `json:"completion_tokens"`
	TotalTokens            int            `json:"total_tokens"`
	FinishReason           *string        `json:"finish_reason"`
	CreatedAt              *utils.IsoTime `json:"created_at"`
	UpdatedAt              *utils.IsoTime `json:"updated_at"`
}

func deref(b *bool) bool { return b != nil && *b }

// TutorAgentResponse is a tutor agent as the admin screen and the task
// form's agent picker read it. Code is the number as the screen shows it
// (AGT-0001); an admin types it to confirm a delete.
type TutorAgentResponse struct {
	ID            uuid.UUID    `json:"id"`
	Code          string       `json:"code"`
	Name          string       `json:"name"`
	Description   *string      `json:"description"`
	Persona       string       `json:"persona"`
	Approach      string       `json:"approach"`
	Guardrails    string       `json:"guardrails"`
	ResponseStyle string       `json:"response_style"`
	OwnerID       *uuid.UUID   `json:"owner_id"`
	OwnerName     *string      `json:"owner_name"`
	OwnerRole     *string      `json:"owner_role"`
	IsShared      bool         `json:"is_shared"`
	IsDefault     bool         `json:"is_default"`
	TasksCount    int64        `json:"tasks_count"`
	CreatedAt     utils.PyTime `json:"created_at"`
	UpdatedAt     utils.PyTime `json:"updated_at"`
}

func NewTutorAgentResponse(a *TutorAgent, ownerName *string, ownerRole *UserRole, tasks int64) TutorAgentResponse {
	r := TutorAgentResponse{
		ID: a.ID, Code: fmt.Sprintf("AGT-%04d", a.Number), Name: a.Name, Description: a.Description,
		Persona: a.Persona, Approach: a.Approach, Guardrails: a.Guardrails, ResponseStyle: a.ResponseStyle,
		OwnerID: a.OwnerID, OwnerName: ownerName, IsShared: a.IsShared, IsDefault: a.IsDefault, TasksCount: tasks,
		CreatedAt: utils.PyTime{Time: a.CreatedAt}, UpdatedAt: utils.PyTime{Time: a.UpdatedAt},
	}
	if ownerRole != nil {
		role := ownerRole.APIValue()
		r.OwnerRole = &role
	}
	return r
}
