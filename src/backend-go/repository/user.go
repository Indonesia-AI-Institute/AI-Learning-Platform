package repository

import (
	"context"
	"errors"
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
	// one of `from`. Taking an admin out of ACTIVE fails with ErrLastAdmin
	// when no other active admin would remain.
	ChangeStatus(ctx context.Context, id uuid.UUID, from []model.UserStatus, to model.UserStatus) (*model.User, error)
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
)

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

func (r *userRepository) ChangeStatus(ctx context.Context, id uuid.UUID, from []model.UserStatus, to model.UserStatus) (*model.User, error) {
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
		if err := tx.Model(&model.User{}).Where("id = ?", id).
			Updates(map[string]any{"status": to, "updated_at": utils.Now()}).Error; err != nil {
			return err
		}
		out, err = findOne[model.User](tx.Where("id = ?", id))
		return err
	})
	return out, err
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
