package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type ClassInput struct {
	Name        string
	Description *string
	CourseID    string
	IsActive    bool
}

type ClassService struct {
	classes repository.ClassRepository
	courses repository.CourseRepository
}

func NewClassService(classes repository.ClassRepository, courses repository.CourseRepository) *ClassService {
	return &ClassService{classes: classes, courses: courses}
}

func (s *ClassService) Create(ctx context.Context, user *model.User, in ClassInput) (*model.Class, error) {
	if !user.ManagesCourses() {
		return nil, permissionErr("Only teachers can create class.")
	}
	// course_id is a plain string in the Python schema; an id that is not
	// a UUID cannot name a course.
	courseID, err := uuid.Parse(in.CourseID)
	if err != nil {
		return nil, valueErr("Course not found.")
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
	now := utils.Now()
	active := in.IsActive
	c := &model.Class{
		ID: uuid.New(), CourseID: courseID, Name: in.Name, Description: in.Description, IsActive: &active, CreatedAt: &now,
	}
	if err := s.classes.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *ClassService) ListMine(ctx context.Context, user *model.User, skip, limit int) ([]model.Class, error) {
	if !user.ManagesCourses() {
		return nil, permissionErr("Only teachers can access this.")
	}
	return s.classes.ListByTeacher(ctx, user.TeacherScope(), skip, limit)
}

// ListByCourse is open to any signed-in user, as in the Python backend:
// students use it to find a class to join.
func (s *ClassService) ListByCourse(ctx context.Context, courseID uuid.UUID, skip, limit int) ([]model.Class, error) {
	return s.classes.ListByCourse(ctx, courseID, skip, limit)
}

func (s *ClassService) Detail(ctx context.Context, user *model.User, id uuid.UUID) (*model.Class, error) {
	c, err := s.classes.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, valueErr("Class not found.")
	}
	if user.Role == model.RoleTeacher && (c.Course == nil || c.Course.TeacherID != user.ID) {
		return nil, permissionErr("Access denied.")
	}
	return c, nil
}

func (s *ClassService) owned(ctx context.Context, user *model.User, id uuid.UUID) (*model.Class, error) {
	c, err := s.classes.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, valueErr("Class not found.")
	}
	if !user.Manages(c.Course) {
		return nil, permissionErr("You do not own this class.")
	}
	return c, nil
}

func (s *ClassService) Update(ctx context.Context, user *model.User, id uuid.UUID, fields map[string]any) (*model.Class, error) {
	c, err := s.owned(ctx, user, id)
	if err != nil {
		return nil, err
	}
	if err := s.classes.Update(ctx, c, fields); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *ClassService) Delete(ctx context.Context, user *model.User, id uuid.UUID) error {
	if _, err := s.owned(ctx, user, id); err != nil {
		return err
	}
	return s.classes.Delete(ctx, id)
}
