package queue

import (
	"fmt"

	"github.com/google/uuid"
)

// GradeEssayRetries is how often a grade_essay job is retried after
// invalid output or a provider error (PRD p.17: up to 3 times).
const GradeEssayRetries = 3

// GradeEssay is the payload of a grade_essay job.
type GradeEssay struct {
	AnswerID uuid.UUID `json:"answer_id"`
}

// Task is the job for g, enqueued by source. Its ID is built from the
// answer ID (ARCH-Q), so an essay queued by the submit and the sweep is
// graded once. It keeps no retention: once done, the ID is free again.
func (g GradeEssay) Task(source string) Task {
	return Task{
		Type:    TypeGradeEssay,
		ID:      fmt.Sprintf("grade_essay:%s", g.AnswerID),
		Payload: g,
		Queue:   Critical,
		Source:  source,
	}
}
