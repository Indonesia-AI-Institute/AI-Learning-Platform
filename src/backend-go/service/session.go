package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// SessionService runs the chats: one per student per task (PRD p.6,
// D-024), with a derived status (PRD p.7).
type SessionService struct {
	// Hook also records the task end's events (TaskEndService).
	events.Hook
	sessions    repository.SessionRepository
	tasks       repository.TaskRepository
	classes     repository.ClassRepository
	enrollments repository.EnrollmentRepository
	analytics   *AnalyticsService
	queuer      ChatQueuer
	now         func() time.Time
}

func NewSessionService(sessions repository.SessionRepository, tasks repository.TaskRepository,
	classes repository.ClassRepository, enrollments repository.EnrollmentRepository, analytics *AnalyticsService) *SessionService {
	return &SessionService{sessions: sessions, tasks: tasks, classes: classes, enrollments: enrollments,
		analytics: analytics, queuer: noChatQueue{}, now: utils.Now}
}

// ChatQueuer queues a completed chat for ICAP classification (flow 6; E-6:
// the job's ID is the chat's). WP-6 provides it (D-003 = A); until then
// nothing is queued.
type ChatQueuer interface {
	QueueChat(ctx context.Context, chatID uuid.UUID) error
}

type noChatQueue struct{}

func (noChatQueue) QueueChat(context.Context, uuid.UUID) error { return nil }

// SetChatQueuer replaces the do-nothing queuer.
func (s *SessionService) SetChatQueuer(q ChatQueuer) { s.queuer = q }

// finish is what follows a chat's completion, by the student or the task's
// end: its analytics are summed up and it is queued for classification.
// Neither fails the completion, which has already happened.
func (s *SessionService) finish(ctx context.Context, chat *model.ChatSession, class *model.Class) {
	if s.analytics != nil {
		if err := s.analytics.Finalize(ctx, chat); err != nil {
			log.Error().Err(err).Str("chat_id", chat.ID.String()).Msg("chat.finalize_failed")
		}
	}
	if err := s.queuer.QueueChat(ctx, chat.ID); err != nil {
		log.Error().Err(err).Str("chat_id", chat.ID.String()).Msg("chat.queue_failed")
		return
	}
	// A chat the task's end locked was queued by the ended-task check
	// (SC-8): the scheduler's event, though the worker runs it.
	trigger, source := events.TriggerCompleteTask, ""
	if chat.CompletedBy != nil && *chat.CompletedBy == model.CompletedByTaskEnd {
		trigger, source = events.TriggerEndedTaskCheck, events.SourceScheduler
	}
	e := events.Event{Name: events.ClassificationQueued, UserID: events.ID(chat.StudentID),
		Role: model.RoleStudent.APIValue(), TaskID: events.ID(chat.TaskID), Source: source,
		Properties: events.Props{"trigger": trigger}}
	if class != nil {
		e.ClassID = events.ID(class.ID)
	}
	s.Emit(ctx, e)
}

// ChatView is a chat with what the screens show about it.
type ChatView struct {
	Chat   *model.ChatSession
	Task   *model.Task
	Status model.ChatStatus
	// ReadOnlyReason is empty while the chat takes messages; ReadOnlyNote
	// is the note shown instead of the composer (PRD p.26, D-024 Q-5).
	ReadOnlyReason string
	ReadOnlyNote   string
	EndsAt         time.Time
	// Prompts is how many messages the student has sent (S-8, D-031 Q-4).
	Prompts int
}

// taskAndClass loads a task with its class.
func (s *SessionService) taskAndClass(ctx context.Context, taskID uuid.UUID) (*model.Task, *model.Class, error) {
	task, err := s.tasks.Get(ctx, taskID)
	if err != nil {
		return nil, nil, err
	}
	if task == nil {
		return nil, nil, valueErr(msgNoTask)
	}
	class, err := s.classes.Get(ctx, task.ClassID)
	if err != nil {
		return nil, nil, err
	}
	if class == nil {
		return nil, nil, valueErr(msgNoClass)
	}
	return task, class, nil
}

