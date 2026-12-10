package model

import (
	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// Responses of the admin classes screens (Go only). A class code is its
// number as the screens show it (CLS-0001); an admin types it back to
// confirm a delete.

// AdminClassResponse is a class card (PRD A-10): owner, dates, task count
// and student count.
type AdminClassResponse struct {
	ID            uuid.UUID     `json:"id"`
	Code          string        `json:"code"`
	Name          string        `json:"name"`
	Description   *string       `json:"description"`
	State         string        `json:"state"` // upcoming | active | ended
	StartDate     string        `json:"start_date"`
	EndDate       string        `json:"end_date"`
	Owner         TeacherInfo   `json:"owner"`
	TaskCount     int64         `json:"task_count"`
	StudentCount  int64         `json:"student_count"`
	MaterialCount int64         `json:"material_count"`
	CreatedAt     *utils.PyTime `json:"created_at"`
}

// SchoolClassResponse is a card on a teacher's Classes page (PRD T-1):
// every school class; Mine says whether the viewer manages it, which
// decides the Edit, Delete, Manage and Invitation actions (T-2).
type SchoolClassResponse struct {
	AdminClassResponse
	Mine bool `json:"mine"`
}

// AdminTaskResponse is a row of a class's Tasks tab (PRD T-7), newest first.
type AdminTaskResponse struct {
	ID          uuid.UUID     `json:"id"`
	ClassID     uuid.UUID     `json:"class_id"`
	Title       string        `json:"title"`
	Description *string       `json:"description"`
	DueDate     *utils.PyTime `json:"due_date"`
	AgentID     uuid.UUID     `json:"agent_id"`
	AgentName   string        `json:"agent_name"`
	ChatsCount  int64         `json:"chats_count"`
	CreatedAt   utils.PyTime  `json:"created_at"`
}

// MaterialResponse is a row of a class's Materials tab (PRD T-10): type,
// file, size, added by, added.
type MaterialResponse struct {
	ID          uuid.UUID    `json:"id"`
	ClassID     uuid.UUID    `json:"class_id"`
	FileName    string       `json:"file_name"`
	FileType    string       `json:"file_type"`
	SizeBytes   int64        `json:"size_bytes"`
	AddedBy     *uuid.UUID   `json:"added_by"`
	AddedByName *string      `json:"added_by_name"`
	CreatedAt   utils.PyTime `json:"created_at"`
}

type InviteCodeResponse struct {
	Code      string       `json:"code"`
	ExpiresAt utils.PyTime `json:"expires_at"`
}

// ICAPShares would be the share of a student's classified prompts at each
// ICAP level. Nothing classifies ICAP yet, so it is always null.
type ICAPShares struct {
	Interactive  float64 `json:"interactive"`
	Constructive float64 `json:"constructive"`
	Active       float64 `json:"active"`
	Passive      float64 `json:"passive"`
}

type ClassStudentResponse struct {
	StudentID  uuid.UUID     `json:"student_id"`
	FullName   string        `json:"full_name"`
	Email      string        `json:"email"`
	IDNumber   *string       `json:"id_number"`
	Status     string        `json:"status"`
	EnrolledAt *utils.PyTime `json:"enrolled_at"`
	ChatsCount int64         `json:"chats_count"`
	// LiteracyScore is the final literacy percentage (PRD T-5), null when
	// not taken or while grading (LiteracyGrading). ICAP has no source yet.
	LiteracyScore   *int        `json:"literacy_score"`
	LiteracyGrading bool        `json:"literacy_grading"`
	ICAP            *ICAPShares `json:"icap"`
}

type ClassChatResponse struct {
	StudentID   uuid.UUID     `json:"student_id"`
	StudentName string        `json:"student_name"`
	IDNumber    *string       `json:"id_number"`
	TaskID      uuid.UUID     `json:"task_id"`
	TaskTitle   string        `json:"task_title"`
	Sessions    int64         `json:"sessions"`
	Prompts     int64         `json:"prompts"`
	LastAt      *utils.PyTime `json:"last_at"`
	ICAP        *ICAPShares   `json:"icap"`
}

type TranscriptMessageResponse struct {
	SessionID uuid.UUID    `json:"session_id"`
	Role      string       `json:"role"`
	Content   string       `json:"content"`
	CreatedAt utils.PyTime `json:"created_at"`
	// Interrupted marks a reply cut off part way (the stream failed or the
	// student left), so it is not read as the tutor's whole answer.
	Interrupted bool `json:"interrupted"`
	// ICAPLevel would be the prompt's level; null until ICAP exists.
	ICAPLevel *string `json:"icap_level"`
}

type ClassChatTranscriptResponse struct {
	Chat      ClassChatResponse           `json:"chat"`
	ClassName string                      `json:"class_name"`
	Messages  []TranscriptMessageResponse `json:"messages"`
}
