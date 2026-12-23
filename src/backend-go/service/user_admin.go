package service

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// UserAdminService is what an admin does with accounts: review
// registrations, suspend and reactivate, create accounts and reset
// passwords. Every method is for an admin caller (the route checks it).
type UserAdminService struct {
	events.Hook
	users    repository.UserRepository
	classes  repository.ClassRepository
	rollup   userRollup
	insights repository.AdminInsightsRepository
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
	classes repository.ClassRepository, rollup userRollup, insights repository.AdminInsightsRepository) *UserAdminService {
	return &UserAdminService{users: users, classes: classes, rollup: rollup, insights: insights}
}

// recentChatsSize is how many chats the admin user detail lists.
const recentChatsSize = 3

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
func (s *UserAdminService) Detail(ctx context.Context, admin *model.User, id uuid.UUID) (*model.AdminUserDetail, error) {
	u, err := s.users.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	// A soft-deleted account is hidden everywhere else (List skips it,
	// ResetPassword refuses it); it must not reappear here.
	if u == nil || u.IsDeleted {
		return nil, valueErr("User not found.")
	}
	out := model.AdminUserDetail{UserResponse: model.NewUserResponse(u), ClassNames: []string{},
		RecentChats: []model.AdminUserChat{}}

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

	if u.Role == model.RoleStudent {
		if out.Literacy, err = s.literacy(ctx, u.ID); err != nil {
			return nil, err
		}
		chats, err := s.insights.UserChats(ctx, u.ID, recentChatsSize)
		if err != nil {
			return nil, err
		}
		for _, c := range chats {
			out.RecentChats = append(out.RecentChats, model.AdminUserChat{SessionID: c.SessionID,
				TaskTitle: c.TaskTitle, ClassName: c.ClassName, At: utils.IsoTime{Time: c.At}, Messages: c.Messages})
		}
	}
	if out.RoleOptions, err = s.roleOptions(ctx, admin, u); err != nil {
		return nil, err
	}
	return &out, nil
}

// literacy is a student's one literacy result (PRD A-4, D-021): not
// taken, in progress, grading (an essay Pending or Failed), or final with
// its score.
func (s *UserAdminService) literacy(ctx context.Context, studentID uuid.UUID) (*model.AdminUserLiteracy, error) {
	a, err := s.insights.UserAttempt(ctx, studentID)
	if err != nil {
		return nil, err
	}
	switch {
	case a == nil:
		return &model.AdminUserLiteracy{Status: model.LiteracyNotTaken}, nil
	case a.Status != model.AttemptSubmitted:
		return &model.AdminUserLiteracy{Status: model.LiteracyInProgress}, nil
	}
	out := &model.AdminUserLiteracy{Status: model.LiteracyGrading, SubmittedAt: utils.IsoTimePtr(a.SubmittedAt)}
	if a.IsFinal {
		score, max := a.MCScore+a.EssayScore, a.MCMax+a.EssayMax
		out.Status, out.Score, out.MaxScore, out.Percent = model.LiteracyFinal, &score, &max, literacyPercent(score, max)
	}
	return out, nil
}

