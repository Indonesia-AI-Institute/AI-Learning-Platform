package model

import (
	"encoding/json"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// Literacy results page (D-013).

type LiteracyTilesResponse struct {
	Submitted    int64 `json:"submitted"`
	NeedsGrading int64 `json:"needs_grading"`
	// Students is how many students the scope holds ("Of n students").
	Students int64 `json:"students"`
}

type LiteracyClassOptionResponse struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Students int64     `json:"students"`
}

type LiteracyResultResponse struct {
	AttemptID  uuid.UUID `json:"attempt_id"`
	StudentID  uuid.UUID `json:"student_id"`
	FullName   string    `json:"full_name"`
	IDNumber   *string   `json:"id_number"`
	MCScore    int       `json:"mc_score"`
	MCMax      int       `json:"mc_max"`
	EssayScore int       `json:"essay_score"`
	EssayMax   int       `json:"essay_max"`
	IsFinal    bool      `json:"is_final"`
	// Total is the whole percentage, null until the score is final.
	Total        *int         `json:"total"`
	ReviewStatus string       `json:"review_status"`
	SubmittedAt  utils.PyTime `json:"submitted_at"`
}

type LiteracyResultsResponse struct {
	CanGrade bool                          `json:"can_grade"`
	Class    string                        `json:"class"`
	Tiles    LiteracyTilesResponse         `json:"tiles"`
	Classes  []LiteracyClassOptionResponse `json:"classes"`
	Items    []LiteracyResultResponse      `json:"items"`
	Total    int64                         `json:"total"`
	Skip     int                           `json:"skip"`
	Limit    int                           `json:"limit"`
}

// Attempt page (AS-6).

type LiteracyAnswerResponse struct {
	ID       uuid.UUID `json:"id"`
	Position int       `json:"position"`
	Type     string    `json:"type"`
	// Prompt is the question's sanitised HTML, as it was when drawn.
	Prompt       string   `json:"prompt"`
	Options      []string `json:"options"`
	CorrectIndex *int     `json:"correct_index"`
	ChosenIndex  *int     `json:"chosen_index"`
	MaxScore     int      `json:"max_score"`
	// AutoScore is a choice's score; Score is what the answer counts now
	// (choice score, revised or AI essay score), null while it has none.
	AutoScore      *int          `json:"auto_score"`
	Score          *int          `json:"score"`
	EssayText      *string       `json:"essay_text"`
	GradingStatus  *string       `json:"grading_status"`
	AIScore        *int          `json:"ai_score"`
	AIFeedback     *string       `json:"ai_feedback"`
	RevisedScore   *int          `json:"revised_score"`
	RevisionReason *string       `json:"revision_reason"`
	RevisedByName  *string       `json:"revised_by_name"`
	RevisedAt      *utils.PyTime `json:"revised_at"`
}

type LiteracyStudentResponse struct {
	ID       uuid.UUID `json:"id"`
	FullName string    `json:"full_name"`
	IDNumber *string   `json:"id_number"`
}

type LiteracyAttemptResponse struct {
	ID           uuid.UUID                `json:"id"`
	Student      LiteracyStudentResponse  `json:"student"`
	ClassNames   []string                 `json:"class_names"`
	SubmittedAt  *utils.PyTime            `json:"submitted_at"`
	MCScore      int                      `json:"mc_score"`
	MCMax        int                      `json:"mc_max"`
	EssayScore   int                      `json:"essay_score"`
	EssayMax     int                      `json:"essay_max"`
	IsFinal      bool                     `json:"is_final"`
	Total        *int                     `json:"total"`
	ReviewStatus string                   `json:"review_status"`
	Answers      []LiteracyAnswerResponse `json:"answers"`
	// CanRevise is false for a teacher who is not a grader (D-037).
	CanRevise bool `json:"can_revise"`
}

// NewLiteracyAnswerResponse renders an answer. Options are stored as a
// JSON array of strings.
func NewLiteracyAnswerResponse(a *LiteracyAnswer, revisedBy *string) LiteracyAnswerResponse {
	out := LiteracyAnswerResponse{
		ID: a.ID, Position: a.Position, Type: a.QType, Prompt: a.QPrompt, Options: []string{},
		CorrectIndex: a.QCorrectIndex, ChosenIndex: a.ChosenIndex, MaxScore: a.QMaxScore,
		AutoScore: a.AutoScore, EssayText: a.EssayText, AIScore: a.AIScore, AIFeedback: a.AIFeedback,
		RevisedScore: a.RevisedScore, RevisionReason: a.RevisionReason, RevisedByName: revisedBy,
		RevisedAt: utils.PyTimePtr(a.RevisedAt),
	}
	if a.QOptions != nil {
		_ = json.Unmarshal([]byte(*a.QOptions), &out.Options)
	}
	if a.QType == LiteracyMCQ {
		out.Score = a.AutoScore
	} else {
		st := a.Status()
		out.GradingStatus = &st
		if p, ok := a.EssayPoints(); ok {
			out.Score = &p
		}
	}
	return out
}

// Teacher dashboard (D-013).

type DashboardClassResponse struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	State       string    `json:"state"`
	Tasks       int64     `json:"tasks"`
	Students    int64     `json:"students"`
}

type DashboardChatResponse struct {
	SessionID   uuid.UUID    `json:"session_id"`
	StudentName string       `json:"student_name"`
	TaskTitle   string       `json:"task_title"`
	ClassName   string       `json:"class_name"`
	At          utils.PyTime `json:"at"`
}

