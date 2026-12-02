package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type SessionService struct {
	sessions    repository.SessionRepository
	tasks       repository.TaskRepository
	courses     repository.CourseRepository
	classes     repository.ClassRepository
	enrollments repository.EnrollmentRepository
	analytics   *AnalyticsService
}

func NewSessionService(sessions repository.SessionRepository, tasks repository.TaskRepository, courses repository.CourseRepository,
	classes repository.ClassRepository, enrollments repository.EnrollmentRepository, analytics *AnalyticsService) *SessionService {
	return &SessionService{sessions: sessions, tasks: tasks, courses: courses, classes: classes, enrollments: enrollments, analytics: analytics}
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
	course, err := s.courses.Get(ctx, task.CourseID)
	if err != nil {
		return nil, err
	}
	if course == nil {
		return nil, valueErr("Course not found.")
	}
	classes, err := s.classes.ListByCourse(ctx, course.ID, 0, 100)
	if err != nil {
		return nil, err
	}
	if len(classes) == 0 {
		return nil, valueErr("No classes found for this course.")
	}
	enrolled := false
	for _, c := range classes {
		e, err := s.enrollments.Find(ctx, user.ID, c.ID)
		if err != nil {
			return nil, err
		}
		if e != nil {
			enrolled = true
			break
		}
	}
	if !enrolled {
		return nil, permissionErr("You are not enrolled in this course.")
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

// Detail returns a session its student owns, or one in a course the
// teacher teaches.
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
		var course *model.Course
		if task != nil {
			if course, err = s.courses.Get(ctx, task.CourseID); err != nil {
				return nil, err
			}
		}
		if !user.Manages(course) {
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