func (s *SessionService) view(ctx context.Context, chat *model.ChatSession, task *model.Task, class *model.Class) (*ChatView, error) {
	prompts, err := s.sessions.PromptCounts(ctx, []uuid.UUID{chat.ID})
	if err != nil {
		return nil, err
	}
	now := s.now()
	reason, note := model.ReadOnly(chat, task, class, now)
	return &ChatView{Chat: chat, Task: task, ReadOnlyReason: reason, ReadOnlyNote: note,
		Status: model.ChatStatusOf(chat, prompts[chat.ID] > 0, model.TaskEnded(task, class, now)),
		EndsAt: model.TaskEnd(task, class), Prompts: prompts[chat.ID]}, nil
}

// View is a chat the user may read, with its status.
func (s *SessionService) View(ctx context.Context, user *model.User, id uuid.UUID) (*ChatView, error) {
	chat, err := s.Detail(ctx, user, id)
	if err != nil {
		return nil, err
	}
	task, class, err := s.taskAndClass(ctx, chat.TaskID)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, chat, task, class)
}

// TaskChat is a student's chat on a task, for the task lists (S-4).
type TaskChat struct {
	ChatID *uuid.UUID
	Status model.ChatStatus
}

// TaskChats is the student's status on each of the class's tasks.
func (s *SessionService) TaskChats(ctx context.Context, studentID uuid.UUID, tasks []model.Task, class *model.Class) (map[uuid.UUID]TaskChat, error) {
	ids := make([]uuid.UUID, len(tasks))
	for i, t := range tasks {
		ids[i] = t.ID
	}
	chats, err := s.sessions.ListByStudentTasks(ctx, studentID, ids)
	if err != nil {
		return nil, err
	}
	byTask := map[uuid.UUID]*model.ChatSession{}
	chatIDs := make([]uuid.UUID, len(chats))
	for i := range chats {
		byTask[chats[i].TaskID] = &chats[i]
		chatIDs[i] = chats[i].ID
	}
	sent, err := s.sessions.WithMessages(ctx, chatIDs)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make(map[uuid.UUID]TaskChat, len(tasks))
	for i := range tasks {
		chat := byTask[tasks[i].ID]
		tc := TaskChat{}
		if chat != nil {
			tc.ChatID = &chat.ID
		}
		tc.Status = model.ChatStatusOf(chat, chat != nil && sent[chat.ID], model.TaskEnded(&tasks[i], class, now))
		out[tasks[i].ID] = tc
	}
	return out, nil
}

// Statuses is the status of each chat, for the teachers' lists.
func (s *SessionService) Statuses(ctx context.Context, chats []model.ChatSession) (map[uuid.UUID]model.ChatStatus, error) {
	ids := make([]uuid.UUID, len(chats))
	for i := range chats {
		ids[i] = chats[i].ID
	}
	sent, err := s.sessions.WithMessages(ctx, ids)
	if err != nil {
		return nil, err
	}
	tasks, classes := map[uuid.UUID]*model.Task{}, map[uuid.UUID]*model.Class{}
	now := s.now()
	out := make(map[uuid.UUID]model.ChatStatus, len(chats))
	for i := range chats {
		task, ok := tasks[chats[i].TaskID]
		if !ok {
			if task, err = s.tasks.Get(ctx, chats[i].TaskID); err != nil {
				return nil, err
			}
			tasks[chats[i].TaskID] = task
		}
		ended := false
		if task != nil {
			class, ok := classes[task.ClassID]
			if !ok {
				if class, err = s.classes.Get(ctx, task.ClassID); err != nil {
					return nil, err
				}
				classes[task.ClassID] = class
			}
			ended = class != nil && model.TaskEnded(task, class, now)
		}
		out[chats[i].ID] = model.ChatStatusOf(&chats[i], sent[chats[i].ID], ended)
	}
	return out, nil
}

// MsgClassEndedChat is a message sent in a class that has ended.
const MsgClassEndedChat = model.MsgClassEnded

