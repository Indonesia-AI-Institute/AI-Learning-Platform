package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

type TaskInput struct {
	Title       string
	Description *string
	DueDate     *time.Time
	IsActive    bool
	// AgentID is the tutor agent; nil follows the default agent.
	AgentID *uuid.UUID
}

// TaskView is a task with the class the Python _build_response attaches:
// for a teacher the course's first class, for a student their own class.
type TaskView struct {
	Task  model.Task
	Class *model.Class
}

type TaskService struct {
	tasks       repository.TaskRepository
	courses     repository.CourseRepository
	classes     repository.ClassRepository
	enrollments repository.EnrollmentRepository
	agents      *TutorAgentService
}

func NewTaskService(tasks repository.TaskRepository, courses repository.CourseRepository, classes repository.ClassRepository,
	enrollments repository.EnrollmentRepository, agents *TutorAgentService) *TaskService {
	return &TaskService{tasks: tasks, courses: courses, classes: classes, enrollments: enrollments, agents: agents}
}

// checkAgent refuses a tutor agent the user may not attach (a private agent
// of someone else's, or one that does not exist) as not found.
func (s *TaskService) checkAgent(ctx context.Context, user *model.User, id *uuid.UUID) error {
	if id == nil || s.agents == nil {
		return nil
	}
	return s.agents.CheckUsable(ctx, user, *id)
}

// enrolledClass is the first class of the course the student is enrolled in.
func (s *TaskService) enrolledClass(ctx context.Context, studentID, courseID uuid.UUID) (*model.Class, error) {
	classes, err := s.classes.ListByCourse(ctx, courseID, 0, 100)
	if err != nil {
		return nil, err
	}
	for i := range classes {
		e, err := s.enrollments.Find(ctx, studentID, classes[i].ID)
		if err != nil {
			return nil, err
		}
		if e != nil {
			return &classes[i], nil
		}
	}
	return nil, nil
}

func (s *TaskService) firstClass(ctx context.Context, courseID uuid.UUID) (*model.Class, error) {
	classes, err := s.classes.ListByCourse(ctx, courseID, 0, 100)
	if err != nil || len(classes) == 0 {
		return nil, err
	}
	return &classes[0], nil
}

func views(tasks []model.Task, class *model.Class) []TaskView {
	out := make([]TaskView, len(tasks))
	for i := range tasks {
		out[i] = TaskView{Task: tasks[i], Class: class}
	}
	return out
}

