package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// UserAdminService is what an admin does with accounts: review
// registrations, suspend and reactivate, create accounts and reset
// passwords. Every method is for an admin caller (the route checks it).
type UserAdminService struct {
	users   repository.UserRepository
	courses repository.CourseRepository
	classes repository.ClassRepository
}

func NewUserAdminService(users repository.UserRepository, courses repository.CourseRepository, classes repository.ClassRepository) *UserAdminService {
	return &UserAdminService{users: users, courses: courses, classes: classes}
}

func (s *UserAdminService) List(ctx context.Context, f repository.UserFilter, skip, limit int) ([]model.User, error) {
	return s.users.List(ctx, f, skip, limit)
}

func (s *UserAdminService) Summary(ctx context.Context) (model.UserSummary, error) {
	var out model.UserSummary
	counts, err := s.users.CountByRoleAndStatus(ctx)
	if err != nil {
		return out, err
	}
	for _, c := range counts {
		switch c.Status {
		case model.StatusPending:
			out.Pending += c.N
		case model.StatusActive:
			out.Active += c.N
			switch c.Role {
			case model.RoleTeacher:
				out.Teachers += c.N
			case model.RoleStudent:
				out.Students += c.N
			case model.RoleAdmin:
				out.Admins += c.N
			}
		case model.StatusRejected:
			out.Rejected += c.N
		case model.StatusSuspended:
			out.Suspended += c.N
		}
	}
	if out.Courses, err = s.courses.Count(ctx); err != nil {
		return out, err
	}
	out.Classes, err = s.classes.Count(ctx)
	return out, err
}

// Create makes an active account of any role with a generated temporary
// password, which its owner must replace at first sign-in. The password is
// returned to the admin this once.
func (s *UserAdminService) Create(ctx context.Context, in RegisterInput) (*model.User, string, error) {
	password, err := utils.NewTemporaryPassword()
	if err != nil {
		return nil, "", err
	}
	in.Password = password
	u, err := newUser(in)
	if err != nil {
		return nil, "", err
	}
	u.Status = model.StatusActive
	u.MustChangePassword = true
	if err := createUser(ctx, s.users, u); err != nil {
		return nil, "", err
	}
	return u, password, nil
}

// transition is one admin action on an account's status.
type transition struct {
	verb string
	from []model.UserStatus
	to   model.UserStatus
}

var (
	approve    = transition{"approve", []model.UserStatus{model.StatusPending, model.StatusRejected}, model.StatusActive}
	reject     = transition{"reject", []model.UserStatus{model.StatusPending}, model.StatusRejected}
	suspend    = transition{"suspend", []model.UserStatus{model.StatusActive}, model.StatusSuspended}
	reactivate = transition{"reactivate", []model.UserStatus{model.StatusSuspended}, model.StatusActive}
)

func (s *UserAdminService) Approve(ctx context.Context, admin *model.User, id uuid.UUID) (*model.User, error) {
	return s.change(ctx, admin, id, approve)
}

func (s *UserAdminService) Reject(ctx context.Context, admin *model.User, id uuid.UUID) (*model.User, error) {
	return s.change(ctx, admin, id, reject)
}

func (s *UserAdminService) Suspend(ctx context.Context, admin *model.User, id uuid.UUID) (*model.User, error) {
	return s.change(ctx, admin, id, suspend)
}

func (s *UserAdminService) Reactivate(ctx context.Context, admin *model.User, id uuid.UUID) (*model.User, error) {
	return s.change(ctx, admin, id, reactivate)
}

func (s *UserAdminService) change(ctx context.Context, admin *model.User, id uuid.UUID, t transition) (*model.User, error) {
	if id == admin.ID && t.to != model.StatusActive {
		return nil, conflictErr("You cannot " + t.verb + " your own account.")
	}
	u, err := s.users.ChangeStatus(ctx, id, t.from, t.to)
	var bad *repository.StatusConflictError
	switch {
	case errors.Is(err, repository.ErrUserNotFound):
		return nil, valueErr("User not found.")
	case errors.Is(err, repository.ErrLastAdmin):
		return nil, conflictErr("You cannot " + t.verb + " the last active admin.")
	case errors.As(err, &bad):
		return nil, conflictErr("Cannot " + t.verb + " a user who is " + bad.Current.APIValue() + ".")
	}
	return u, err
}

// ResetPassword gives a user a new temporary password, which they must
// replace at their next sign-in. Until then every one of their sessions is
// limited to changing it (see the auth middleware), so a session opened
// with the old password cannot be used either.
func (s *UserAdminService) ResetPassword(ctx context.Context, admin *model.User, id uuid.UUID) (*model.User, string, error) {
	if id == admin.ID {
		return nil, "", conflictErr("Use change password for your own account.")
	}
	u, err := s.users.Get(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if u == nil || u.IsDeleted {
		return nil, "", valueErr("User not found.")
	}
	password, err := utils.NewTemporaryPassword()
	if err != nil {
		return nil, "", err
	}
	hash, err := utils.HashPassword(password)
	if err != nil {
		return nil, "", err
	}
	if err := s.users.Update(ctx, u, map[string]any{"hashed_password": hash, "must_change_password": true}); err != nil {
		return nil, "", err
	}
	return u, password, nil
}
