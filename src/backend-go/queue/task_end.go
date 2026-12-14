package queue

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// TaskEnd is the payload of a task:end job: a task that has ended (E-1) and
// when. The job's ID holds the end, so a task whose end was moved (E-5) is
// a new job at its new end, while the same end is queued once.
type TaskEnd struct {
	TaskID uuid.UUID `json:"task_id"`
	End    time.Time `json:"end"`
}

// Task is the job for t, enqueued by source.
func (t TaskEnd) Task(source string) Task {
	return Task{
		Type:    TypeTaskEnd,
		ID:      fmt.Sprintf("task_end:%s:%d", t.TaskID, t.End.Unix()),
		Payload: t,
		Source:  source,
	}
}