type TeacherDashboardResponse struct {
	Classes         int                      `json:"classes"`
	ClassesByState  map[string]int           `json:"classes_by_state"`
	Students        int64                    `json:"students"`
	ChatsToday      int64                    `json:"chats_today"`
	LiteracyAverage *int                     `json:"literacy_average"`
	LiteracyCount   int64                    `json:"literacy_count"`
	MyClasses       []DashboardClassResponse `json:"my_classes"`
	RecentChats     []DashboardChatResponse  `json:"recent_chats"`
}

type LiteracyGraderResponse struct {
	UserID   uuid.UUID    `json:"user_id"`
	FullName string       `json:"full_name"`
	Email    string       `json:"email"`
	AddedAt  utils.PyTime `json:"added_at"`
}

// The student's literacy test (D-019, D-020).

// LiteracyTestQuestionResponse never carries the answer key or rubric.
type LiteracyTestQuestionResponse struct {
	Position    int      `json:"position"`
	Type        string   `json:"type"`
	Prompt      string   `json:"prompt"`
	Options     []string `json:"options"`
	MaxScore    int      `json:"max_score"`
	ChosenIndex *int     `json:"chosen_index"`
	EssayText   *string  `json:"essay_text"`
}

// LiteracyTestResultResponse is what the student sees after submitting:
// essay points and the total only once final (D-019).
type LiteracyTestResultResponse struct {
	MCScore     int          `json:"mc_score"`
	MCMax       int          `json:"mc_max"`
	EssayScore  *int         `json:"essay_score"`
	EssayMax    int          `json:"essay_max"`
	Blank       int          `json:"blank"`
	Final       bool         `json:"final"`
	Total       *int         `json:"total"`
	SubmittedAt utils.PyTime `json:"submitted_at"`
}

type LiteracyTestResponse struct {
	// State is not_started, in_progress or submitted.
	State string `json:"state"`
	// Ready is false while the bank has no question to take.
	Ready     bool                           `json:"ready"`
	Questions []LiteracyTestQuestionResponse `json:"questions"`
	Result    *LiteracyTestResultResponse    `json:"result"`
}

type LiteracyAnswerSavedResponse struct {
	Position int          `json:"position"`
	SavedAt  utils.PyTime `json:"saved_at"`
}

// LiteracySettingsResponse is P-0 and whether the gate holds anyone.
type LiteracySettingsResponse struct {
	RequireLiteracyTest bool `json:"require_literacy_test"`
	GateActive          bool `json:"gate_active"`
	// Reason is "off" or "no_questions" while the gate is not active.
	Reason *string `json:"reason"`
}

// Student Dashboard (D-019).

type StudentTaskResponse struct {
	ID        uuid.UUID     `json:"id"`
	Title     string        `json:"title"`
	ClassID   uuid.UUID     `json:"class_id"`
	ClassName string        `json:"class_name"`
	DueDate   *utils.PyTime `json:"due_date"`
}

type StudentChatResponse struct {
	SessionID uuid.UUID    `json:"session_id"`
	TaskID    uuid.UUID    `json:"task_id"`
	TaskTitle string       `json:"task_title"`
	ClassID   uuid.UUID    `json:"class_id"`
	ClassName string       `json:"class_name"`
	Messages  int64        `json:"messages"`
	At        utils.PyTime `json:"at"`
}

type StudentDashboardResponse struct {
	ActiveClasses int                   `json:"active_classes"`
	OngoingTasks  int                   `json:"ongoing_tasks"`
	Literacy      LiteracyTestResponse  `json:"literacy"`
	UpcomingTasks []StudentTaskResponse `json:"upcoming_tasks"`
	RecentChats   []StudentChatResponse `json:"recent_chats"`
}

// The question bank an admin authors (A-7, D-026).

// LiteracyQuestionSummary is a row of the bank list.
type LiteracyQuestionSummary struct {
	ID         uuid.UUID    `json:"id"`
	Code       string       `json:"code"`
	Title      string       `json:"title"`
	Type       string       `json:"type"`
	MaxScore   int          `json:"max_score"`
	ImageCount int          `json:"image_count"`
	UpdatedAt  utils.PyTime `json:"updated_at"`
}

type LiteracyBankResponse struct {
	Items      []LiteracyQuestionSummary `json:"items"`
	Total      int64                     `json:"total"`
	Skip       int                       `json:"skip"`
	Limit      int                       `json:"limit"`
	MCQCount   int64                     `json:"mcq_count"`
	EssayCount int64                     `json:"essay_count"`
}

// LiteracyQuestionResponse is one question, for the editor.
type LiteracyQuestionResponse struct {
	LiteracyQuestionSummary
	Prompt       string   `json:"prompt"`
	Options      []string `json:"options"`
	CorrectIndex *int     `json:"correct_index"`
	Rubric       *string  `json:"rubric"`
}

// LiteracyImageResponse is an uploaded image; url is what the question's
// <img src> holds.
type LiteracyImageResponse struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// LiteracyTeacherResponse is a teacher in the Graders tab (A-8).
type LiteracyTeacherResponse struct {
	UserID    uuid.UUID `json:"user_id"`
	FullName  string    `json:"full_name"`
	Email     string    `json:"email"`
	Classes   []string  `json:"classes"`
	Revisions int       `json:"revisions"`
	IsGrader  bool      `json:"is_grader"`
}