// ChatOpen checks that a student may chat on the task now (PRD C-4, the
// class states and E-1): enrolled in its class, the class Active and the
// task not ended. It runs on starting a chat and on every message, so a
// student removed from the class, a task that ended a minute ago, or a
// class that ends, stops the next message (PRD flow 5).
func (s *SessionService) ChatOpen(ctx context.Context, studentID uuid.UUID, task *model.Task) (*model.Class, error) {
	class, err := s.classes.Get(ctx, task.ClassID)
	if err != nil {
		return nil, err
	}
	if class == nil {
		return nil, valueErr(msgNoClass)
	}
	e, err := s.enrollments.Find(ctx, studentID, class.ID)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, permissionErr("You are not enrolled in this class.")
	}
	now := s.now()
	state := model.ClassState(class.StartDate, class.EndDate, now)
	switch {
	case state == model.ClassUpcoming:
		return nil, permissionErr("Chats open on " + class.StartDate.Format("Mon 2 Jan") + ".")
	case model.TaskEnded(task, class, now):
		return nil, permissionErr(model.MsgTaskEnded(model.TaskEnd(task, class)))
	case state == model.ClassEnded:
		return nil, permissionErr(MsgClassEndedChat)
	}
	return class, nil
}

// Start opens the student's chat on the task (SS-2): the existing one, or
// a new empty one (created) while chats are open. A student who never
// started gets no chat once the task ended (PRD p.7).
func (s *SessionService) Start(ctx context.Context, user *model.User, taskID uuid.UUID) (*ChatView, bool, error) {
	if user.Role != model.RoleStudent {
		return nil, false, permissionErr("Only students can start a chat.")
	}
	task, class, err := s.taskAndClass(ctx, taskID)
	if err != nil {
		return nil, false, err
	}
	existing, err := s.sessions.ListByStudentTasks(ctx, user.ID, []uuid.UUID{taskID})
	if err != nil {
		return nil, false, err
	}
	if len(existing) > 0 {
		v, err := s.view(ctx, &existing[0], task, class)
		return v, false, err
	}
	if _, err := s.ChatOpen(ctx, user.ID, task); err != nil {
		return nil, false, err
	}
	chat, created, err := s.sessions.Open(ctx, user.ID, taskID)
	if err != nil {
		return nil, false, err
	}
	if created {
		s.Emit(ctx, events.Event{Name: events.ChatStarted, ClassID: events.ID(class.ID), TaskID: events.ID(taskID),
			Properties: events.Props{"task_id": taskID.String()}})
	}
	v, err := s.view(ctx, chat, task, class)
	return v, created, err
}

// CanSend is checked before every message (PRD flow 5): only the chat's
// student writes (teachers and admins read), then enrolment, the class
// state and the task's end, then the chat's own completion. A refused
// message stores nothing.
func (s *SessionService) CanSend(ctx context.Context, user *model.User, chat *model.ChatSession) error {
	if user.Role != model.RoleStudent || chat.StudentID != user.ID {
		return permissionErr(MsgOnlyStudentWrites)
	}
	task, err := s.tasks.Get(ctx, chat.TaskID)
	if err != nil {
		return err
	}
	if task == nil {
		return valueErr(msgNoTask)
	}
	class, err := s.ChatOpen(ctx, user.ID, task)
	if err != nil {
		return err
	}
	if reason, note := model.ReadOnly(chat, task, class, s.now()); reason != "" {
		return permissionErr(note)
	}
	return nil
}

// Messages for Complete task (SS-4).
const (
	MsgCompleteNotStarted = "Only a task in progress can be completed."
	MsgCompleteDone       = "This task is already completed."
	MsgNoChat             = "Chat not found."
)

