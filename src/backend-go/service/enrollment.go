package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type EnrollmentService struct {
	events.Hook
	enrollments repository.EnrollmentRepository
	classes     repository.ClassRepository
	now         func() time.Time
}

func NewEnrollmentService(enrollments repository.EnrollmentRepository, classes repository.ClassRepository) *EnrollmentService {
	return &EnrollmentService{enrollments: enrollments, classes: classes, now: utils.Now}
}

func (s *EnrollmentService) Enroll(ctx context.Context, student *model.User, classID uuid.UUID) (*model.Enrollment, error) {
	if student.Role != model.RoleStudent {
		return nil, permissionErr("Only students can enroll in class.")
	}
	c, err := s.classes.Get(ctx, classID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, valueErr("Class not found.")
	}
	if model.ClassState(c.StartDate, c.EndDate, s.now()) == model.ClassEnded {
		return nil, valueErr("Class is not active.")
	}
	existing, err := s.enrollments.Find(ctx, student.ID, classID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, valueErr("Already enrolled in this class.")
	}
	e := &model.Enrollment{ID: uuid.New(), StudentID: student.ID, ClassID: classID}
	if err := s.enrollments.Create(ctx, e); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, valueErr("Already enrolled in this class.")
		}
		return nil, err
	}
	s.Emit(ctx, events.Event{Name: events.ClassJoined, ClassID: events.ID(classID),
		Properties: events.Props{"class_state": string(model.ClassState(c.StartDate, c.EndDate, s.now()))}})
	return e, nil
}

// Join enrolls a student through an invitation code's class (PRD C-4). A
// student already in the class is not an error: the join is ignored and
// their enrollment returned, with created false.
func (s *EnrollmentService) Join(ctx context.Context, student *model.User, classID uuid.UUID) (*model.Enrollment, bool, error) {
	if student.Role != model.RoleStudent {
		return nil, false, permissionErr("Only students can enroll in class.")
	}
	existing, err := s.enrollments.Find(ctx, student.ID, classID)
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		return existing, false, nil
	}
	e, err := s.Enroll(ctx, student, classID)
	if ve, ok := IsValueError(err); ok && ve.Msg == "Already enrolled in this class." {
		// Lost a race with a second join of the same student.
		existing, ferr := s.enrollments.Find(ctx, student.ID, classID)
		if ferr != nil || existing == nil {
			return nil, false, err
		}
		return existing, false, nil
	}
	return e, err == nil, err
}

func (s *EnrollmentService) Unenroll(ctx context.Context, student *model.User, id uuid.UUID) error {
	if student.Role != model.RoleStudent {
		return permissionErr("Only students can unenroll.")
	}
	e, err := s.enrollments.Get(ctx, id)
	if err != nil {
		return err
	}
	if e == nil {
		return valueErr("Enrollment not found.")
	}
	if e.StudentID != student.ID {
		return permissionErr("You do not own this enrollment.")
	}
	return s.enrollments.Delete(ctx, id)
}

func (s *EnrollmentService) ListMine(ctx context.Context, student *model.User, skip, limit int) ([]model.Enrollment, error) {
	if student.Role != model.RoleStudent {
		return nil, permissionErr("Only students can view enrollments.")
	}
	return s.enrollments.ListByStudent(ctx, student.ID, skip, limit)
}

func (s *EnrollmentService) ListByClass(ctx context.Context, user *model.User, classID uuid.UUID, skip, limit int) ([]model.Enrollment, error) {
	if !user.ManagesClasses() {
		return nil, permissionErr("Only teachers can view class enrollments.")
	}
	c, err := s.classes.GetOwnedByTeacher(ctx, classID, user.TeacherScope())
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, permissionErr("You do not own this class or class not found.")
	}
	return s.enrollments.ListByClass(ctx, classID, skip, limit)
}
