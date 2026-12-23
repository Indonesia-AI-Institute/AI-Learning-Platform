package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// TaskInput is a task's fields. Title length (3–120) is checked by the
// request parsers; the agent is required (PRD p.7).
type TaskInput struct {
	Title       string
	Description *string
	DueDate     *time.Time
	AgentID     uuid.UUID
}

const msgNoTask = "Task not found."

// TaskView is a task with its class and, for a student, their chat on it
// (S-4).
type TaskView struct {
	Task  model.Task
	Class *model.Class
	My    *TaskChat
}

// TaskChatReader is the student's status on each task; SessionService.
type TaskChatReader interface {
	TaskChats(ctx context.Context, studentID uuid.UUID, tasks []model.Task, class *model.Class) (map[uuid.UUID]TaskChat, error)
}

// TaskEnds reopens chats locked by a task's end when the end moves into
// the future (E-5, D-024 Q-3); TaskEndService.
type TaskEnds interface {
	Reopen(ctx context.Context, tasks []model.Task, class *model.Class) error
	ReopenClass(ctx context.Context, class *model.Class) error
}

// TaskService is a class's tasks, for its owner, an admin (both manage
// them) and its enrolled students (who read them).
type TaskService struct {
	events.Hook
	tasks        repository.TaskRepository
	classes      repository.ClassRepository
	enrollments  repository.EnrollmentRepository
	agents       *TutorAgentService
	instructions TaskInstructions
	taskFiles    []TaskFiles
	chats        TaskChatReader
	ends         TaskEnds
	now          func() time.Time
}

// SetChats adds the student's own status to their task lists.
func (s *TaskService) SetChats(c TaskChatReader) { s.chats = c }

// SetTaskEnds reopens chats when a due date moves into the future.
func (s *TaskService) SetTaskEnds(e TaskEnds) { s.ends = e }

// withMy fills each view's My for a student.
func (s *TaskService) withMy(ctx context.Context, user *model.User, views []TaskView, class *model.Class) error {
	if s.chats == nil || user.Role != model.RoleStudent || class == nil {
		return nil
	}
	tasks := make([]model.Task, len(views))
	for i := range views {
		tasks[i] = views[i].Task
	}
	mine, err := s.chats.TaskChats(ctx, user.ID, tasks, class)
	if err != nil {
		return err
	}
	for i := range views {
		tc := mine[views[i].Task.ID]
		views[i].My = &tc
	}
	return nil
}

// TaskInstructions cleans a task's rich-text instructions and keeps its
// images in step with them (D-009); TaskImageService implements it.
type TaskInstructions interface {
	Clean(ctx context.Context, classID uuid.UUID, taskID *uuid.UUID, raw string) (string, []uuid.UUID, error)
	Attach(ctx context.Context, taskID uuid.UUID, ids []uuid.UUID) error
	TaskObjectKeys(ctx context.Context, taskID uuid.UUID) ([]string, error)
	RemoveObjects(ctx context.Context, keys []string)
}

// TaskFiles is another kind of stored file that goes with a task's delete
// (the chats' images, D-031 Q-1).
type TaskFiles interface {
	TaskObjectKeys(ctx context.Context, taskID uuid.UUID) ([]string, error)
	RemoveObjects(ctx context.Context, keys []string)
}

// AddTaskFiles registers a kind of stored file for task deletes.
func (s *TaskService) AddTaskFiles(f TaskFiles) { s.taskFiles = append(s.taskFiles, f) }

// SetInstructions turns on cleaning and image tracking. Without it (some
// tests) instructions are only checked for being present.
func (s *TaskService) SetInstructions(i TaskInstructions) { s.instructions = i }

// clean is the stored form of the instructions and the images they use.
// Instructions are required (PRD p.7, TS-4).
func (s *TaskService) clean(ctx context.Context, classID uuid.UUID, taskID *uuid.UUID, raw *string) (string, []uuid.UUID, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return "", nil, valueErr(MsgNoInstructions)
	}
	if s.instructions == nil {
		return *raw, nil, nil
	}
	return s.instructions.Clean(ctx, classID, taskID, *raw)
}

func NewTaskService(tasks repository.TaskRepository, classes repository.ClassRepository,
	enrollments repository.EnrollmentRepository, agents *TutorAgentService) *TaskService {
	return &TaskService{tasks: tasks, classes: classes, enrollments: enrollments, agents: agents, now: utils.Now}
}

