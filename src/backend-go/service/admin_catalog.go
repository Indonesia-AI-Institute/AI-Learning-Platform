package service

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// AdminCatalogService is the admin classes screens (Go only): class cards,
// a class's tasks, students, chats and invitation code. Every route is
// admin only (see the access map); class and task writes go through
// ClassService and TaskService, which hold the rules.
type AdminCatalogService struct {
	catalog repository.AdminCatalogRepository
	classes *ClassService
	tasks   *TaskService
	now     func() time.Time
}

func NewAdminCatalogService(catalog repository.AdminCatalogRepository, classes *ClassService, tasks *TaskService) *AdminCatalogService {
	return &AdminCatalogService{catalog: catalog, classes: classes, tasks: tasks, now: utils.Now}
}

const (
	msgNoStudent = "This student is not enrolled in the class."
	// InviteCodeTTL is how long an invitation code works (PRD C-2).
	InviteCodeTTL = 10 * time.Minute
	// MsgBadInvite is what a student sees for an unknown or expired code
	// (PRD SS-1).
	MsgBadInvite  = "This code is not valid. Ask your teacher for a new one."
	msgClassEnded = "This class has ended. You can no longer join it."
)

func (s *AdminCatalogService) Now() time.Time { return s.now() }

// ---- classes

func (s *AdminCatalogService) Classes(ctx context.Context, state, query string) ([]repository.ClassRow, error) {
	return s.catalog.Classes(ctx, repository.ClassFilter{State: state, Query: strings.TrimSpace(query),
		Today: model.SchoolDay(s.now())})
}

// SchoolClasses is every class in the school for a teacher's Classes page
// (PRD T-1): cards with owner, dates and counts, never students, chats or
// codes. A teacher may copy any of them but manage only their own (T-2).
func (s *AdminCatalogService) SchoolClasses(ctx context.Context, user *model.User, state, query string) ([]repository.ClassRow, error) {
	if !user.ManagesClasses() {
		return nil, permissionErr("Only teachers can access this.")
	}
	return s.Classes(ctx, state, query)
}

func (s *AdminCatalogService) Class(ctx context.Context, id uuid.UUID) (*repository.ClassRow, error) {
	row, err := s.catalog.Class(ctx, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, valueErr(msgNoClass)
	}
	return row, nil
}

// ManagedClass is a class the user may manage: its owner teacher or an
// admin (the owner routes of the class detail, WP-8). Another teacher gets
// "Access denied.", like every other class they do not own.
func (s *AdminCatalogService) ManagedClass(ctx context.Context, user *model.User, id uuid.UUID) (*repository.ClassRow, error) {
	row, err := s.Class(ctx, id)
	if err != nil {
		return nil, err
	}
	if !user.Manages(&model.Class{ID: row.ID, OwnerID: row.OwnerID}) {
		return nil, permissionErr("Access denied.")
	}
	return row, nil
}

func (s *AdminCatalogService) CreateClass(ctx context.Context, admin *model.User, in ClassInput) (*repository.ClassRow, error) {
	c, err := s.classes.Create(ctx, admin, in)
	if err != nil {
		return nil, err
	}
	return s.Class(ctx, c.ID)
}

func (s *AdminCatalogService) UpdateClass(ctx context.Context, admin *model.User, id uuid.UUID, in ClassInput) (*repository.ClassRow, error) {
	if _, err := s.classes.Update(ctx, admin, id, in); err != nil {
		return nil, err
	}
	return s.Class(ctx, id)
}

func (s *AdminCatalogService) DeleteClass(ctx context.Context, admin *model.User, id uuid.UUID) error {
	return s.classes.Delete(ctx, admin, id)
}

// ---- tasks

func (s *AdminCatalogService) Tasks(ctx context.Context, classID uuid.UUID) ([]repository.AdminTaskRow, error) {
	if _, err := s.Class(ctx, classID); err != nil {
		return nil, err
	}
	return s.catalog.Tasks(ctx, classID)
}

// TaskRow is one task as the Tasks tab renders it.
func (s *AdminCatalogService) TaskRow(ctx context.Context, t *model.Task) (*repository.AdminTaskRow, error) {
	rows, err := s.catalog.Tasks(ctx, t.ClassID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].ID == t.ID {
			return &rows[i], nil
		}
	}
	return nil, valueErr(msgNoTask)
}

func (s *AdminCatalogService) CreateTask(ctx context.Context, admin *model.User, classID uuid.UUID, in TaskInput) (*repository.AdminTaskRow, error) {
	t, err := s.tasks.Create(ctx, admin, classID, in)
	if err != nil {
		return nil, err
	}
	return s.TaskRow(ctx, t)
}

func (s *AdminCatalogService) UpdateTask(ctx context.Context, admin *model.User, id uuid.UUID, fields map[string]any) (*repository.AdminTaskRow, error) {
	t, err := s.tasks.Update(ctx, admin, id, fields)
	if err != nil {
		return nil, err
	}
	return s.TaskRow(ctx, t)
}

func (s *AdminCatalogService) DeleteTask(ctx context.Context, admin *model.User, id uuid.UUID) error {
	return s.tasks.Delete(ctx, admin, id)
}

// ---- invitation codes

// inviteAlphabet is uppercase letters and digits without look-alikes
// (PRD C-1: no 0, O, 1, I).
const inviteAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// InviteCodeLength is the length of a code (PRD C-1).
const InviteCodeLength = 8

