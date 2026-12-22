package repository

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type UserRepository interface {
	Create(ctx context.Context, u *model.User) error
	Get(ctx context.Context, id uuid.UUID) (*model.User, error)
	// GetByEmail ignores soft-deleted users.
	GetByEmail(ctx context.Context, email string) (*model.User, error)
	// List returns the users matching the filter, newest first; soft-deleted
	// users are never listed.
	List(ctx context.Context, f UserFilter, skip, limit int) ([]model.User, error)
	// CountByRoleAndStatus counts users that are not soft-deleted.
	CountByRoleAndStatus(ctx context.Context) ([]RoleStatusCount, error)
	Update(ctx context.Context, u *model.User, fields map[string]any) error
	// AdminExists reports whether any admin account (in any status) exists.
	AdminExists(ctx context.Context) (bool, error)
	// CreateFirstAdmin creates u only if no admin exists yet; concurrent
	// calls are serialized, so exactly one can succeed.
	CreateFirstAdmin(ctx context.Context, u *model.User) error
	// ChangeStatus moves a user to the status `to`, provided it is now in
	// one of `from`, and records `by` (the admin performing it) and the
	// time as the account's last status change. Taking an admin out of
	// ACTIVE fails with ErrLastAdmin when no other active admin would
	// remain.
	ChangeStatus(ctx context.Context, id uuid.UUID, from []model.UserStatus, to model.UserStatus, by uuid.UUID) (*model.User, error)
	// ChangeRole moves a user to the role `to`, under the same lock
	// ChangeStatus takes, with `by` the admin asking for it. Asking for
	// the role the user already has writes nothing. It fails with
	// ErrSelfRoleChange when an admin is changing their own role,
	// ErrLastAdmin when it would take the last active admin out of the
	// admin role, and *RoleDataError when rows of the old role's data
	// would be left pointing at a user whose new role cannot hold them.
	ChangeRole(ctx context.Context, id uuid.UUID, to model.UserRole, by uuid.UUID) (*model.User, error)
	// ChangeStatusAndRole is ChangeStatus that also sets the role, in the
	// same transaction, with ChangeRole's data guards (an approval with a
	// changed role, PRD R-7). A nil role is plain ChangeStatus.
	ChangeStatusAndRole(ctx context.Context, id uuid.UUID, from []model.UserStatus, to model.UserStatus,
		role *model.UserRole, by uuid.UUID) (*model.User, error)
	// AdminRows returns the admin users table's per-user aggregates for
	// the given users, in a bounded number of queries however many ids
	// are passed. Users with nothing to report are absent from the map.
	AdminRows(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]AdminRowData, error)
	// Taken reports which of the given email addresses and ID numbers
	// already belong to an account, in two queries however many are
	// passed, so a whole user import can be checked at once. Addresses
	// include soft-deleted accounts, which still hold the address in the
	// unique index and would fail an insert; so do ID numbers, unique
	// without case since 00003 (the returned set holds them lower-cased).
	Taken(ctx context.Context, emails, idNumbers []string) (TakenUsers, error)
	// AccountTaken reports whether email and idNumber belong to an account
	// other than except (uuid.Nil for a new account). The ID number is
	// compared without case, as its unique index does (00003); an empty
	// one is never taken. Soft-deleted accounts count: they still hold
	// both values in the unique indexes.
	AccountTaken(ctx context.Context, email, idNumber string, except uuid.UUID) (emailTaken, idTaken bool, err error)
	// EditAccount sets an account's full name, email and ID number (A-3,
	// WP-17). A taken email or ID fails with gorm.ErrDuplicatedKey.
	EditAccount(ctx context.Context, id uuid.UUID, fullName, email, idNumber string) (*model.User, error)
}

// TakenUsers are the email addresses and ID numbers that are already in
// use, as sets.
type TakenUsers struct {
	Emails    map[string]bool
	IDNumbers map[string]bool
}

// AdminRowData are the per-user aggregates the admin users table needs.
type AdminRowData struct {
	ClassCount int
	ClassNames []string
	LastActive *time.Time
}

type UserFilter struct {
	Status *model.UserStatus
	Role   *model.UserRole
	// Query matches the name, email or ID number, case-insensitively.
	Query string
}

type RoleStatusCount struct {
	Role   model.UserRole
	Status model.UserStatus
	N      int64
}

var (
	ErrUserNotFound   = errors.New("user not found")
	ErrSetupComplete  = errors.New("an admin account already exists")
	ErrLastAdmin      = errors.New("the last active admin cannot be deactivated")
	ErrDuplicateEmail = errors.New("email already registered")
	// ErrSelfRoleChange is an admin changing their own role. Changing it
	// away from admin would cost them the admin screens mid-request, and
	// two admins doing it at once could leave none.
	ErrSelfRoleChange = errors.New("an admin cannot change their own role")
)