func (s *TaskService) Create(ctx context.Context, user *model.User, courseID uuid.UUID, in TaskInput) (*model.Task, error) {
	if !user.ManagesCourses() {
		return nil, permissionErr("Only teachers can create tasks.")
	}
	course, err := s.courses.Get(ctx, courseID)
	if err != nil {
		return nil, err
	}
	if course == nil {
		return nil, valueErr("Course not found.")
	}
	if !user.Manages(course) {
		return nil, permissionErr("You do not own this course.")
	}
	if err := s.checkAgent(ctx, user, in.AgentID); err != nil {
		return nil, err
	}
	t := &model.Task{
		ID: uuid.New(), CourseID: courseID, Title: in.Title, Description: in.Description, IsActive: in.IsActive,
		AgentID: in.AgentID,
	}
	t.DueDate = in.DueDate
	if err := s.tasks.Create(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *TaskService) ListByCourse(ctx context.Context, user *model.User, courseID uuid.UUID, skip, limit int) ([]TaskView, error) {
	course, err := s.courses.Get(ctx, courseID)
	if err != nil {
		return nil, err
	}
	if course == nil {
		return nil, valueErr("Course not found.")
	}
	var class *model.Class
	if user.ManagesCourses() {
		if !user.Manages(course) {
			return nil, permissionErr("Access denied.")
		}
		tasks, err := s.tasks.ListByCourse(ctx, courseID, skip, limit)
		if err != nil {
			return nil, err
		}
		if class, err = s.firstClass(ctx, courseID); err != nil {
			return nil, err
		}
		return views(tasks, class), nil
	}
	if class, err = s.enrolledClass(ctx, user.ID, course.ID); err != nil {
		return nil, err
	}
	if class == nil {
		return nil, permissionErr("You are not enrolled in this course.")
	}
	tasks, err := s.tasks.ListByCourse(ctx, courseID, skip, limit)
	if err != nil {
		return nil, err
	}
	return views(tasks, class), nil
}

// ListByClass returns every task of the class's course, as the Python
// backend does (tasks are attached to courses, not classes).
func (s *TaskService) ListByClass(ctx context.Context, user *model.User, classID uuid.UUID, skip, limit int) ([]TaskView, error) {
	class, err := s.classes.Get(ctx, classID)
	if err != nil {
		return nil, err
	}
	if class == nil {
		return nil, valueErr("Class not found.")
	}
	course, err := s.courses.Get(ctx, class.CourseID)
	if err != nil {
		return nil, err
	}
	if course == nil {
		return nil, valueErr("Course not found.")
	}
	if user.ManagesCourses() {
		if !user.Manages(course) {
			return nil, permissionErr("Access denied.")
		}
	} else {
		e, err := s.enrollments.Find(ctx, user.ID, classID)
		if err != nil {
			return nil, err
		}
		if e == nil {
			return nil, permissionErr("You are not enrolled in this class.")
		}
	}
	tasks, err := s.tasks.ListByCourse(ctx, course.ID, skip, limit)
	if err != nil {
		return nil, err
	}
	return views(tasks, class), nil
}

func (s *TaskService) Detail(ctx context.Context, user *model.User, id uuid.UUID) (*TaskView, error) {
	t, err := s.tasks.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, valueErr("Task not found.")
	}
	course, err := s.courses.Get(ctx, t.CourseID)
	if err != nil {
		return nil, err
	}
	var class *model.Class
	if user.ManagesCourses() {
		if !user.Manages(course) {
			return nil, permissionErr("Access denied.")
		}
		if class, err = s.firstClass(ctx, course.ID); err != nil {
			return nil, err
		}
		return &TaskView{Task: *t, Class: class}, nil
	}
	if class, err = s.enrolledClass(ctx, user.ID, t.CourseID); err != nil {
		return nil, err
	}
	if class == nil {
		return nil, permissionErr("Access denied.")
	}
	return &TaskView{Task: *t, Class: class}, nil
}

func (s *TaskService) owned(ctx context.Context, user *model.User, id uuid.UUID) (*model.Task, error) {
	t, err := s.tasks.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, valueErr("Task not found.")
	}
	course, err := s.courses.Get(ctx, t.CourseID)
	if err != nil {
		return nil, err
	}
	if !user.Manages(course) {
		return nil, permissionErr("You do not own this task.")
	}
	return t, nil
}

// Update applies the fields present in the request. class_id, when given
// as a string, must name a class the teacher owns: the Python backend
// stored whatever it was sent, failing with a 500 for an id that was not a
// UUID or not a class, and accepting another teacher's class.
func (s *TaskService) Update(ctx context.Context, user *model.User, id uuid.UUID, fields map[string]any, classID *string) (*model.Task, error) {
	t, err := s.owned(ctx, user, id)
	if err != nil {
		return nil, err
	}
	if classID != nil {
		cid, err := uuid.Parse(*classID)
		if err != nil {
			return nil, valueErr("Class not found.")
		}
		class, err := s.classes.Get(ctx, cid)
		if err != nil {
			return nil, err
		}
		if class == nil {
			return nil, valueErr("Class not found.")
		}
		if !user.Manages(class.Course) {
			return nil, permissionErr("You do not own this class.")
		}
		fields["class_id"] = cid
	}
	if id, ok := fields["agent_id"].(uuid.UUID); ok {
		if err := s.checkAgent(ctx, user, &id); err != nil {
			return nil, err
		}
	}
	if len(fields) > 0 {
		if err := s.tasks.Update(ctx, t, fields); err != nil {
			return nil, err
		}
	}
	return t, nil
}

func (s *TaskService) Delete(ctx context.Context, user *model.User, id uuid.UUID) error {
	if _, err := s.owned(ctx, user, id); err != nil {
		return err
	}
	return s.tasks.Delete(ctx, id)
}
