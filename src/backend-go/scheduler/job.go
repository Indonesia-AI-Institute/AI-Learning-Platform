// Package scheduler is the scheduler service (PRD p.27–28, SC-1..SC-8):
// the `scheduler` command. It runs the Asynq Scheduler on one leader at a
// time, and each job only finds due work and enqueues it; the worker does
// the work.
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
)

// Job is a scheduled job, registered in code (SC-1, SC-7: adding a job is
// adding it to Jobs).
type Job struct {
	Name string
	// Cron is a five-field spec (or @hourly, @every 1m), in the school's
	// time zone (SC-3).
	Cron string
	// Find looks for due work and enqueues it, returning how many items it
	// found and how many it enqueued. It must be idempotent (SC-6): every
	// task it enqueues has an ID derived from its item or its tick.
	Find func(ctx context.Context, tick time.Time) (found, enqueued int, err error)
}

// Job names.
const (
	EndedTaskCheck    = "ended_task_check"
	TaskImageSweep    = "task_image_sweep"
	EssayGradingCheck = "essay_grading_check"
)

// DueTaskEnds finds the ended tasks whose chats are not locked yet (E-2);
// service.TaskEndService.
type DueTaskEnds interface {
	Due(ctx context.Context, now time.Time) ([]queue.TaskEnd, error)
}

// DueChats finds the completed chats to classify again: Pending for over
// an hour, or Failed under the re-run limit (PRD p.28, D-028 Q-3);
// service.ICAPQueue.
type DueChats interface {
	Due(ctx context.Context, now time.Time) ([]queue.Task, error)
}

// DueEssays finds the essays to grade again: Pending with no AI grade for
// over an hour (PRD p.17, D-029); service.EssayQueue.
type DueEssays interface {
	Due(ctx context.Context, now time.Time) ([]queue.Task, error)
}

// enqueueAll queues the tasks; an ID already queued counts as found, not
// enqueued.
func enqueueAll(ctx context.Context, q queue.Enqueuer, tasks []queue.Task) (int, error) {
	enqueued := 0
	for _, t := range tasks {
		err := q.Enqueue(ctx, t)
		switch {
		case errors.Is(err, queue.ErrAlreadyQueued):
		case err != nil:
			return enqueued, err
		default:
			enqueued++
		}
	}
	return enqueued, nil
}

// Jobs is every registered job.
func Jobs(q queue.Enqueuer, ends DueTaskEnds, chats DueChats, essays DueEssays) []Job {
	return []Job{
		{
			// E-1..E-5: one task:end job per ended, unprocessed task; the
			// worker locks its chats and queues each for classification.
			// Then the chats stuck in Pending for over an hour, and Failed
			// ones under the re-run limit, are queued again (PRD p.28).
			Name: EndedTaskCheck,
			Cron: "*/15 * * * *",
			Find: func(ctx context.Context, tick time.Time) (int, int, error) {
				due, err := ends.Due(ctx, tick)
				if err != nil {
					return 0, 0, err
				}
				tasks := make([]queue.Task, len(due))
				for i, d := range due {
					tasks[i] = d.Task(queue.SourceScheduler)
				}
				enqueued, err := enqueueAll(ctx, q, tasks)
				if err != nil {
					return len(tasks), enqueued, err
				}
				stuck, err := chats.Due(ctx, tick)
				if err != nil {
					return len(tasks), enqueued, err
				}
				n, err := enqueueAll(ctx, q, stuck)
				return len(tasks) + len(stuck), enqueued + n, err
			},
		},
		{
			// WP-7, D-029: essays still Pending with no AI grade an hour
			// after they were queued (a lost enqueue, Redis down at submit,
			// no essay model yet) are queued again. Failed ones wait for a
			// grader (PRD p.17).
			Name: EssayGradingCheck,
			Cron: "*/15 * * * *",
			Find: func(ctx context.Context, tick time.Time) (int, int, error) {
				due, err := essays.Due(ctx, tick)
				if err != nil {
					return 0, 0, err
				}
				n, err := enqueueAll(ctx, q, due)
				return len(due), n, err
			},
		},
		{
			// D-012 E-4: unattached task images, swept hourly by the worker.
			Name: TaskImageSweep,
			Cron: "0 * * * *",
			Find: func(ctx context.Context, tick time.Time) (int, int, error) {
				err := q.Enqueue(ctx, queue.Task{
					Type:   queue.TypeTaskImageSweep,
					ID:     queue.TypeTaskImageSweep + ":" + tick.UTC().Format(time.RFC3339),
					Source: queue.SourceScheduler,
				})
				switch {
				case errors.Is(err, queue.ErrAlreadyQueued):
					return 1, 0, nil
				case err != nil:
					return 1, 0, err
				}
				return 1, 1, nil
			},
		},
	}
}

var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// Validate checks that names are unique and every spec parses, as the
// Asynq Scheduler will parse it.
func Validate(jobs []Job) error {
	seen := map[string]bool{}
	var errs []error
	for _, j := range jobs {
		switch {
		case j.Name == "":
			errs = append(errs, errors.New("scheduler: a job has no name"))
		case seen[j.Name]:
			errs = append(errs, fmt.Errorf("scheduler: job %q is registered twice", j.Name))
		}
		seen[j.Name] = true
		if _, err := cronParser.Parse(j.Cron); err != nil {
			errs = append(errs, fmt.Errorf("scheduler: job %q: cron %q: %w", j.Name, j.Cron, err))
		}
		if j.Find == nil {
			errs = append(errs, fmt.Errorf("scheduler: job %q has no Find", j.Name))
		}
	}
	return errors.Join(errs...)
}

// ParseCronOverrides reads SCHEDULER_CRON_OVERRIDES: `name=spec;name=spec`
// (specs hold spaces and commas, so the separator is a semicolon).
func ParseCronOverrides(s string) (map[string]string, error) {
	out := map[string]string{}
	for _, part := range strings.Split(s, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, spec, ok := strings.Cut(part, "=")
		name, spec = strings.TrimSpace(name), strings.TrimSpace(spec)
		if !ok || name == "" || spec == "" {
			return nil, fmt.Errorf("SCHEDULER_CRON_OVERRIDES: %q is not name=spec", part)
		}
		out[name] = spec
	}
	return out, nil
}

// ApplyOverrides replaces the cron spec of named jobs. A name that is not
// a job is an error, so a typo does not go unnoticed.
func ApplyOverrides(jobs []Job, overrides map[string]string) ([]Job, error) {
	out := append([]Job(nil), jobs...)
	known := map[string]int{}
	for i, j := range out {
		known[j.Name] = i
	}
	for name, spec := range overrides {
		i, ok := known[name]
		if !ok {
			return nil, fmt.Errorf("SCHEDULER_CRON_OVERRIDES: no job named %q", name)
		}
		out[i].Cron = spec
	}
	return out, nil
}

// CheckPaused rejects a paused name that is not a job.
func CheckPaused(jobs []Job, paused []string) error {
	known := map[string]bool{}
	for _, j := range jobs {
		known[j.Name] = true
	}
	for _, p := range paused {
		if !known[p] {
			return fmt.Errorf("SCHEDULER_PAUSED_JOBS: no job named %q", p)
		}
	}
	return nil
}