// RoleDataKind names the rows a refused role change would have orphaned.
type RoleDataKind string

const (
	// RoleDataClasses: classes.owner_id references the user.
	RoleDataClasses RoleDataKind = "classes"
	// RoleDataEnrollments: enrollments.student_id references the user.
	RoleDataEnrollments RoleDataKind = "enrollments"
	// RoleDataChats: the user has chats in N classes (chat_sessions are
	// kept after a student is removed, TS-7).
	RoleDataChats RoleDataKind = "chats"
)

// RoleDataError is ChangeRole refusing to leave N rows of Kind pointing
// at a user whose new role cannot hold them — classes owned by a student,
// say, which no teacher view would ever show again. Nothing is deleted by
// a role change; the damage is a reference that no longer means anything,
// so the remedy (reassign or remove those rows) is the admin's to take,
// and N is reported so they know how much there is.
type RoleDataError struct {
	Kind RoleDataKind
	N    int64
}

func (e *RoleDataError) Error() string {
	return strconv.FormatInt(e.N, 10) + " " + string(e.Kind) + " still reference this user"
}

// OwnsClassesError is ChangeStatus refusing to deactivate a teacher who
// still owns N classes (PRD R-3); Names lists them, oldest first, so the
// refusal can name them (AS-3).
type OwnsClassesError struct {
	N     int64
	Names []string
}

func (e *OwnsClassesError) Error() string {
	return strconv.FormatInt(e.N, 10) + " classes are still owned by this teacher"
}

// StatusConflictError is ChangeStatus refusing a transition from the
// user's current status.
type StatusConflictError struct{ Current model.UserStatus }

func (e *StatusConflictError) Error() string { return "user is " + e.Current.APIValue() }

// adminLock serializes the changes that must not race: creating the first
// admin, and taking an admin out of ACTIVE (so two admins cannot suspend
// each other at the same moment and leave none).
const adminLock = "SELECT pg_advisory_xact_lock(hashtext('ai-learning-platform:admins'))"

type userRepository struct{ db *gorm.DB }

func NewUserRepository(db *gorm.DB) UserRepository { return &userRepository{db: db} }

func (r *userRepository) Create(ctx context.Context, u *model.User) error {
	return r.db.WithContext(ctx).Create(u).Error
}

func (r *userRepository) Get(ctx context.Context, id uuid.UUID) (*model.User, error) {
	return findOne[model.User](r.db.WithContext(ctx).Where("id = ?", id))
}

func (r *userRepository) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	return findOne[model.User](r.db.WithContext(ctx).Where("email = ? AND is_deleted = false", email))
}

func (r *userRepository) List(ctx context.Context, f UserFilter, skip, limit int) ([]model.User, error) {
	q := r.db.WithContext(ctx).Where("is_deleted = false")
	if f.Status != nil {
		q = q.Where("status = ?", *f.Status)
	}
	if f.Role != nil {
		q = q.Where("role = ?", *f.Role)
	}
	if term := strings.TrimSpace(f.Query); term != "" {
		like := "%" + escapeLike(strings.ToLower(term)) + "%"
		q = q.Where(`lower(full_name) LIKE ? ESCAPE '\' OR lower(email) LIKE ? ESCAPE '\' OR lower(coalesce(id_number, '')) LIKE ? ESCAPE '\'`,
			like, like, like)
	}
	var out []model.User
	err := page(q.Order("created_at DESC").Order("id"), skip, limit).Find(&out).Error
	return out, err
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s)
}

func (r *userRepository) CountByRoleAndStatus(ctx context.Context) ([]RoleStatusCount, error) {
	var out []RoleStatusCount
	err := r.db.WithContext(ctx).Model(&model.User{}).Select("role, status, count(*) AS n").
		Where("is_deleted = false").Group("role, status").Scan(&out).Error
	return out, err
}

func (r *userRepository) Update(ctx context.Context, u *model.User, fields map[string]any) error {
	fields["updated_at"] = utils.Now()
	if err := r.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", u.ID).Updates(fields).Error; err != nil {
		return err
	}
	fresh, err := r.Get(ctx, u.ID)
	if err == nil && fresh != nil {
		*u = *fresh
	}
	return err
}

func (r *userRepository) AdminExists(ctx context.Context) (bool, error) {
	return adminExists(r.db.WithContext(ctx))
}

