package model

import "time"

// ChatCompletedBy is who completed a chat (PRD p.7, D-024).
type ChatCompletedBy string

const (
	// CompletedByStudent is the student's Complete task: final, nobody
	// reopens it.
	CompletedByStudent ChatCompletedBy = "STUDENT"
	// CompletedByTaskEnd is the task's end; moving the end into the future
	// reopens it (E-5).
	CompletedByTaskEnd ChatCompletedBy = "TASK_END"
)

// ChatStatus is a student's status on a task (PRD p.7), derived, never
// stored.
type ChatStatus string

const (
	ChatNotStarted ChatStatus = "not_started"
	ChatInProgress ChatStatus = "in_progress"
	ChatCompleted  ChatStatus = "completed"
)

// TaskEnd is when a task ends (E-1, as written, D-024 Q-2): its due date
// (saved as 23:59 in the school's time zone), or 23:59 on its class's end
// date when it has none.
func TaskEnd(t *Task, c *Class) time.Time {
	if t.DueDate != nil {
		return *t.DueDate
	}
	y, m, d := c.EndDate.Date()
	return time.Date(y, m, d, 23, 59, 0, 0, SchoolZone)
}

// TaskEnded reports whether the task has ended at now. The server checks
// it on every send, so a task that ended a minute ago locks before the
// ended-task check runs (PRD flow 5).
func TaskEnded(t *Task, c *Class, now time.Time) bool {
	return now.After(TaskEnd(t, c))
}

// ChatStatusOf derives the status (PRD p.7): Not started until the
// student's first message, whatever else happened (students who never
// started stay Not started); Completed once completed or once the task
// ended; In progress otherwise. chat is nil when the student has none.
func ChatStatusOf(chat *ChatSession, hasMessages, ended bool) ChatStatus {
	switch {
	case chat == nil || (!hasMessages && chat.CompletedAt == nil):
		return ChatNotStarted
	case chat.CompletedAt != nil || ended:
		return ChatCompleted
	}
	return ChatInProgress
}

// Why a chat takes no new messages (PRD p.26 Read-only), shown with the
// history instead of the composer. Empty: it takes messages.
const (
	ReadOnlyCompleted  = "completed"
	ReadOnlyTaskEnded  = "task_ended"
	ReadOnlyClassEnded = "class_ended"
)

// MsgChatCompleted is the note on a chat the student completed (D-024 Q-5).
const MsgChatCompleted = "You completed this task. Your chat stays readable but takes no new messages."

// MsgTaskEnded is the note on a chat whose task ended (D-024 Q-5).
func MsgTaskEnded(end time.Time) string {
	return "This task ended on " + end.In(SchoolZone).Format("Mon 2 Jan") +
		". Your chat stays readable but takes no new messages."
}

// MsgClassEnded is the note on a chat in a class that has ended.
const MsgClassEnded = "This class has ended. Its chats are read-only."

// ReadOnly is why the chat takes no new messages, and the note to show:
// the student's own completion first, then the task's end, then the
// class's. ("", "") when it is open.
func ReadOnly(chat *ChatSession, t *Task, c *Class, now time.Time) (string, string) {
	switch {
	case chat != nil && chat.CompletedBy != nil && *chat.CompletedBy == CompletedByStudent:
		return ReadOnlyCompleted, MsgChatCompleted
	case TaskEnded(t, c, now) || (chat != nil && chat.CompletedAt != nil):
		return ReadOnlyTaskEnded, MsgTaskEnded(TaskEnd(t, c))
	case ClassState(c.StartDate, c.EndDate, now) == ClassEnded:
		return ReadOnlyClassEnded, MsgClassEnded
	}
	return "", ""
}