// Complete is the student's Complete task (S-6, SS-4): only In progress,
// only while the chat takes messages; final. The chat is then summed up
// and queued for classification.
func (s *SessionService) Complete(ctx context.Context, user *model.User, id uuid.UUID) (*ChatView, error) {
	chat, err := s.sessions.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if chat == nil {
		return nil, valueErr(MsgNoChat)
	}
	if user.Role != model.RoleStudent || chat.StudentID != user.ID {
		return nil, permissionErr("Only the student can complete this task.")
	}
	task, class, err := s.taskAndClass(ctx, chat.TaskID)
	if err != nil {
		return nil, err
	}
	v, err := s.view(ctx, chat, task, class)
	if err != nil {
		return nil, err
	}
	switch v.Status {
	case model.ChatCompleted:
		return nil, valueErr(MsgCompleteDone)
	case model.ChatNotStarted:
		return nil, valueErr(MsgCompleteNotStarted)
	}
	if _, err := s.ChatOpen(ctx, user.ID, task); err != nil {
		return nil, err
	}
	done, err := s.sessions.Complete(ctx, id, s.now(), model.CompletedByStudent)
	if err != nil {
		return nil, err
	}
	if !done {
		return nil, valueErr(MsgCompleteDone)
	}
	if chat, err = s.sessions.Get(ctx, id); err != nil {
		return nil, err
	}
	s.finish(context.WithoutCancel(ctx), chat, class)
	v, err = s.view(ctx, chat, task, class)
	if err != nil {
		return nil, err
	}
	minutes := 0
	if chat.CompletedAt != nil {
		minutes = events.Minutes(chat.CompletedAt.Sub(chat.CreatedAt).Seconds())
	}
	s.Emit(ctx, events.Event{Name: events.TaskCompleted, ClassID: events.ID(class.ID), TaskID: events.ID(task.ID),
		Properties: events.Props{"prompts": v.Prompts, "minutes_active": minutes}})
	return v, nil
}

// SaveContextSummary stores the summary of a chat's oldest turns, up to
// message index until (PRD p.35, D-031 Q-2).
func (s *SessionService) SaveContextSummary(ctx context.Context, id uuid.UUID, summary string, until int) error {
	return s.sessions.SetContextSummary(ctx, id, summary, until)
}

// MyChats is the student's chats, newest first, with their status.
func (s *SessionService) MyChats(ctx context.Context, user *model.User, skip, limit int) ([]ChatView, error) {
	if user.Role != model.RoleStudent {
		return nil, permissionErr("Only students can access their sessions.")
	}
	chats, err := s.sessions.ListByStudent(ctx, user.ID, skip, limit)
	if err != nil {
		return nil, err
	}
	out := make([]ChatView, 0, len(chats))
	for i := range chats {
		task, class, err := s.taskAndClass(ctx, chats[i].TaskID)
		if err != nil {
			return nil, err
		}
		v, err := s.view(ctx, &chats[i], task, class)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, nil
}

// Detail returns a session its student owns, or one in a class the user
// manages.
func (s *SessionService) Detail(ctx context.Context, user *model.User, id uuid.UUID) (*model.ChatSession, error) {
	sess, err := s.sessions.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, valueErr("Session not found.")
	}
	switch user.Role {
	case model.RoleStudent:
		if sess.StudentID != user.ID {
			return nil, permissionErr("Access denied.")
		}
	case model.RoleTeacher, model.RoleAdmin:
		task, err := s.tasks.Get(ctx, sess.TaskID)
		if err != nil {
			return nil, err
		}
		var class *model.Class
		if task != nil {
			if class, err = s.classes.Get(ctx, task.ClassID); err != nil {
				return nil, err
			}
		}
		if !user.Manages(class) {
			return nil, permissionErr("Access denied.")
		}
	}
	return sess, nil
}

func (s *SessionService) ListForTeacher(ctx context.Context, teacher *model.User, studentID uuid.UUID, taskID *uuid.UUID, skip, limit int) ([]model.ChatSession, error) {
	return s.sessions.ListForTeacher(ctx, teacher.TeacherScope(), studentID, taskID, skip, limit)
}

func (s *SessionService) GetForTeacher(ctx context.Context, teacher *model.User, id uuid.UUID) (*model.ChatSession, error) {
	return s.sessions.GetForTeacher(ctx, id, teacher.TeacherScope())
}