func adminExists(q *gorm.DB) (bool, error) {
	var found bool
	err := q.Raw("SELECT EXISTS (SELECT 1 FROM users WHERE role = ? AND is_deleted = false)", model.RoleAdmin).
		Scan(&found).Error
	return found, err
}

func (r *userRepository) CreateFirstAdmin(ctx context.Context, u *model.User) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(adminLock).Error; err != nil {
			return err
		}
		exists, err := adminExists(tx)
		if err != nil {
			return err
		}
		if exists {
			return ErrSetupComplete
		}
		if err := tx.Create(u).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrDuplicateEmail
			}
			return err
		}
		return nil
	})
}

func (r *userRepository) ChangeStatus(ctx context.Context, id uuid.UUID, from []model.UserStatus, to model.UserStatus, by uuid.UUID) (*model.User, error) {
	return r.ChangeStatusAndRole(ctx, id, from, to, nil, by)
}

// ChangeStatusAndRole is ChangeStatus that may also set the role in the
// same transaction, for an approval that changes the requested role (PRD
// R-7, AS-2): either both land or neither does. The role guards are the
// ones ChangeRole applies (planRoleChange, RoleDataError); a role equal to
// the current one writes no role.
func (r *userRepository) ChangeStatusAndRole(ctx context.Context, id uuid.UUID, from []model.UserStatus,
	to model.UserStatus, role *model.UserRole, by uuid.UUID) (*model.User, error) {
	var out *model.User
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(adminLock).Error; err != nil {
			return err
		}
		u, err := findOne[model.User](tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND is_deleted = false", id))
		if err != nil {
			return err
		}
		if u == nil {
			return ErrUserNotFound
		}
		allowed := false
		for _, s := range from {
			allowed = allowed || u.Status == s
		}
		if !allowed {
			return &StatusConflictError{Current: u.Status}
		}
		if u.Role == model.RoleAdmin && u.Status == model.StatusActive && to != model.StatusActive {
			var others int64
			err := tx.Model(&model.User{}).Where("role = ? AND status = ? AND is_deleted = false AND id <> ?",
				model.RoleAdmin, model.StatusActive, id).Count(&others).Error
			if err != nil {
				return err
			}
			if others == 0 {
				return ErrLastAdmin
			}
		}
		// PRD R-3: a teacher who owns classes is deactivated only after the
		// admin reassigns those classes.
		if u.Role == model.RoleTeacher && to == model.StatusSuspended {
			var names []string
			if err := tx.Model(&model.Class{}).Where("owner_id = ?", id).Order("created_at, id").
				Pluck("name", &names).Error; err != nil {
				return err
			}
			if len(names) > 0 {
				return &OwnsClassesError{N: int64(len(names)), Names: names}
			}
		}
		// The audit fields are written in the same statement as the
		// status, so they can never describe a different transition.
		now := utils.Now()
		fields := map[string]any{
			"status":            to,
			"updated_at":        now,
			"status_changed_by": by,
			"status_changed_at": now,
		}
		if role != nil && *role != u.Role {
			if err := roleDataCheck(tx, id, planRoleChange(u.Role, u.Status, *role)); err != nil {
				return err
			}
			fields["role"] = *role
		}
		if err := tx.Model(&model.User{}).Where("id = ?", id).Updates(fields).Error; err != nil {
			return err
		}
		out, err = findOne[model.User](tx.Where("id = ?", id))
		return err
	})
	return out, err
}

// rolePlan is what a role change has to check before it writes.
type rolePlan struct {
	// noop: the user already has this role, so there is nothing to write
	// and nothing to check.
	noop bool
	// lastAdmin: the user is leaving an active admin seat, so another
	// active admin must remain.
	lastAdmin bool
	// data: the PRD's role lock (p.4, FIELDS): the role "cannot change
	// after the user has data in a class", so no owned class, enrollment
	// or chat may exist (WP-17, D-043).
	data bool
}

// planRoleChange decides which guards a role change needs. Every real
// change is under the role lock, teacher to admin included (D-043): the
// admin reassigns the classes first. The last-admin guard mirrors
// ChangeStatus exactly, including counting only ACTIVE admins: a pending
// or suspended admin holds no seat.
func planRoleChange(cur model.UserRole, status model.UserStatus, to model.UserRole) rolePlan {
	if cur == to {
		return rolePlan{noop: true}
	}
	return rolePlan{
		lastAdmin: cur == model.RoleAdmin && status == model.StatusActive,
		data:      true,
	}
}

