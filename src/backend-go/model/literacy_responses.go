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
