package queue

import (
	"fmt"

	"github.com/google/uuid"
)

// ClassifyChatRetries is how often a classify_chat job is retried after
// invalid output or a provider error (PRD p.27: up to 3 times).
const ClassifyChatRetries = 3

// ClassifyChat is the payload of a classify_chat job.
type ClassifyChat struct {
	ChatID uuid.UUID `json:"chat_id"`
}

// Task is the job for c, enqueued by source. Its ID is built from the chat
// ID (E-6), so a chat queued by both Complete task and the ended-task check
// is classified once. It keeps no retention: once done, the chat can be
// queued again when it changes.
func (c ClassifyChat) Task(source string) Task {
	return Task{
		Type:    TypeClassifyChat,
		ID:      fmt.Sprintf("classify_chat:%s", c.ChatID),
		Payload: c,
		Queue:   Critical,
		Source:  source,
	}
}
