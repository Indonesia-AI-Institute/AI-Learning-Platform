package model

import (
	"time"

	"github.com/google/uuid"
)

// Scheduler run statuses (PRD p.27, SC-4).
const (
	RunRunning   = "running"
	RunSucceeded = "succeeded"
	RunFailed    = "failed"
	RunPaused    = "paused"
)

// SchedulerAlertAfter is how many failed runs of a job in a row raise the
// Scheduler alert (SC-5): a scheduler.alert log line, and
// failing_scheduler_jobs in GET /admin/dashboard (D-032), which the
// Dashboard screen no longer shows (D-034).
const SchedulerAlertAfter = 3

// SchedulerRun is one run of a scheduled job: what it found and enqueued,
// and how it ended.
type SchedulerRun struct {
	ID            uuid.UUID `gorm:"type:uuid;primaryKey"`
	JobName       string
	StartedAt     time.Time
	FinishedAt    *time.Time
	ItemsFound    int
	ItemsEnqueued int
	Status        string
	Error         *string
}

func (SchedulerRun) TableName() string { return "scheduler_runs" }

// LeadingFailures counts the failed runs at the start of statuses, newest
// first. Running and paused runs neither count nor break the streak: a
// paused job has not succeeded since it last failed.
func LeadingFailures(statuses []string) int {
	n := 0
	for _, s := range statuses {
		switch s {
		case RunFailed:
			n++
		case RunSucceeded:
			return n
		}
	}
	return n
}
