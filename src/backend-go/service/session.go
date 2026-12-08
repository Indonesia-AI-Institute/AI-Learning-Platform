package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type SessionService struct {
	sessions    repository.SessionRepository
	tasks       repository.TaskRepository
	classes     repository.ClassRepository
	enrollments repository.EnrollmentRepository
	analytics   *AnalyticsService
	now         func() time.Time
}

func NewSessionService(sessions repository.SessionRepository, tasks repository.TaskRepository,
	classes repository.ClassRepository, enrollments repository.EnrollmentRepository, analytics *AnalyticsService) *SessionService {
	return &SessionService{sessions: sessions, tasks: tasks, classes: classes, enrollments: enrollments,
		analytics: analytics, now: utils.Now}
}

// MsgClassEndedChat is a message sent in a class that has ended.
const MsgClassEndedChat = "This class has ended. Its chats are read-only."

// ChatOpen checks that a student may chat on the task now (PRD C-4 and the
// class states): enrolled in its class, and the class Active. It runs on
// starting a chat and on every message, so a student removed from the
// class, or a class that ends, stops the next message.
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
	switch model.ClassState(class.StartDate, class.EndDate, s.now()) {
	case model.ClassUpcoming:
		return nil, permissionErr("Chats open on " + class.StartDate.Format("Mon 2 Jan") + ".")
	case model.ClassEnded:
		return nil, permissionErr(MsgClassEndedChat)
	}
	return class, nil
}

func (s *SessionService) Create(ctx context.Context, user *model.User, taskID uuid.UUID, title *string) (*model.ChatSession, error) {
	if user.Role != model.RoleStudent {
		return nil, permissionErr("Only students can create sessions.")
	}
	task, err := s.tasks.Get(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, valueErr("Task not found.")
	}
	if _, err := s.ChatOpen(ctx, user.ID, task); err != nil {
		return nil, err
	}
	sess := &model.ChatSession{ID: uuid.New(), StudentID: user.ID, TaskID: taskID, Title: title, IsActive: true}
	if err := s.sessions.Create(ctx, sess); err != nil {
		return nil, err
	}
	return sess, nil
}

func (s *SessionService) ListMine(ctx context.Context, user *model.User, skip, limit int) ([]model.ChatSession, error) {
	if user.Role != model.RoleStudent {
		return nil, permissionErr("Only students can access their sessions.")
	}
	return s.sessions.ListByStudent(ctx, user.ID, skip, limit)
}

func (s *SessionService) ListByTask(ctx context.Context, user *model.User, taskID uuid.UUID, skip, limit int) ([]model.ChatSession, error) {
	if user.Role != model.RoleStudent {
		return nil, permissionErr("Only students can access their sessions.")
	}
	task, err := s.tasks.Get(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, valueErr("Task not found.")
	}
	return s.sessions.ListByStudentAndTask(ctx, user.ID, taskID, skip, limit)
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

// ownedByStudent runs the checks shared by end, resume and delete, in the
// Python order: existence, role, ownership.
func (s *SessionService) ownedByStudent(ctx context.Context, user *model.User, id uuid.UUID, verb string) (*model.ChatSession, error) {
	sess, err := s.sessions.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, valueErr("Session not found.")
	}
	if user.Role != model.RoleStudent {
		return nil, permissionErr("Only students can " + verb + " sessions.")
	}
	if sess.StudentID != user.ID {
		return nil, permissionErr("You do not own this session.")
	}
	return sess, nil
}

func (s *SessionService) End(ctx context.Context, user *model.User, id uuid.UUID) (*model.ChatSession, error) {
	sess, err := s.ownedByStudent(ctx, user, id, "end")
	if err != nil {
		return nil, err
	}
	if !sess.IsActive {
		return nil, valueErr("Session is already ended.")
	}
	if err := s.analytics.Finalize(ctx, sess); err != nil {
		return nil, err
	}
	now := utils.Now()
	if err := s.sessions.Update(ctx, sess, map[string]any{"is_active": false, "ended_at": now}); err != nil {
		return nil, err
	}
	return sess, nil
}

// AutoEnd ends the session, or returns it unchanged if it has already
// ended (the frontend calls it whenever a student leaves a chat).
func (s *SessionService) AutoEnd(ctx context.Context, user *model.User, id uuid.UUID) (*model.ChatSession, error) {
	sess, err := s.End(ctx, user, id)
	if _, isValue := IsValueError(err); isValue {
		existing, getErr := s.sessions.Get(ctx, id)
		if getErr != nil {
			return nil, getErr
		}
		if existing == nil {
			return nil, valueErr("Session not found.")
		}
		return existing, nil
	}
	return sess, err
}

func (s *SessionService) Resume(ctx context.Context, user *model.User, id uuid.UUID) (*model.ChatSession, error) {
	sess, err := s.ownedByStudent(ctx, user, id, "resume")
	if err != nil {
		return nil, err
	}
	if sess.IsActive {
		return nil, valueErr("Session is already active.")
	}
	if err := s.sessions.Update(ctx, sess, map[string]any{"is_active": true, "ended_at": nil}); err != nil {
		return nil, err
	}
	return sess, nil
}

func (s *SessionService) Delete(ctx context.Context, user *model.User, id uuid.UUID) error {
	if _, err := s.ownedByStudent(ctx, user, id, "delete"); err != nil {
		return err
	}
	return s.sessions.Delete(ctx, id)
}

func (s *SessionService) ListForTeacher(ctx context.Context, teacher *model.User, studentID uuid.UUID, taskID *uuid.UUID, skip, limit int) ([]model.ChatSession, error) {
	return s.sessions.ListForTeacher(ctx, teacher.TeacherScope(), studentID, taskID, skip, limit)
}

func (s *SessionService) GetForTeacher(ctx context.Context, teacher *model.User, id uuid.UUID) (*model.ChatSession, error) {
	return s.sessions.GetForTeacher(ctx, id, teacher.TeacherScope())
}
