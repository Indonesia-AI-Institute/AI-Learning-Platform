package model

import (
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
}

// NewTaskResponse renders a task with an explicit class (the Python
// _build_response); pass nil to use the task's own class_id and no
// class_info, which is what create and update return.
func NewTaskResponse(t *Task, class *Class, useClass bool) TaskResponse {
	r := TaskResponse{
		ID: t.ID, Title: t.Title, Description: t.Description, DueDate: utils.PyTimePtr(t.DueDate),
		IsActive: t.IsActive, CourseID: t.CourseID, ClassID: t.ClassID,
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