// roleDataCheck refuses a role change while the user has data in a
// class: owned classes first, then enrollments, then chats.
func roleDataCheck(tx *gorm.DB, id uuid.UUID, plan rolePlan) error {
	if !plan.data {
		return nil
	}
	d, err := roleData(tx, id)
	if err != nil {
		return err
	}
	if e := d.Block(); e != nil {
		return e
	}
	return nil
}

// roleData counts what holds an account to its role.
func roleData(db *gorm.DB, id uuid.UUID) (RoleData, error) {
	var out RoleData
	if err := db.Model(&model.Class{}).Where("owner_id = ?", id).Count(&out.OwnedClasses).Error; err != nil {
		return out, err
	}
	if err := db.Model(&model.Enrollment{}).Where("student_id = ?", id).Count(&out.Enrollments).Error; err != nil {
		return out, err
	}
	err := db.Raw(`SELECT count(DISTINCT t.class_id) FROM chat_sessions s JOIN tasks t ON t.id = s.task_id
		WHERE s.student_id = ?`, id).Scan(&out.ChatClasses).Error
	return out, err
}

// Block is the role lock's refusal for this data, or nil when there is
// none.
func (d RoleData) Block() *RoleDataError {
	switch {
	case d.OwnedClasses > 0:
		return &RoleDataError{Kind: RoleDataClasses, N: d.OwnedClasses}
	case d.Enrollments > 0:
		return &RoleDataError{Kind: RoleDataEnrollments, N: d.Enrollments}
	case d.ChatClasses > 0:
		return &RoleDataError{Kind: RoleDataChats, N: d.ChatClasses}
	}
	return nil
}

// ChangeRole is a role change done the way ChangeStatus does a status
// change: the whole read-check-write runs in one transaction holding the
// admin advisory lock, with the user's row locked FOR UPDATE. Checking
// outside the transaction would be a time-of-check/time-of-use bug — two
// admins could each see "another admin remains" and demote the other.
//
// The generic Update must never be used for the role column: it is a bare
// UPDATE with no lock and no checks.
func (r *userRepository) ChangeRole(ctx context.Context, id uuid.UUID, to model.UserRole, by uuid.UUID) (*model.User, error) {
	var out *model.User
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(adminLock).Error; err != nil {
			return err
		}
		u, err := findOne[model.User](tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND is_deleted = false", id))
		if err != nil {
			return err
		}
		if u == nil {
			return ErrUserNotFound
		}
		plan := planRoleChange(u.Role, u.Status, to)
		if plan.noop {
			// Already this role: idempotent, and none of the guards
			// apply — whatever data they hold is data this role holds.
			out = u
			return nil
		}
		// Anything past here writes, so a self-change is refused first.
		if id == by {
			return ErrSelfRoleChange
		}
		if plan.lastAdmin {
			var others int64
			err := tx.Model(&model.User{}).Where("role = ? AND status = ? AND is_deleted = false AND id <> ?",
				model.RoleAdmin, model.StatusActive, id).Count(&others).Error
			if err != nil {
				return err
			}
			if others == 0 {
				return ErrLastAdmin
			}
		}
		// The two cross-table counts are inside this transaction so they
		// cannot be invalidated between the check and the write by
		// anything that takes the same lock. A class or enrollment
		// created in the same instant by its own route (which takes no
		// such lock) is still possible; the window is one statement
		// wide, and closing it fully would need a database constraint,
		// which belongs in a migration (src/backend-go/migrations).
		if err := roleDataCheck(tx, id, plan); err != nil {
			return err
		}
		// Only the role: status_changed_by/at describe a status change,
		// which this is not.
		if err := tx.Model(&model.User{}).Where("id = ?", id).
			Updates(map[string]any{"role": to, "updated_at": utils.Now()}).Error; err != nil {
			return err
		}
		out, err = findOne[model.User](tx.Where("id = ?", id))
		return err
	})
	return out, err
}