func newInviteCode() (string, error) {
	b := make([]byte, InviteCodeLength)
	max := big.NewInt(int64(len(inviteAlphabet)))
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = inviteAlphabet[n.Int64()]
	}
	return string(b), nil
}

// NormalizeInviteCode accepts a code typed in any case, with spaces or
// dashes; "" if it cannot be a code.
func NormalizeInviteCode(raw string) string {
	s := strings.ToUpper(strings.Join(strings.Fields(raw), ""))
	s = strings.ReplaceAll(s, "-", "")
	if len(s) != InviteCodeLength {
		return ""
	}
	for _, r := range s {
		if !strings.ContainsRune(inviteAlphabet, r) {
			return ""
		}
	}
	return s
}

// InviteCode returns the class's code while it is still valid, or makes a
// new one; renew always makes a new one, which ends the old one (PRD C-3).
// An Ended class takes no students, so it gets no code.
func (s *AdminCatalogService) InviteCode(ctx context.Context, classID uuid.UUID, renew bool) (string, time.Time, error) {
	c, err := s.classes.classes.Get(ctx, classID)
	if err != nil {
		return "", time.Time{}, err
	}
	if c == nil {
		return "", time.Time{}, valueErr(msgNoClass)
	}
	now := s.now()
	if model.ClassState(c.StartDate, c.EndDate, now) == model.ClassEnded {
		return "", time.Time{}, conflictErr("This class has ended. Extend its end date to invite students.")
	}
	if !renew && c.InviteCode != nil && c.InviteExpiresAt != nil && c.InviteExpiresAt.After(now) {
		return *c.InviteCode, *c.InviteExpiresAt, nil
	}
	expires := now.Add(InviteCodeTTL)
	for range 5 {
		code, err := newInviteCode()
		if err != nil {
			return "", time.Time{}, err
		}
		ok, err := s.catalog.SetInviteCode(ctx, classID, code, expires)
		if err != nil {
			return "", time.Time{}, err
		}
		if ok {
			s.classes.Emit(ctx, events.Event{Name: events.InvitationCodeGenerated, ClassID: events.ID(classID),
				Properties: byRole(ctx)})
			return code, expires, nil
		}
	}
	return "", time.Time{}, errors.New("could not find a free invitation code")
}

// OwnInviteCode is InviteCode for a class the user manages: its owner
// teacher, or an admin (PRD T-2, TS-3; D-018 Q-4).
func (s *AdminCatalogService) OwnInviteCode(ctx context.Context, user *model.User, classID uuid.UUID, renew bool) (string, time.Time, error) {
	if _, err := s.classes.Get(ctx, user, classID); err != nil {
		return "", time.Time{}, err
	}
	return s.InviteCode(ctx, classID, renew)
}

// ClassForInviteCode is the class a valid, unexpired code opens (PRD C-4):
// Upcoming and Active classes take students, Ended ones do not.
func (s *AdminCatalogService) ClassForInviteCode(ctx context.Context, raw string) (*model.Class, error) {
	code := NormalizeInviteCode(raw)
	if code == "" {
		return nil, valueErr(MsgBadInvite)
	}
	c, err := s.catalog.ClassByInviteCode(ctx, code)
	if err != nil {
		return nil, err
	}
	now := s.now()
	switch {
	case c == nil:
		s.joinFailed(ctx, nil, events.JoinInvalidCode)
		return nil, valueErr(MsgBadInvite)
	case c.InviteExpiresAt == nil || !c.InviteExpiresAt.After(now):
		// The student is told only that the code is not valid; the
		// event keeps the reason.
		s.joinFailed(ctx, c, events.JoinExpiredCode)
		return nil, valueErr(MsgBadInvite)
	case model.ClassState(c.StartDate, c.EndDate, now) == model.ClassEnded:
		s.joinFailed(ctx, c, events.JoinClassEnded)
		return nil, conflictErr(msgClassEnded)
	}
	return c, nil
}

// joinFailed records class_join_failed; c is nil for an unknown code.
func (s *AdminCatalogService) joinFailed(ctx context.Context, c *model.Class, reason string) {
	e := events.Event{Name: events.ClassJoinFailed, Properties: events.Props{"reason": reason}}
	if c != nil {
		e.ClassID = events.ID(c.ID)
	}
	s.classes.Emit(ctx, e)
}

// byRole is the by_role property: the acting user's role.
func byRole(ctx context.Context) events.Props {
	p := events.Props{}
	if a, ok := events.ActorFrom(ctx); ok {
		p["by_role"] = a.Role
	}
	return p
}

// ---- students and chats

func (s *AdminCatalogService) Students(ctx context.Context, classID uuid.UUID) ([]repository.ClassStudentRow, error) {
	if _, err := s.Class(ctx, classID); err != nil {
		return nil, err
	}
	return s.catalog.Students(ctx, classID)
}

func (s *AdminCatalogService) RemoveStudent(ctx context.Context, user *model.User, classID, studentID uuid.UUID) error {
	if _, err := s.Class(ctx, classID); err != nil {
		return err
	}
	c, err := s.classes.classes.Get(ctx, classID)
	if err != nil {
		return err
	}
	if c != nil {
		if err := checkEditable(user, c, s.now()); err != nil {
			return err
		}
	}
	ok, err := s.catalog.RemoveStudent(ctx, classID, studentID)
	if err != nil {
		return err
	}
	if !ok {
		return valueErr(msgNoStudent)
	}
	s.classes.Emit(ctx, events.Event{Name: events.StudentRemoved, ClassID: events.ID(classID), Properties: byRole(ctx)})
	return nil
}
