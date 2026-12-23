package model

import (
	"fmt"
	"strings"
	"time"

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

// MeResponse is GET /auth/me: the user, and whether they are held at the
// literacy test (G-2), so the web app shows only the test.
type MeResponse struct {
	UserResponse
	LiteracyTestRequired bool `json:"literacy_test_required"`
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
	// Literacy is a student's one literacy result (PRD A-4, D-021: one
	// score, not the design's two); null for teachers and admins.
	Literacy *AdminUserLiteracy `json:"literacy"`
	// RecentChats is a student's newest chats; empty for other roles.
	// The transcript link waits for WP-6's chat review (D-021).
	RecentChats []AdminUserChat `json:"recent_chats"`
	// RoleOptions says, for each role, whether the account may move to it
	// now and why not (PRD p.4: the role is fixed once the user has class
	// data; R-1; your own role). The server checks again on change.
	RoleOptions []RoleOption `json:"role_options"`
}

// Literacy result states for the admin user detail.
const (
	LiteracyNotTaken   = "not_taken"
	LiteracyInProgress = "in_progress"
	LiteracyGrading    = "grading"
	LiteracyFinal      = "final"
)

// AdminUserLiteracy is a student's literacy test as the admin sees it.
// Score and Percent are set only when the result is final.
type AdminUserLiteracy struct {
	Status      string         `json:"status"`
	Score       *int           `json:"score"`
	MaxScore    *int           `json:"max_score"`
	Percent     *int           `json:"percent"`
	SubmittedAt *utils.IsoTime `json:"submitted_at"`
}

type AdminUserChat struct {
	SessionID uuid.UUID     `json:"session_id"`
	TaskTitle string        `json:"task_title"`
	ClassName string        `json:"class_name"`
	At        utils.IsoTime `json:"at"`
	Messages  int64         `json:"messages"`
}

type RoleOption struct {
	Role    string  `json:"role"`
	Allowed bool    `json:"allowed"`
	Reason  *string `json:"reason"`
}

// AdminDashboard is GET /admin/dashboard: the PRD's cards (A-1, DASH)
// and the design's two panels (D-021), every figure filled (WP-10, D-032).
type AdminDashboard struct {
	People               AdminPeople          `json:"people"`
	Classes              AdminClassCounts     `json:"classes"`
	Activity             AdminActivity        `json:"activity"`
	ICAPMix              AdminICAPMix         `json:"icap_mix"`
	NeedsAttention       AdminNeedsAttention  `json:"needs_attention"`
	Literacy             AdminLiteracy        `json:"literacy"`
	PendingRegistrations []UserResponse       `json:"pending_registrations"`
	RecentAttempts       []AdminRecentAttempt `json:"recent_attempts"`
}

// AdminPeople counts active accounts by role, registrations waiting for
// approval, and every account that was not rejected (the design's Users
// card, D-034: total; approved = the active ones).
type AdminPeople struct {
	Total    int64 `json:"total"`
	Admins   int64 `json:"admins"`
	Teachers int64 `json:"teachers"`
	Students int64 `json:"students"`
	Pending  int64 `json:"pending"`
}

type AdminClassCounts struct {
	Active   int `json:"active"`
	Upcoming int `json:"upcoming"`
	Ended    int `json:"ended"`
}

// AdminLiteracy is the design's two literacy cards (D-034): attempts
// submitted in the last 7 school days, and the mean final score in whole
// percents (nil when no student has a final score).
type AdminLiteracy struct {
	Attempts7d   int64 `json:"attempts_7d"`
	AverageScore *int  `json:"average_score"`
}

// AdminActivity is the last 7 school days, today included.
type AdminActivity struct {
	ChatsStarted   int64 `json:"chats_started_7d"`
	ChatsCompleted int64 `json:"chats_completed_7d"`
}

// AdminICAPMix is the chats completed in the last 30 days by effective
// level (D-032 Q-1): counts and whole percents that add up to 100 when any
// chat is classified. Chats with no level yet are only counted apart.
type AdminICAPMix struct {
	Classified    int64            `json:"classified"`
	NotClassified int64            `json:"not_classified"`
	Levels        AdminICAPLevels  `json:"levels"`
	Percent       AdminICAPPercent `json:"percent"`
}

type AdminICAPLevels struct {
	Interactive  int64 `json:"interactive"`
	Constructive int64 `json:"constructive"`
	Active       int64 `json:"active"`
	Passive      int64 `json:"passive"`
}

type AdminICAPPercent struct {
	Interactive  int `json:"interactive"`
	Constructive int `json:"constructive"`
	Active       int `json:"active"`
	Passive      int `json:"passive"`
}

type AdminNeedsAttention struct {
	PendingRegistrations      int64 `json:"pending_registrations"`
	AttemptsWaitingGrading    int64 `json:"attempts_waiting_grading"`
	UnreachableProviders      int64 `json:"unreachable_providers"`
	FailingClassificationJobs int64 `json:"failing_classification_jobs"`
	// FailingSchedulerJobs is the Scheduler alert (SC-5, D-032 Q-3).
	FailingSchedulerJobs int64 `json:"failing_scheduler_jobs"`
}

// AdminRecentAttempt is a submitted literacy attempt; Score and Percent
// are null until the result is final ("Grading").
type AdminRecentAttempt struct {
	AttemptID   uuid.UUID     `json:"attempt_id"`
	StudentID   uuid.UUID     `json:"student_id"`
	StudentName string        `json:"student_name"`
	ClassNames  []string      `json:"class_names"`
	Score       *int          `json:"score"`
	MaxScore    int           `json:"max_score"`
	Percent     *int          `json:"percent"`
	IsFinal     bool          `json:"is_final"`
	SubmittedAt utils.IsoTime `json:"submitted_at"`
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
	// PasswordFromFile says the row brought its own password (the
	// optional column); the password itself is never sent back.
	PasswordFromFile bool   `json:"password_from_file"`
	Problem          string `json:"problem"`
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
	Classes  int64 `json:"classes"`
}

type SetupStatus struct {
	SetupRequired bool `json:"setup_required"`
}

type TeacherInfo struct {
	ID       uuid.UUID `json:"id"`
	FullName string    `json:"full_name"`
}

// ClassResponse is a class as the teacher routes return it.
type ClassResponse struct {
	ID          uuid.UUID     `json:"id"`
	Code        string        `json:"code"`
	Name        string        `json:"name"`
	Description *string       `json:"description"`
	OwnerID     uuid.UUID     `json:"owner_id"`
	Owner       *TeacherInfo  `json:"owner"`
	StartDate   string        `json:"start_date"`
	EndDate     string        `json:"end_date"`
	State       string        `json:"state"` // upcoming | active | ended
	CreatedAt   *utils.PyTime `json:"created_at"`
}

func NewClassResponse(c *Class, now time.Time) ClassResponse {
	r := ClassResponse{
		ID: c.ID, Code: ClassCode(c.Number), Name: c.Name, Description: c.Description, OwnerID: c.OwnerID,
		StartDate: FormatDate(c.StartDate), EndDate: FormatDate(c.EndDate),
		State: ClassState(c.StartDate, c.EndDate, now), CreatedAt: utils.PyTimePtr(c.CreatedAt),
	}
	if c.Owner != nil {
		r.Owner = &TeacherInfo{ID: c.Owner.ID, FullName: c.Owner.FullName}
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
	ClassID     uuid.UUID     `json:"class_id"`
	ClassInfo   *ClassInfo    `json:"class_info"`
	AgentID     uuid.UUID     `json:"agent_id"`
	CreatedAt   utils.PyTime  `json:"created_at"`
	// EndsAt and Ended follow E-1 (TaskEnd); set when the class is known.
	EndsAt *utils.PyTime `json:"ends_at"`
	Ended  bool          `json:"ended"`
	// MyStatus and MyChatID are the student's own (S-4); absent for
	// teachers and admins.
	MyStatus *ChatStatus `json:"my_status,omitempty"`
	MyChatID *uuid.UUID  `json:"my_chat_id,omitempty"`
}

// NewTaskResponse renders a task; class, when given, fills class_info and
// the task's end.
func NewTaskResponse(t *Task, class *Class) TaskResponse {
	r := TaskResponse{
		ID: t.ID, Title: t.Title, Description: t.Description, DueDate: utils.PyTimePtr(t.DueDate),
		IsActive: t.IsActive, ClassID: t.ClassID, AgentID: t.AgentID, CreatedAt: utils.PyTime{Time: t.CreatedAt},
	}
	if class != nil {
		r.ClassInfo = &ClassInfo{ID: class.ID, Name: class.Name}
		end := TaskEnd(t, class)
		r.EndsAt = &utils.PyTime{Time: end}
		r.Ended = TaskEnded(t, class, utils.Now())
	}
	return r
}

// ChatSessionResponse is a student's chat on a task (one per task, D-024)
// with its derived status (PRD p.7) and, when it takes no messages, why
// (PRD p.26).
type ChatSessionResponse struct {
	ID             uuid.UUID     `json:"id"`
	StudentID      uuid.UUID     `json:"student_id"`
	TaskID         uuid.UUID     `json:"task_id"`
	TaskTitle      *string       `json:"task_title"`
	Status         ChatStatus    `json:"status"`
	CompletedAt    *utils.PyTime `json:"completed_at"`
	CompletedBy    *string       `json:"completed_by"`
	ReadOnlyReason *string       `json:"read_only_reason"`
	ReadOnlyNote   *string       `json:"read_only_note"`
	EndsAt         *utils.PyTime `json:"ends_at"`
	// PromptsCount is how many messages the student has sent (S-8).
	PromptsCount int `json:"prompts_count"`
	// AcceptsImages tells the chat page to offer Attach (D-031 Q-1); set
	// on the chat detail only.
	AcceptsImages bool         `json:"accepts_images"`
	CreatedAt     utils.PyTime `json:"created_at"`
	UpdatedAt     utils.PyTime `json:"updated_at"`
}

// NewChatSessionResponse renders a chat; task may be nil, and reason and
// note are empty while it takes messages.
func NewChatSessionResponse(s *ChatSession, task *Task, status ChatStatus, reason, note string, endsAt *time.Time) ChatSessionResponse {
	r := ChatSessionResponse{
		ID: s.ID, StudentID: s.StudentID, TaskID: s.TaskID, Status: status,
		CompletedAt: utils.PyTimePtr(s.CompletedAt), EndsAt: utils.PyTimePtr(endsAt),
		CreatedAt: utils.PyTime{Time: s.CreatedAt}, UpdatedAt: utils.PyTime{Time: s.UpdatedAt},
	}
	if task != nil {
		r.TaskTitle = &task.Title
	}
	if s.CompletedBy != nil {
		by := strings.ToLower(string(*s.CompletedBy))
		r.CompletedBy = &by
	}
	if reason != "" {
		r.ReadOnlyReason, r.ReadOnlyNote = &reason, &note
	}
	return r
}

type ChatMessageItem struct {
	ID        uuid.UUID    `json:"id"`
	Role      string       `json:"role"`
	Content   string       `json:"content"`
	CreatedAt utils.PyTime `json:"created_at"`
	// Images are the student's images on this message (D-031 Q-1), as
	// URLs under the API prefix.
	Images []string `json:"images,omitempty"`
	// Sources are the web pages a tutor reply's tools brought in (D-035).
	Sources Sources `json:"sources,omitempty"`
	// Stopped marks a tutor reply cut off before it finished (Stop, a
	// reload, a lost connection or a provider error): the student sees
	// that it is partial. Later turns leave it out of the context.
	Stopped bool `json:"stopped,omitempty"`
}

type ChatHistoryResponse struct {
	SessionID uuid.UUID         `json:"session_id"`
	Messages  []ChatMessageItem `json:"messages"`
}

// NewChatHistoryResponse renders the messages; images maps a message to
// its image URLs.
func NewChatHistoryResponse(sessionID uuid.UUID, msgs []ChatHistory, images map[uuid.UUID][]string) ChatHistoryResponse {
	items := make([]ChatMessageItem, len(msgs))
	for i, m := range msgs {
		items[i] = ChatMessageItem{ID: m.ID, Role: m.Role.APIValue(), Content: m.Content,
			CreatedAt: utils.PyTime{Time: m.CreatedAt}, Images: images[m.ID], Sources: m.Sources,
			Stopped: m.Status == MessageAborted}
	}
	return ChatHistoryResponse{SessionID: sessionID, Messages: items}
}

// TeacherSessionItem is a plain dict in the Python route, hence IsoTime.
type TeacherSessionItem struct {
	ID          string         `json:"id"`
	StudentID   string         `json:"student_id"`
	TaskID      string         `json:"task_id"`
	TaskTitle   *string        `json:"task_title"`
	Status      ChatStatus     `json:"status"`
	CreatedAt   utils.IsoTime  `json:"created_at"`
	CompletedAt *utils.IsoTime `json:"completed_at"`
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
	StudentName          string         `json:"student_name"`
	TotalSessions        int64          `json:"total_sessions"`
	TotalPrompts         int64          `json:"total_prompts"`
	TotalTokens          int64          `json:"total_tokens"`
	AvgPromptLength      utils.PyFloat  `json:"avg_prompt_length"`
	TotalDurationSeconds int64          `json:"total_duration_seconds"`
	LastActive           *utils.IsoTime `json:"last_active"`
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
	WebSearch     bool         `json:"web_search"`
	WebFetch      bool         `json:"web_fetch"`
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
		WebSearch: a.WebSearch, WebFetch: a.WebFetch, OwnerID: a.OwnerID, OwnerName: ownerName, IsShared: a.IsShared, IsDefault: a.IsDefault, TasksCount: tasks,
		CreatedAt: utils.PyTime{Time: a.CreatedAt}, UpdatedAt: utils.PyTime{Time: a.UpdatedAt},
	}
	if ownerRole != nil {
		role := ownerRole.APIValue()
		r.OwnerRole = &role
	}
	return r
}

// AgentWebToolsResponse is whether Admin Settings has each web tool on, so
// the agent form can explain a switch that does nothing yet (D-035).
type AgentWebToolsResponse struct {
	Search bool `json:"search"`
	Fetch  bool `json:"fetch"`
}
