package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type CourseInput struct {
	Title       string
	Description *string
	IsActive    bool
	// TeacherID names the course's teacher when an admin creates it; a
	// teacher always creates their own courses.
	TeacherID *uuid.UUID
}

type CourseService struct {
	courses     repository.CourseRepository
	classes     repository.ClassRepository
	enrollments repository.EnrollmentRepository
	users       repository.UserRepository
}

func NewCourseService(courses repository.CourseRepository, classes repository.ClassRepository, enrollments repository.EnrollmentRepository, users repository.UserRepository) *CourseService {
	return &CourseService{courses: courses, classes: classes, enrollments: enrollments, users: users}
}

func (s *CourseService) Create(ctx context.Context, user *model.User, in CourseInput) (*model.Course, error) {
	if !user.ManagesCourses() {
		return nil, permissionErr("Only teachers can create courses.")
	}
	teacherID, err := s.courseTeacher(ctx, user, in.TeacherID)
	if err != nil {
		return nil, err
	}
	now := utils.Now()
	active := in.IsActive
	c := &model.Course{
		ID: uuid.New(), TeacherID: teacherID, Title: in.Title, Description: in.Description,
		IsActive: &active, CreatedAt: &now,
	}
	if err := s.courses.Create(ctx, c); err != nil {
		return nil, err
	}
	return s.courses.Get(ctx, c.ID)
}

// courseTeacher is the teacher a new course belongs to: the caller, or for
// an admin the active teacher they name.
func (s *CourseService) courseTeacher(ctx context.Context, user *model.User, requested *uuid.UUID) (uuid.UUID, error) {
	if !user.IsAdmin() {
		if requested != nil && *requested != user.ID {
			return uuid.Nil, permissionErr("Teachers can only create their own courses.")
		}
		return user.ID, nil
	}
	if requested == nil {
		return uuid.Nil, valueErr("teacher_id is required when an admin creates a course.")
	}
	t, err := s.users.Get(ctx, *requested)
	if err != nil {
		return uuid.Nil, err
	}
	if t == nil || t.IsDeleted || t.Role != model.RoleTeacher || t.Status != model.StatusActive {
		return uuid.Nil, valueErr("Teacher not found.")
	}
	return t.ID, nil
}

// ListMine returns a teacher's own courses, every course for an admin, or
// the courses of the classes a student is enrolled in.
func (s *CourseService) ListMine(ctx context.Context, user *model.User, skip, limit int) ([]model.Course, error) {
	switch user.Role {
	case model.RoleTeacher:
		return s.courses.ListByTeacher(ctx, user.ID, skip, limit)
	case model.RoleAdmin:
		return s.courses.ListAll(ctx, skip, limit)
	}
	enrollments, err := s.enrollments.ListAllByStudent(ctx, user.ID)
	if err != nil || len(enrollments) == 0 {
		return nil, err
	}
	classIDs := make([]uuid.UUID, len(enrollments))
	for i, e := range enrollments {
		classIDs[i] = e.ClassID
	}
	classes, err := s.classes.ListByIDs(ctx, classIDs)
	if err != nil {
		return nil, err
	}
	seen := map[uuid.UUID]bool{}
	var courseIDs []uuid.UUID
	for _, c := range classes {
		if !seen[c.CourseID] {
			seen[c.CourseID] = true
			courseIDs = append(courseIDs, c.CourseID)
		}
	}
	return s.courses.ListByIDs(ctx, courseIDs, skip, limit)
}

func (s *CourseService) ListActive(ctx context.Context, skip, limit int) ([]model.Course, error) {
	return s.courses.ListActive(ctx, skip, limit)
}

func (s *CourseService) Detail(ctx context.Context, user *model.User, id uuid.UUID) (*model.Course, error) {
	c, err := s.courses.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, valueErr("Course not found.")
	}
	if user.Role == model.RoleTeacher && c.TeacherID != user.ID {
		return nil, permissionErr("Access denied.")
	}
	return c, nil
}

func (s *CourseService) owned(ctx context.Context, user *model.User, id uuid.UUID) (*model.Course, error) {
	c, err := s.courses.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, valueErr("Course not found.")
	}
	if !user.Manages(c) {
		return nil, permissionErr("You do not own this course.")
	}
	return c, nil
}

func (s *CourseService) Update(ctx context.Context, user *model.User, id uuid.UUID, fields map[string]any) (*model.Course, error) {
	c, err := s.owned(ctx, user, id)
	if err != nil {
		return nil, err
	}
	if err := s.courses.Update(ctx, c, fields); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *CourseService) Delete(ctx context.Context, user *model.User, id uuid.UUID) error {
	if _, err := s.owned(ctx, user, id); err != nil {
		return err
	}
	// The Python backend could not delete a course that still had classes
	// or tasks (its ORM tried to null their NOT NULL course_id and failed
	// with a 500). Refuse explicitly instead of cascading the delete.
	busy, err := s.courses.HasChildren(ctx, id)
	if err != nil {
		return err
	}
	if busy {
		return &ConflictError{Msg: "Course still has classes or tasks. Delete them first."}
	}
	return s.courses.Delete(ctx, id)
}
