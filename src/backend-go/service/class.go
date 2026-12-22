package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// ClassInput is a class's fields (PRD p.6). Name (3–80) and description
// (≤ 300) lengths are checked by the request parsers; the rules that need
// the database or both dates are checked here.
type ClassInput struct {
	Name        string
	Description *string
	StartDate   time.Time
	EndDate     time.Time
	// OwnerID is the owning teacher. An admin names one (create, or
	// reassign on update); a teacher's own classes are theirs, so it is
	// nil or their own id.
	OwnerID *uuid.UUID
}

const (
	msgNoClass      = "Class not found."
	msgNoTeacher    = "Choose an active teacher."
	msgDateOrder    = "End date must be on or after the start date."
	msgNameTaken    = "You already have a class with this name."
	msgNameTakenFor = "This teacher already has a class with this name."
)

// ClassService is classes for the teacher routes and the admin screens:
// admins manage every class, teachers their own (PRD p.3).
type ClassService struct {
	// Hook also records the copy, invitation and removal events
	// (ClassCopyService, AdminCatalogService).
	events.Hook
	classes     repository.ClassRepository
	users       repository.UserRepository
	enrollments repository.EnrollmentRepository
	files       []ClassFiles
	ends        TaskEnds
	now         func() time.Time
}

// ClassFiles is a kind of file a class keeps in object storage (materials
// now, task images with the editor). The database cascades remove the
// rows when a class is deleted; the objects are removed through this.
type ClassFiles interface {
	ObjectKeys(ctx context.Context, classID uuid.UUID) ([]string, error)
	RemoveObjects(ctx context.Context, keys []string)
}

// AddFiles registers a kind of stored file for class deletes.
func (s *ClassService) AddFiles(f ClassFiles) { s.files = append(s.files, f) }

func NewClassService(classes repository.ClassRepository, users repository.UserRepository,
	enrollments repository.EnrollmentRepository) *ClassService {
	return &ClassService{classes: classes, users: users, enrollments: enrollments, now: utils.Now}
}

func (s *ClassService) Now() time.Time { return s.now() }

// owner is the teacher a class belongs to: the teacher themselves, or for
// an admin the active teacher they name.
func (s *ClassService) owner(ctx context.Context, user *model.User, requested *uuid.UUID) (uuid.UUID, error) {
	if !user.IsAdmin() {
		if requested != nil && *requested != user.ID {
			return uuid.Nil, permissionErr("Only an admin can choose a class's teacher.")
		}
		return user.ID, nil
	}
	if requested == nil {
		return uuid.Nil, valueErr(msgNoTeacher)
	}
	t, err := s.users.Get(ctx, *requested)
	if err != nil {
		return uuid.Nil, err
	}
	if t == nil || t.IsDeleted || t.Role != model.RoleTeacher || t.Status != model.StatusActive {
		return uuid.Nil, valueErr(msgNoTeacher)
	}
	return t.ID, nil
}

func (s *ClassService) check(ctx context.Context, user *model.User, owner uuid.UUID, in ClassInput, except *uuid.UUID) error {
	if model.DateOnly(in.EndDate).Before(model.DateOnly(in.StartDate)) {
		return valueErr(msgDateOrder)
	}
	taken, err := s.classes.NameTaken(ctx, owner, in.Name, except, model.SchoolDay(s.now()))
	if err != nil {
		return err
	}
	if taken {
		if owner == user.ID {
			return conflictErr(msgNameTaken)
		}
		return conflictErr(msgNameTakenFor)
	}
	return nil
}

func (s *ClassService) Create(ctx context.Context, user *model.User, in ClassInput) (*model.Class, error) {
	if !user.ManagesClasses() {
		return nil, permissionErr("Only teachers can create classes.")
	}
	owner, err := s.owner(ctx, user, in.OwnerID)
	if err != nil {
		return nil, err
	}
	if err := s.check(ctx, user, owner, in, nil); err != nil {
		return nil, err
	}
	now := s.now()
	c := &model.Class{
		ID: uuid.New(), OwnerID: owner, Name: in.Name, Description: in.Description,
		StartDate: model.DateOnly(in.StartDate), EndDate: model.DateOnly(in.EndDate), CreatedAt: &now,
	}
	if err := s.classes.Create(ctx, c); err != nil {
		return nil, err
	}
	s.Emit(ctx, events.Event{Name: events.ClassCreated, ClassID: events.ID(c.ID),
		Properties: events.Props{"by_role": user.Role.APIValue()}})
	return c, nil
}

// ListMine is a teacher's own classes, or every class for an admin.
func (s *ClassService) ListMine(ctx context.Context, user *model.User, skip, limit int) ([]model.Class, error) {
	if !user.ManagesClasses() {
		return nil, permissionErr("Only teachers can access this.")
	}
	return s.classes.ListByTeacher(ctx, user.TeacherScope(), skip, limit)
}

