package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// In-memory repositories for the class-centric rules. Methods a test does
// not use stay on the nil embedded interfaces and would panic.

// clock is 2026-12-07 16:00 in Jakarta, so the school day is 7 Dec.
var clock = time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)

func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

var admin = &model.User{ID: uuid.New(), Role: model.RoleAdmin, Status: model.StatusActive}

func teacher() *model.User {
	return &model.User{ID: uuid.New(), Role: model.RoleTeacher, Status: model.StatusActive, FullName: "Teacher"}
}

func isValue(err error, msg string) bool {
	ve, ok := IsValueError(err)
	return ok && ve.Msg == msg
}

func isConflict(err error) bool {
	var ce *ConflictError
	return errors.As(err, &ce)
}

func isPermission(err error) bool {
	_, ok := IsPermissionError(err)
	return ok
}

type fakeClasses struct {
	repository.ClassRepository
	byID map[uuid.UUID]*model.Class
}

func newFakeClasses() *fakeClasses { return &fakeClasses{byID: map[uuid.UUID]*model.Class{}} }

func (f *fakeClasses) add(c *model.Class) *model.Class {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	f.byID[c.ID] = c
	return c
}

func (f *fakeClasses) Get(_ context.Context, id uuid.UUID) (*model.Class, error) {
	if c, ok := f.byID[id]; ok {
		cp := *c
		return &cp, nil
	}
	return nil, nil
}

func (f *fakeClasses) Create(_ context.Context, c *model.Class) error {
	f.byID[c.ID] = c
	return nil
}

func (f *fakeClasses) Update(_ context.Context, c *model.Class, fields map[string]any) error {
	stored := f.byID[c.ID]
	for k, v := range fields {
		switch k {
		case "name":
			stored.Name = v.(string)
		case "owner_id":
			stored.OwnerID = v.(uuid.UUID)
		case "start_date":
			stored.StartDate = v.(time.Time)
		case "end_date":
			stored.EndDate = v.(time.Time)
		}
	}
	*c = *stored
	return nil
}

func (f *fakeClasses) Delete(_ context.Context, id uuid.UUID) error {
	delete(f.byID, id)
	return nil
}

func (f *fakeClasses) NameTaken(_ context.Context, owner uuid.UUID, name string, except *uuid.UUID, today time.Time) (bool, error) {
	for _, c := range f.byID {
		if c.OwnerID != owner || (except != nil && c.ID == *except) || c.EndDate.Before(today) {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(c.Name), strings.TrimSpace(name)) {
			return true, nil
		}
	}
	return false, nil
}

type fakeUsers struct {
	repository.UserRepository
	byID map[uuid.UUID]*model.User
}

func (f *fakeUsers) Get(_ context.Context, id uuid.UUID) (*model.User, error) {
	return f.byID[id], nil
}

type fakeEnrollments struct {
	repository.EnrollmentRepository
	rows []model.Enrollment
}

func (f *fakeEnrollments) Find(_ context.Context, studentID, classID uuid.UUID) (*model.Enrollment, error) {
	for i := range f.rows {
		if f.rows[i].StudentID == studentID && f.rows[i].ClassID == classID {
			e := f.rows[i]
			return &e, nil
		}
	}
	return nil, nil
}

func (f *fakeEnrollments) Create(_ context.Context, e *model.Enrollment) error {
	f.rows = append(f.rows, *e)
	return nil
}

func (f *fakeEnrollments) enroll(studentID, classID uuid.UUID) {
	f.rows = append(f.rows, model.Enrollment{ID: uuid.New(), StudentID: studentID, ClassID: classID})
}

type fakeTasks struct {
	repository.TaskRepository
	byID map[uuid.UUID]*model.Task
}

func (f *fakeTasks) Get(_ context.Context, id uuid.UUID) (*model.Task, error) {
	if t, ok := f.byID[id]; ok {
		cp := *t
		return &cp, nil
	}
	return nil, nil
}

func (f *fakeTasks) Create(_ context.Context, t *model.Task) error {
	f.byID[t.ID] = t
	return nil
}

// fakeCatalog records invitation codes and student removals.
type fakeCatalog struct {
	repository.AdminCatalogRepository
	classes *fakeClasses
	taken   int // SetInviteCode reports a clash this many times first
	removed []uuid.UUID
}

func (f *fakeCatalog) Class(_ context.Context, id uuid.UUID) (*repository.ClassRow, error) {
	c, ok := f.classes.byID[id]
	if !ok {
		return nil, nil
	}
	return &repository.ClassRow{ID: id, Name: c.Name, StartDate: c.StartDate, EndDate: c.EndDate, OwnerID: c.OwnerID}, nil
}

func (f *fakeCatalog) SetInviteCode(_ context.Context, classID uuid.UUID, code string, expires time.Time) (bool, error) {
	if f.taken > 0 {
		f.taken--
		return false, nil
	}
	c := f.classes.byID[classID]
	c.InviteCode, c.InviteExpiresAt = &code, &expires
	return true, nil
}

func (f *fakeCatalog) ClassByInviteCode(_ context.Context, code string) (*model.Class, error) {
	for _, c := range f.classes.byID {
		if c.InviteCode != nil && *c.InviteCode == code {
			cp := *c
			return &cp, nil
		}
	}
	return nil, nil
}

func (f *fakeCatalog) RemoveStudent(_ context.Context, _, studentID uuid.UUID) (bool, error) {
	if studentID == uuid.Nil {
		return false, nil
	}
	f.removed = append(f.removed, studentID)
	return true, nil
}

// world is a set of services over shared fakes, at clock.
type world struct {
	classes     *fakeClasses
	users       *fakeUsers
	enrollments *fakeEnrollments
	tasks       *fakeTasks
	catalog     *fakeCatalog
	classSvc    *ClassService
	taskSvc     *TaskService
	adminSvc    *AdminCatalogService
	sessionSvc  *SessionService
	enrollSvc   *EnrollmentService
}

func newWorld() *world {
	w := &world{classes: newFakeClasses(), users: &fakeUsers{byID: map[uuid.UUID]*model.User{}},
		enrollments: &fakeEnrollments{}, tasks: &fakeTasks{byID: map[uuid.UUID]*model.Task{}}}
	w.catalog = &fakeCatalog{classes: w.classes}
	now := func() time.Time { return clock }
	w.classSvc = NewClassService(w.classes, w.users, w.enrollments)
	w.classSvc.now = now
	w.taskSvc = NewTaskService(w.tasks, w.classes, w.enrollments, nil)
	w.taskSvc.now = now
	w.adminSvc = NewAdminCatalogService(w.catalog, w.classSvc, w.taskSvc)
	w.adminSvc.now = now
	w.sessionSvc = NewSessionService(nil, w.tasks, w.classes, w.enrollments, nil)
	w.sessionSvc.now = now
	w.enrollSvc = NewEnrollmentService(w.enrollments, w.classes)
	w.enrollSvc.now = now
	return w
}

func (w *world) teacher() *model.User {
	t := teacher()
	w.users.byID[t.ID] = t
	return t
}

// addUser stores u with a new ID and returns that ID.
func (w *world) addUser(u *model.User) *uuid.UUID {
	u.ID = uuid.New()
	w.users.byID[u.ID] = u
	return &u.ID
}

// valueIs matches a ValueError with msg, for tables of error checks.
func valueIs(msg string) func(error) bool {
	return func(err error) bool { return isValue(err, msg) }
}

// noErr matches success, for tables of error checks.
func noErr(err error) bool { return err == nil }
