package service

import (
	"context"
	"errors"
	"strconv"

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
	classes repository.ClassRepository
	rollup  userRollup
}

// userRollup is the one thing the user-detail screen needs from
// AnalyticsService, which already computes it for /analytics/me.
// *AnalyticsService satisfies it; depending on the behaviour rather than
// the struct keeps this service testable without a database, since
// AnalyticsService speaks SQL directly.
type userRollup interface {
	ForUser(ctx context.Context, userID uuid.UUID) (*model.AnalyticsResponse, error)
}

func NewUserAdminService(users repository.UserRepository,
	classes repository.ClassRepository, rollup userRollup) *UserAdminService {
	return &UserAdminService{users: users, classes: classes, rollup: rollup}
}

func (s *UserAdminService) List(ctx context.Context, f repository.UserFilter, skip, limit int) ([]model.User, error) {
	return s.users.List(ctx, f, skip, limit)
}

// ListRows is the admin users table: the users matching the filter, each
// with the class membership and last activity that table shows. The
// aggregates for the whole page are fetched in one call, so the number of
// queries does not grow with the number of users.
func (s *UserAdminService) ListRows(ctx context.Context, f repository.UserFilter, skip, limit int) ([]model.AdminUserRow, error) {
	users, err := s.List(ctx, f, skip, limit)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(users))
	for i := range users {
		ids[i] = users[i].ID
	}
	data, err := s.users.AdminRows(ctx, ids)
	if err != nil {
		return nil, err
	}
	rows := make([]model.AdminUserRow, len(users))
	for i := range users {
		rows[i] = model.NewAdminUserRow(&users[i])
		d, ok := data[users[i].ID]
		if !ok {
			continue
		}
		rows[i].ClassCount = d.ClassCount
		if len(d.ClassNames) > 0 {
			rows[i].ClassNames = d.ClassNames
		}
		rows[i].LastActive = utils.IsoTimePtr(d.LastActive)
	}
	return rows, nil
}

// Detail is one account for the admin user-detail screen: the account
// itself, the class columns the users table shows, the last status change
// with the name of the admin who made it, the activity rollup
// AnalyticsService already computes, and the literacy fields that have no
// backend yet. Nothing here is aggregated a second time: the class
// columns come from the same AdminRows the table uses (for one id), and
// the rollup from the same query /analytics/me answers with.
//
// The screen's session list and category breakdown are separate routes an
// admin may already call, so they are deliberately not part of this body.
func (s *UserAdminService) Detail(ctx context.Context, id uuid.UUID) (*model.AdminUserDetail, error) {
	u, err := s.users.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	// A soft-deleted account is hidden everywhere else (List skips it,
	// ResetPassword refuses it); it must not reappear here.
	if u == nil || u.IsDeleted {
		return nil, valueErr("User not found.")
	}
	out := model.AdminUserDetail{UserResponse: model.NewUserResponse(u), ClassNames: []string{}}

	data, err := s.users.AdminRows(ctx, []uuid.UUID{u.ID})
	if err != nil {
		return nil, err
	}
	if d, ok := data[u.ID]; ok {
		out.ClassCount = d.ClassCount
		if len(d.ClassNames) > 0 {
			out.ClassNames = d.ClassNames
		}
	}

	out.StatusChangedAt = utils.IsoTimePtr(u.StatusChangedAt)
	if u.StatusChangedBy != nil {
		admin, err := s.users.Get(ctx, *u.StatusChangedBy)
		if err != nil {
			return nil, err
		}
		// The column is ON DELETE SET NULL, so a non-null id normally
		// names a row that is still there; when it cannot be read the
		// change itself is still on record, so the name is reported as
		// unknown instead of failing the request. A soft-deleted admin
		// keeps their name: they did make the change.
		if admin != nil {
			name := admin.FullName
			out.StatusChangedByName = &name
		}
	}

	activity, err := s.rollup.ForUser(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	out.TotalSessions, out.TotalPrompts = activity.TotalSessions, activity.TotalPrompts
	return &out, nil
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
	u, err := s.users.ChangeStatus(ctx, id, t.from, t.to, admin.ID)
	var bad *repository.StatusConflictError
	var owns *repository.OwnsClassesError
	switch {
	case errors.Is(err, repository.ErrUserNotFound):
		return nil, valueErr("User not found.")
	case errors.Is(err, repository.ErrLastAdmin):
		return nil, conflictErr("You cannot " + t.verb + " the last active admin.")
	case errors.As(err, &owns):
		// PRD R-3.
		return nil, conflictErr("This teacher still owns " + plural(owns.N, "class", "classes") +
			". Reassign them to another teacher first.")
	case errors.As(err, &bad):
		return nil, conflictErr("Cannot " + t.verb + " a user who is " + bad.Current.APIValue() + ".")
	}
	return u, err
}

// ChangeRole moves an account to another role. A role change is not a
// status change: it goes nowhere near the generic Update (a bare UPDATE
// with no lock and no checks) but through the repository's guarded
// ChangeRole, which runs the whole read-check-write under the same
// advisory lock the status transitions use.
//
// Changing a role deletes nothing — the cascades and the classes
// foreign key only fire on a delete — but it can leave rows referencing
// a user whose new role cannot hold them, which silently breaks the
// teacher views (User.TeacherScope, User.ManagesClasses). Those cases are
// refused as conflicts, with the count in the message, because the remedy
// (reassign or remove that data) is the admin's to choose.
//
// No audit columns are written: status_changed_by/at describe a status
// change, and a role change is not one.
func (s *UserAdminService) ChangeRole(ctx context.Context, admin *model.User, id uuid.UUID, to model.UserRole) (*model.User, error) {
	// Refused before the repository is asked at all, so no transaction
	// is opened for a request that cannot succeed. Asking for the role
	// you already have writes nothing, so it is not a self-demotion.
	if id == admin.ID && to != admin.Role {
		return nil, conflictErr("You cannot change the role of your own account.")
	}
	u, err := s.users.ChangeRole(ctx, id, to, admin.ID)
	var data *repository.RoleDataError
	switch {
	case errors.Is(err, repository.ErrUserNotFound):
		return nil, valueErr("User not found.")
	case errors.Is(err, repository.ErrSelfRoleChange):
		// The repository enforces this too, under the lock.
		return nil, conflictErr("You cannot change the role of your own account.")
	case errors.Is(err, repository.ErrLastAdmin):
		return nil, conflictErr("You cannot change the role of the last active admin.")
	case errors.As(err, &data):
		return nil, conflictErr(roleDataMessage(data))
	}
	return u, err
}

// roleDataMessage explains a refused role change in terms of what the
// admin has to do about it, since only they can decide where that data
// should go.
func roleDataMessage(e *repository.RoleDataError) string {
	switch e.Kind {
	case repository.RoleDataClasses:
		return "This user still owns " + plural(e.N, "class", "classes") +
			". Reassign or delete them before changing the role."
	case repository.RoleDataEnrollments:
		return "This user is still enrolled in " + plural(e.N, "class", "classes") +
			". Remove the enrollments before changing the role."
	}
	return "This user still has data that their new role cannot hold."
}

func plural(n int64, one, many string) string {
	word := many
	if n == 1 {
		word = one
	}
	return strconv.FormatInt(n, 10) + " " + word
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
