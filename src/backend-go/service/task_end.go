package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// TaskEndService is the task end (PRD p.7, E-1..E-5): the ended-task
// check finds ended tasks (Due), the worker locks their chats (Process),
// and moving an end into the future reopens them (Reopen).
type TaskEndService struct {
	tasks    repository.TaskRepository
	classes  repository.ClassRepository
	sessions repository.SessionRepository
	chats    *SessionService
	now      func() time.Time
}

func NewTaskEndService(tasks repository.TaskRepository, classes repository.ClassRepository,
	sessions repository.SessionRepository, chats *SessionService) *TaskEndService {
	return &TaskEndService{tasks: tasks, classes: classes, sessions: sessions, chats: chats, now: utils.Now}
}

// Due is every ended task whose chats are not locked yet (E-2), for the
// ended-task check to enqueue. It only reads (rule 12).
func (s *TaskEndService) Due(ctx context.Context, now time.Time) ([]queue.TaskEnd, error) {
	rows, err := s.tasks.EndedUnprocessed(ctx, now)
	if err != nil {
		return nil, err
	}
	out := make([]queue.TaskEnd, 0, len(rows))
	for i := range rows {
		// The SQL and the Go rule are the same E-1; this keeps them honest.
		if model.TaskEnded(&rows[i].Task, &rows[i].Class, now) {
			out = append(out, queue.TaskEnd{TaskID: rows[i].Task.ID, End: model.TaskEnd(&rows[i].Task, &rows[i].Class)})
		}
	}
	return out, nil
}

// Process locks an ended task's chats (E-3): every open chat with a message
// becomes Completed by the task end, is summed up and queued; chats without
// messages stay Not started. Then the task is marked processed (E-4).
// Running it again, or on a task whose end has since moved into the
// future, changes nothing.
func (s *TaskEndService) Process(ctx context.Context, taskID uuid.UUID) (int, error) {
	task, err := s.tasks.Get(ctx, taskID)
	if err != nil || task == nil {
		return 0, err
	}
	class, err := s.classes.Get(ctx, task.ClassID)
	if err != nil || class == nil {
		return 0, err
	}
	if task.EndedProcessedAt != nil || !model.TaskEnded(task, class, s.now()) {
		return 0, nil
	}
	chats, err := s.sessions.CompleteForTaskEnd(ctx, task.ID, model.TaskEnd(task, class))
	if err != nil {
		return 0, err
	}
	for i := range chats {
		s.chats.finish(ctx, &chats[i], class)
	}
	now := s.now()
	if err := s.tasks.SetEndProcessed(ctx, task.ID, &now); err != nil {
		return len(chats), err
	}
	// The ended-task check's event (SC-8), run in the worker.
	s.chats.Emit(events.WithSource(ctx, events.SourceScheduler), events.Event{Name: events.TaskEnded,
		ClassID: events.ID(class.ID), TaskID: events.ID(task.ID), Properties: events.Props{"chats_locked": len(chats)}})
	return len(chats), nil
}

// Reopen undoes the end of each task whose end is now in the future (E-5,
// D-024 Q-3): chats locked by the end are In progress again, chats the
// student completed stay Completed, and the check will process the task
// at its new end.
func (s *TaskEndService) Reopen(ctx context.Context, tasks []model.Task, class *model.Class) error {
	now := s.now()
	var open []uuid.UUID
	for i := range tasks {
		if model.TaskEnded(&tasks[i], class, now) {
			continue
		}
		open = append(open, tasks[i].ID)
		if tasks[i].EndedProcessedAt != nil {
			if err := s.tasks.SetEndProcessed(ctx, tasks[i].ID, nil); err != nil {
				return err
			}
		}
	}
	n, err := s.sessions.ReopenTaskEnd(ctx, open)
	if n > 0 {
		log.Info().Int64("chats", n).Str("class_id", class.ID.String()).Msg("task_end.reopened")
	}
	return err
}

// ReopenClass is Reopen for the class's tasks that end with it.
func (s *TaskEndService) ReopenClass(ctx context.Context, class *model.Class) error {
	tasks, err := s.tasks.ListWithoutDueDate(ctx, class.ID)
	if err != nil {
		return err
	}
	return s.Reopen(ctx, tasks, class)
}
