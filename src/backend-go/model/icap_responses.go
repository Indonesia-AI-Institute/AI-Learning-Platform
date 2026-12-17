package model

import (
	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// The Chats tab and the chat review modal (PRD T-12..T-14, I-5..I-10).
// Levels are sent in lower case (interactive, constructive, active,
// passive); the screens write their labels. AI status is what teachers
// see: Pending or Ready (a failed job shows Pending, p.27).

type ChatListItemResponse struct {
	ChatID      uuid.UUID    `json:"chat_id"`
	StudentID   uuid.UUID    `json:"student_id"`
	StudentName string       `json:"student_name"`
	IDNumber    *string      `json:"id_number"`
	TaskID      uuid.UUID    `json:"task_id"`
	TaskTitle   string       `json:"task_title"`
	Prompts     int64        `json:"prompts"`
	Level       *ICAPLevel   `json:"level"`
	Classifier  string       `json:"classifier"`
	AIStatus    string       `json:"ai_status"`
	LastActive  utils.PyTime `json:"last_active"`
}

type ChatListResponse struct {
	Items []ChatListItemResponse `json:"items"`
	Total int64                  `json:"total"`
	Skip  int                    `json:"skip"`
	Limit int                    `json:"limit"`
}

type ChatReviewStudent struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	IDNumber *string   `json:"id_number"`
}

type ChatReviewTask struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
}

type ChatReviewMessage struct {
	Role      string       `json:"role"`
	Content   string       `json:"content"`
	CreatedAt utils.PyTime `json:"created_at"`
	// Images are the student's images on this message (D-031 Q-1), as
	// URLs under the API prefix.
	Images []string `json:"images,omitempty"`
	// Sources are the web pages a tutor reply's tools brought in (D-035).
	Sources Sources `json:"sources,omitempty"`
}

type ChatAIClassification struct {
	Status string        `json:"status"`
	Level  *ICAPLevel    `json:"level"`
	Reason *string       `json:"reason"`
	At     *utils.PyTime `json:"at"`
}

type ChatTeacherRevision struct {
	Level         ICAPLevel     `json:"level"`
	Reason        string        `json:"reason"`
	RevisedByName *string       `json:"revised_by_name"`
	RevisedAt     *utils.PyTime `json:"revised_at"`
}

type ChatReviewResponse struct {
	ChatID     uuid.UUID            `json:"chat_id"`
	Student    ChatReviewStudent    `json:"student"`
	Task       ChatReviewTask       `json:"task"`
	LastActive utils.PyTime         `json:"last_active"`
	Prompts    int64                `json:"prompts"`
	Messages   []ChatReviewMessage  `json:"messages"`
	AI         ChatAIClassification `json:"ai"`
	Revision   *ChatTeacherRevision `json:"revision"`
	Classifier string               `json:"classifier"`
}