// AdminRows runs three grouped queries over the whole page of users —
// never one per user, which would turn a page of the admin table into
// hundreds of round trips.
func (r *userRepository) AdminRows(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]AdminRowData, error) {
	out := make(map[uuid.UUID]AdminRowData, len(ids))
	// Postgres rejects "IN ()", and there is nothing to aggregate anyway.
	if len(ids) == 0 {
		return out, nil
	}
	set := func(id uuid.UUID, fn func(*AdminRowData)) {
		d := out[id]
		fn(&d)
		out[id] = d
	}
	db := r.db.WithContext(ctx)

	// The most recent chat activity, which only students produce.
	var activity []struct {
		UserID     uuid.UUID
		LastActive *time.Time
	}
	if err := db.Model(&model.SessionAnalytics{}).
		Select("user_id, max(created_at) AS last_active").
		Where("user_id IN ?", ids).Group("user_id").Scan(&activity).Error; err != nil {
		return nil, err
	}
	for _, a := range activity {
		last := a.LastActive
		set(a.UserID, func(d *AdminRowData) { d.LastActive = last })
	}

	// The classes a teacher owns.
	var taught []struct {
		UserID uuid.UUID
		N      int
	}
	if err := db.Model(&model.Class{}).
		Select("owner_id AS user_id, count(id) AS n").
		Where("owner_id IN ?", ids).
		Group("owner_id").Scan(&taught).Error; err != nil {
		return nil, err
	}
	for _, t := range taught {
		n := t.N
		set(t.UserID, func(d *AdminRowData) { d.ClassCount = n })
	}

	// The classes a student is enrolled in, by name and in name order, so
	// the table reads the same on every request.
	var enrolled []struct {
		UserID uuid.UUID
		Name   string
	}
	if err := db.Model(&model.Enrollment{}).
		Select("enrollments.student_id AS user_id, classes.name AS name").
		Joins("JOIN classes ON classes.id = enrollments.class_id").
		Where("enrollments.student_id IN ?", ids).
		Order("classes.name").Scan(&enrolled).Error; err != nil {
		return nil, err
	}
	for _, e := range enrolled {
		name := e.Name
		set(e.UserID, func(d *AdminRowData) { d.ClassNames = append(d.ClassNames, name) })
	}
	return out, nil
}

// Taken answers a bulk import's "does this already exist?" for a whole
// file at once: two IN queries rather than two per row.
func (r *userRepository) Taken(ctx context.Context, emails, idNumbers []string) (TakenUsers, error) {
	out := TakenUsers{Emails: map[string]bool{}, IDNumbers: map[string]bool{}}
	db := r.db.WithContext(ctx)
	// Postgres rejects "IN ()", and there is nothing to look up anyway.
	if len(emails) > 0 {
		var found []string
		if err := db.Model(&model.User{}).Where("email IN ?", emails).
			Pluck("email", &found).Error; err != nil {
			return out, err
		}
		for _, e := range found {
			out.Emails[e] = true
		}
	}
	if len(idNumbers) > 0 {
		var found []string
		lowered := make([]string, len(idNumbers))
		for i, id := range idNumbers {
			lowered[i] = strings.ToLower(id)
		}
		if err := db.Model(&model.User{}).Where("lower(id_number) IN ?", lowered).
			Pluck("lower(id_number)", &found).Error; err != nil {
			return out, err
		}
		for _, id := range found {
			out.IDNumbers[id] = true
		}
	}
	return out, nil
}

func (r *userRepository) AccountTaken(ctx context.Context, email, idNumber string, except uuid.UUID) (bool, bool, error) {
	db := r.db.WithContext(ctx)
	var emailN, idN int64
	if err := db.Model(&model.User{}).Where("email = ? AND id <> ?", email, except).Count(&emailN).Error; err != nil {
		return false, false, err
	}
	if strings.TrimSpace(idNumber) != "" {
		if err := db.Model(&model.User{}).Where("lower(id_number) = lower(?) AND id <> ?", idNumber, except).
			Count(&idN).Error; err != nil {
			return false, false, err
		}
	}
	return emailN > 0, idN > 0, nil
}

func (r *userRepository) EditAccount(ctx context.Context, id uuid.UUID, fullName, email, idNumber string) (*model.User, error) {
	db := r.db.WithContext(ctx)
	res := db.Model(&model.User{}).Where("id = ? AND is_deleted = false", id).Updates(map[string]any{
		"full_name": fullName, "email": email, "id_number": idNumber, "updated_at": utils.Now(),
	})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrUserNotFound
	}
	return findOne[model.User](db.Where("id = ?", id))
}

type TokenBlacklistRepository interface {
	IsBlacklisted(ctx context.Context, token string) (bool, error)
	Add(ctx context.Context, token string) error
}

type tokenBlacklistRepository struct{ db *gorm.DB }

func NewTokenBlacklistRepository(db *gorm.DB) TokenBlacklistRepository {
	return &tokenBlacklistRepository{db: db}
}

func (r *tokenBlacklistRepository) IsBlacklisted(ctx context.Context, token string) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&model.TokenBlacklist{}).Where("token = ?", token).Limit(1).Count(&n).Error
	return n > 0, err
}

// Add revokes a token. Revoking one twice is not an error.
func (r *tokenBlacklistRepository) Add(ctx context.Context, token string) error {
	now := utils.Now().In(time.UTC)
	entry := model.TokenBlacklist{ID: uuid.New(), Token: token, RevokedAt: &now}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&entry).Error
}