// roleOptions says which roles the account may move to now, with the
// reason a role is not open, in the words ChangeRole would refuse with.
// The server checks again when the role is changed.
func (s *UserAdminService) roleOptions(ctx context.Context, admin, u *model.User) ([]model.RoleOption, error) {
	data, err := s.insights.RoleData(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	lastAdmin := false
	if u.Role == model.RoleAdmin && u.Status == model.StatusActive {
		counts, err := s.users.CountByRoleAndStatus(ctx)
		if err != nil {
			return nil, err
		}
		lastAdmin = people(counts).Admins <= 1
	}
	out := make([]model.RoleOption, 0, 3)
	for _, r := range []model.UserRole{model.RoleStudent, model.RoleTeacher, model.RoleAdmin} {
		reason := roleBlock(u, admin, r, data, lastAdmin)
		opt := model.RoleOption{Role: r.APIValue(), Allowed: reason == ""}
		if reason != "" {
			opt.Reason = &reason
		}
		out = append(out, opt)
	}
	return out, nil
}

// roleBlock is why u cannot move to role r now, or "" when it can (or
// already has it). It gives the reasons ChangeRole refuses with, in the
// same order.
func roleBlock(u, admin *model.User, r model.UserRole, data repository.RoleData, lastAdmin bool) string {
	switch {
	case r == u.Role:
		return ""
	case u.ID == admin.ID:
		return "You cannot change the role of your own account."
	case lastAdmin:
		return "You cannot change the role of the last active admin."
	}
	if e := data.Block(); e != nil {
		return roleDataMessage(e)
	}
	return ""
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

// Create makes an active account of any role with the password the admin
// typed, or a generated one when they typed none (AS-1, D-021). Either way
// its owner must replace it at first sign-in (PRD p.3: always set), and it
// is returned to the admin this once.
func (s *UserAdminService) Create(ctx context.Context, in RegisterInput) (*model.User, string, error) {
	return s.create(ctx, in, events.SourceForm)
}

// create is Create, recording user_created with how the account was made
// (form or csv).
func (s *UserAdminService) create(ctx context.Context, in RegisterInput, source string) (*model.User, string, error) {
	password := in.Password
	if password == "" {
		var err error
		if password, err = utils.NewTemporaryPassword(); err != nil {
			return nil, "", err
		}
	} else if !utils.PasswordFits(password) {
		return nil, "", valueErr(utils.PasswordRuleMessage)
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
	s.Emit(ctx, events.Event{Name: events.UserCreated,
		Properties: accountProps(ctx, u.ID, events.Props{"role": u.Role.APIValue(), "source": source})})
	return u, password, nil
}

// accountProps are the properties of an admin's action on account target:
// the acting admin (from the request) and the account acted on.
func accountProps(ctx context.Context, target uuid.UUID, extra events.Props) events.Props {
	p := events.Props{"target_user_id": target.String()}
	if a, ok := events.ActorFrom(ctx); ok {
		p["by_admin"] = a.UserID.String()
	}
	for k, v := range extra {
		p[k] = v
	}
	return p
}

// transition is one admin action on an account's status.
type transition struct {
	verb  string
	from  []model.UserStatus
	to    model.UserStatus
	event string // recorded once it succeeds
}

var (
	approve = transition{"approve", []model.UserStatus{model.StatusPending, model.StatusRejected}, model.StatusActive,
		events.RegistrationApproved}
	reject     = transition{"reject", []model.UserStatus{model.StatusPending}, model.StatusRejected, events.RegistrationRejected}
	suspend    = transition{"suspend", []model.UserStatus{model.StatusActive}, model.StatusSuspended, events.UserDeactivated}
	reactivate = transition{"reactivate", []model.UserStatus{model.StatusSuspended}, model.StatusActive,
		events.UserReactivated}
)

// changed records t's event for account u.
func (s *UserAdminService) changed(ctx context.Context, t transition, u *model.User) {
	var extra events.Props
	if t.event == events.RegistrationApproved {
		extra = events.Props{"final_role": u.Role.APIValue()}
	}
	s.Emit(ctx, events.Event{Name: t.event, Properties: accountProps(ctx, u.ID, extra)})
}

func (s *UserAdminService) Approve(ctx context.Context, admin *model.User, id uuid.UUID) (*model.User, error) {
	return s.change(ctx, admin, id, approve)
}

// ApproveAs approves a registration with the role the admin confirmed or
// chose (PRD R-7, AS-2): Teacher or Student, never Admin. The role and the
// status change in one transaction. A nil role is a plain Approve.
func (s *UserAdminService) ApproveAs(ctx context.Context, admin *model.User, id uuid.UUID, role *model.UserRole) (*model.User, error) {
	if role == nil {
		return s.Approve(ctx, admin, id)
	}
	if *role == model.RoleAdmin {
		return nil, valueErr("Admin accounts can only be created by an Admin.")
	}
	if id == admin.ID {
		return nil, conflictErr("You cannot approve your own account.")
	}
	u, err := s.users.ChangeStatusAndRole(ctx, id, approve.from, approve.to, role, admin.ID)
	var bad *repository.StatusConflictError
	var data *repository.RoleDataError
	switch {
	case errors.Is(err, repository.ErrUserNotFound):
		return nil, valueErr("User not found.")
	case errors.As(err, &bad):
		return nil, conflictErr("Cannot approve a user who is " + bad.Current.APIValue() + ".")
	case errors.As(err, &data):
		return nil, conflictErr(roleDataMessage(data))
	}
	if err == nil {
		s.changed(ctx, approve, u)
	}
	return u, err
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
		// PRD R-3 and AS-3: the refusal names the classes.
		return nil, conflictErr(ownsClassesMessage(owns))
	case errors.As(err, &bad):
		return nil, conflictErr("Cannot " + t.verb + " a user who is " + bad.Current.APIValue() + ".")
	}
	if err == nil {
		s.changed(ctx, t, u)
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

// roleDataMessage is the role lock's refusal (PRD p.4, FIELDS; WP-17):
// the role cannot change while the user has data in a class.
func roleDataMessage(e *repository.RoleDataError) string {
	var what string
	switch e.Kind {
	case repository.RoleDataClasses:
		what = plural(e.N, "class", "classes") + " owned"
	case repository.RoleDataEnrollments:
		what = "enrolled in " + plural(e.N, "class", "classes")
	case repository.RoleDataChats:
		what = "chats in " + plural(e.N, "class", "classes")
	default:
		return "The role cannot change: this user has data in a class."
	}
	return "The role cannot change: this user has data in a class (" + what + ")."
}

// ownsClassesListed is how many class names a suspend refusal spells out
// before "and N more".
const ownsClassesListed = 5

// ownsClassesMessage refuses suspending a teacher who owns classes, naming
// them (AS-3: "the modal lists them").
func ownsClassesMessage(e *repository.OwnsClassesError) string {
	names := e.Names
	more := len(names) - ownsClassesListed
	if more > 0 {
		names = names[:ownsClassesListed]
	}
	list := strings.Join(names, ", ")
	if more > 0 {
		list += " and " + strconv.Itoa(more) + " more"
	}
	msg := "This teacher still owns " + plural(e.N, "class", "classes")
	if list != "" {
		msg += ": " + list
	}
	return msg + ". Reassign them to another teacher first."
}

// EditInput is an admin's edit of an account's details (A-3, D-043 Q-b).
// The role is not part of it: it changes through ChangeRole and its lock.
type EditInput struct {
	FullName string
	Email    string
	IDNumber string
}

// Edit sets an account's name, email and ID number, with the create rules
// (the handler checks the shapes): an email or ID another account has is
// refused under its field. It ends no session; a new email is used at the
// next sign-in. Nothing changed writes nothing.
func (s *UserAdminService) Edit(ctx context.Context, id uuid.UUID, in EditInput) (*model.User, error) {
	u, err := s.users.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if u == nil || u.IsDeleted {
		return nil, valueErr("User not found.")
	}
	if u.FullName == in.FullName && u.Email == in.Email && idNumberOf(u) == in.IDNumber {
		return u, nil
	}
	if err := takenFields(ctx, s.users, in.Email, in.IDNumber, id); err != nil {
		return nil, err
	}
	out, err := s.users.EditAccount(ctx, id, in.FullName, in.Email, in.IDNumber)
	switch {
	case errors.Is(err, repository.ErrUserNotFound):
		return nil, valueErr("User not found.")
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return nil, takenAfterRace(ctx, s.users, in.Email, in.IDNumber, id)
	}
	return out, err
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
	s.Emit(ctx, events.Event{Name: events.PasswordResetByAdmin, Properties: accountProps(ctx, u.ID, nil)})
	return u, password, nil
}