// checkAgent refuses a tutor agent the class's tasks may not use (a
// Private agent of anyone but the class owner, or one that does not
// exist) as not found.
func (s *TaskService) checkAgent(ctx context.Context, class *model.Class, id uuid.UUID) error {
	if s.agents == nil {
		return nil
	}
	return s.agents.CheckUsable(ctx, class.OwnerID, id)
}

// class loads a class and checks the user may read its tasks: manage it,
// or be enrolled in it.
func (s *TaskService) class(ctx context.Context, user *model.User, id uuid.UUID, manage bool) (*model.Class, error) {
	c, err := s.classes.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, valueErr(msgNoClass)
	}
	if user.Manages(c) {
		return c, nil
	}
	if manage || user.Role != model.RoleStudent {
		return nil, permissionErr("You do not own this class.")
	}
	e, err := s.enrollments.Find(ctx, user.ID, id)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, permissionErr("You are not enrolled in this class.")
	}
	return c, nil
}

func (s *TaskService) Create(ctx context.Context, user *model.User, classID uuid.UUID, in TaskInput) (*model.Task, error) {
	if !user.ManagesClasses() {
		return nil, permissionErr("Only teachers can create tasks.")
	}
	class, err := s.class(ctx, user, classID, true)
	if err != nil {
		return nil, err
	}
	if err := checkEditable(user, class, s.now()); err != nil {
		return nil, err
	}
	if err := s.checkAgent(ctx, class, in.AgentID); err != nil {
		return nil, err
	}
	desc, images, err := s.clean(ctx, classID, nil, in.Description)
	if err != nil {
		return nil, err
	}
	now := s.now()
	t := &model.Task{
		ID: uuid.New(), ClassID: classID, Title: in.Title, Description: &desc, DueDate: in.DueDate,
		IsActive: true, AgentID: in.AgentID, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.tasks.Create(ctx, t); err != nil {
		return nil, err
	}
	if s.instructions != nil {
		if err := s.instructions.Attach(ctx, t.ID, images); err != nil {
			return nil, err
		}
	}
	s.taskEvent(ctx, events.TaskCreated, t)
	return t, nil
}

// taskEvent records a task write with the task's shape (PRD p.37).
func (s *TaskService) taskEvent(ctx context.Context, name string, t *model.Task) {
	p := events.Props{
		"has_image":    t.Description != nil && strings.Contains(*t.Description, "<img"),
		"has_due_date": t.DueDate != nil,
	}
	if s.agents != nil {
		if v := s.agents.Visibility(ctx, t.AgentID); v != "" {
			p["agent_visibility"] = v
		}
	}
	s.Emit(ctx, events.Event{Name: name, ClassID: events.ID(t.ClassID), TaskID: events.ID(t.ID), Properties: p})
}

// ListByClass is the class's tasks, newest first.
func (s *TaskService) ListByClass(ctx context.Context, user *model.User, classID uuid.UUID, skip, limit int) ([]TaskView, error) {
	class, err := s.class(ctx, user, classID, false)
	if err != nil {
		return nil, err
	}
	tasks, err := s.tasks.ListByClass(ctx, classID, skip, limit)
	if err != nil {
		return nil, err
	}
	out := make([]TaskView, len(tasks))
	for i := range tasks {
		out[i] = TaskView{Task: tasks[i], Class: class}
	}
	if err := s.withMy(ctx, user, out, class); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *TaskService) Detail(ctx context.Context, user *model.User, id uuid.UUID) (*TaskView, error) {
	t, err := s.tasks.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, valueErr(msgNoTask)
	}
	class, err := s.class(ctx, user, t.ClassID, false)
	if err != nil {
		if _, ok := err.(*PermissionError); ok {
			return nil, permissionErr("Access denied.")
		}
		return nil, err
	}
	views := []TaskView{{Task: *t, Class: class}}
	if err := s.withMy(ctx, user, views, class); err != nil {
		return nil, err
	}
	if user.Role == model.RoleStudent {
		e := events.Event{Name: events.TaskOpened, ClassID: events.ID(t.ClassID), TaskID: events.ID(t.ID),
			Properties: events.Props{}}
		if my := views[0].My; my != nil {
			e.Properties["status"] = string(my.Status)
		}
		s.Emit(ctx, e)
	}
	return &views[0], nil
}