// Get is a class the user may manage.
func (s *ClassService) Get(ctx context.Context, user *model.User, id uuid.UUID) (*model.Class, error) {
	c, err := s.classes.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, valueErr(msgNoClass)
	}
	if !user.Manages(c) {
		return nil, permissionErr("You do not own this class.")
	}
	return c, nil
}

// Detail is a class its owner, an admin, or an enrolled student may see.
func (s *ClassService) Detail(ctx context.Context, user *model.User, id uuid.UUID) (*model.Class, error) {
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
	if user.Role == model.RoleStudent {
		e, err := s.enrollments.Find(ctx, user.ID, id)
		if err != nil {
			return nil, err
		}
		if e != nil {
			return c, nil
		}
	}
	return nil, permissionErr("Access denied.")
}

// MsgClassEndedEdit refuses a teacher's change to a class that has ended
// (PRD p.6: Ended, the teacher can "Read; review and revise ICAP; extend
// the end date"; WP-17, D-043 Q-g).
const MsgClassEndedEdit = "This class has ended. You can only extend its end date."

// checkEditable refuses a teacher's write in an Ended class; an admin, the
// super controller (PRD p.2), keeps full access.
func checkEditable(user *model.User, c *model.Class, now time.Time) error {
	if user.IsAdmin() || model.ClassState(c.StartDate, c.EndDate, now) != model.ClassEnded {
		return nil
	}
	return permissionErr(MsgClassEndedEdit)
}

// onlyExtends is whether in changes nothing in c but a later end date.
func onlyExtends(c *model.Class, in ClassInput) bool {
	sameDesc := (c.Description == nil && (in.Description == nil || *in.Description == "")) ||
		(c.Description != nil && in.Description != nil && *c.Description == *in.Description)
	return in.Name == c.Name && sameDesc &&
		model.DateOnly(in.StartDate).Equal(model.DateOnly(c.StartDate)) &&
		model.DateOnly(in.EndDate).After(model.DateOnly(c.EndDate)) &&
		(in.OwnerID == nil || *in.OwnerID == c.OwnerID)
}

// Update replaces the class's fields. Only an admin moves a class to
// another teacher (PRD: owner reassignable by the Admin). In an Ended
// class a teacher may only move the end date later (D-043 Q-g).
func (s *ClassService) Update(ctx context.Context, user *model.User, id uuid.UUID, in ClassInput) (*model.Class, error) {
	c, err := s.Get(ctx, user, id)
	if err != nil {
		return nil, err
	}
	if err := checkEditable(user, c, s.now()); err != nil && !onlyExtends(c, in) {
		return nil, err
	}
	owner := c.OwnerID
	if in.OwnerID != nil && *in.OwnerID != c.OwnerID {
		if owner, err = s.owner(ctx, user, in.OwnerID); err != nil {
			return nil, err
		}
	}
	if err := s.check(ctx, user, owner, in, &c.ID); err != nil {
		return nil, err
	}
	fields := map[string]any{
		"name": in.Name, "description": in.Description, "owner_id": owner,
		"start_date": model.DateOnly(in.StartDate), "end_date": model.DateOnly(in.EndDate),
	}
	endMoved := !model.DateOnly(c.EndDate).Equal(model.DateOnly(in.EndDate))
	if err := s.classes.Update(ctx, c, fields); err != nil {
		return nil, err
	}
	// Tasks without a due date end with the class (E-1): a later end date
	// reopens their chats locked by the end (D-024 Q-3).
	if endMoved && s.ends != nil {
		if err := s.ends.ReopenClass(ctx, c); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// SetTaskEnds reopens chats when the class's end date moves later.
func (s *ClassService) SetTaskEnds(e TaskEnds) { s.ends = e }

// Delete removes the class with its tasks, chats, materials and
// enrollments (the schema's cascades), then its stored objects. Keys are
// read before the delete, since the rows that hold them go with it.
func (s *ClassService) Delete(ctx context.Context, user *model.User, id uuid.UUID) error {
	c, err := s.Get(ctx, user, id)
	if err != nil {
		return err
	}
	if err := checkEditable(user, c, s.now()); err != nil {
		return err
	}
	keys := make([][]string, len(s.files))
	for i, f := range s.files {
		k, err := f.ObjectKeys(ctx, id)
		if err != nil {
			return err
		}
		keys[i] = k
	}
	if err := s.classes.Delete(ctx, id); err != nil {
		return err
	}
	for i, f := range s.files {
		if len(keys[i]) > 0 {
			f.RemoveObjects(ctx, keys[i])
		}
	}
	return nil
}