// Owned is a task the user may manage, with its class.
func (s *TaskService) Owned(ctx context.Context, user *model.User, id uuid.UUID) (*model.Task, *model.Class, error) {
	t, err := s.tasks.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if t == nil {
		return nil, nil, valueErr(msgNoTask)
	}
	class, err := s.classes.Get(ctx, t.ClassID)
	if err != nil {
		return nil, nil, err
	}
	if !user.Manages(class) {
		return nil, nil, permissionErr("You do not own this task.")
	}
	return t, class, nil
}

// Update applies the fields present in the request (title, description,
// due_date, is_active, agent_id). Keeping the agent a task already has is
// always allowed, even one the user could not pick now.
// ExpectedUpdatedAt is the update field that carries the updated_at the
// editor loaded; it is never written to the row.
const ExpectedUpdatedAt = "expected_updated_at"

// MsgTaskChanged is the PRD's edit-conflict warning (p.35).
const MsgTaskChanged = "This task was changed by someone else."

func (s *TaskService) Update(ctx context.Context, user *model.User, id uuid.UUID, fields map[string]any) (*model.Task, error) {
	t, class, err := s.Owned(ctx, user, id)
	if err != nil {
		return nil, err
	}
	if err := checkEditable(user, class, s.now()); err != nil {
		return nil, err
	}
	// PRD p.35 edit conflict (WP-13, D-041 Q-4): a form that says when it
	// loaded the task is refused if anyone saved it since; checked here
	// and again in the UPDATE itself.
	expected, guarded := fields[ExpectedUpdatedAt].(time.Time)
	delete(fields, ExpectedUpdatedAt)
	if guarded && !t.UpdatedAt.Truncate(time.Microsecond).Equal(expected.Truncate(time.Microsecond)) {
		return nil, conflictErr(MsgTaskChanged)
	}
	if agentID, ok := fields["agent_id"].(uuid.UUID); ok && agentID != t.AgentID {
		if err := s.checkAgent(ctx, class, agentID); err != nil {
			return nil, err
		}
	}
	// Instructions can be changed, never cleared (PRD p.7).
	var images []uuid.UUID
	raw, setDesc := fields["description"]
	if setDesc {
		in, _ := raw.(*string)
		if v, ok := raw.(string); ok {
			in = &v
		}
		desc, ids, err := s.clean(ctx, t.ClassID, &t.ID, in)
		if err != nil {
			return nil, err
		}
		fields["description"] = desc
		images = ids
	}
	if len(fields) > 0 {
		loaded := t.UpdatedAt
		fields["updated_at"] = s.now()
		if guarded {
			ok, err := s.tasks.UpdateIfUnchanged(ctx, t, fields, loaded)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, conflictErr(MsgTaskChanged)
			}
		} else if err := s.tasks.Update(ctx, t, fields); err != nil {
			return nil, err
		}
	}
	if setDesc && s.instructions != nil {
		if err := s.instructions.Attach(ctx, t.ID, images); err != nil {
			return nil, err
		}
	}
	if _, moved := fields["due_date"]; moved && s.ends != nil {
		if err := s.ends.Reopen(ctx, []model.Task{*t}, class); err != nil {
			return nil, err
		}
	}
	s.taskEvent(ctx, events.TaskUpdated, t)
	return t, nil
}

// Delete removes the task with its chats and images (the schema's
// cascades), then the images' objects.
func (s *TaskService) Delete(ctx context.Context, user *model.User, id uuid.UUID) error {
	t, class, err := s.Owned(ctx, user, id)
	if err != nil {
		return err
	}
	if err := checkEditable(user, class, s.now()); err != nil {
		return err
	}
	var keys []string
	if s.instructions != nil {
		k, err := s.instructions.TaskObjectKeys(ctx, id)
		if err != nil {
			return err
		}
		keys = k
	}
	other := make([][]string, len(s.taskFiles))
	for i, f := range s.taskFiles {
		k, err := f.TaskObjectKeys(ctx, id)
		if err != nil {
			return err
		}
		other[i] = k
	}
	if err := s.tasks.Delete(ctx, id); err != nil {
		return err
	}
	if len(keys) > 0 {
		s.instructions.RemoveObjects(ctx, keys)
	}
	for i, f := range s.taskFiles {
		if len(other[i]) > 0 {
			f.RemoveObjects(ctx, other[i])
		}
	}
	s.taskEvent(ctx, events.TaskDeleted, t)
	return nil
}
