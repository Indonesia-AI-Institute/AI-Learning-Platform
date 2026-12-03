package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// dummyPasswordHash is checked when the email is unknown, so a login for
// an unknown address takes as long as one with a wrong password.
var dummyPasswordHash = func() string {
	h, err := utils.HashPassword("dummy-password-for-timing-equalization")
	if err != nil {
		panic(err)
	}
	return h
}()

type RegisterInput struct {
	FullName string
	Email    string
	Password string
	Role     model.UserRole
	IDNumber *string
}

type AuthService struct {
	users     repository.UserRepository
	blacklist repository.TokenBlacklistRepository
	jwt       *utils.JWT
}

func NewAuthService(users repository.UserRepository, blacklist repository.TokenBlacklistRepository, jwt *utils.JWT) *AuthService {
	return &AuthService{users: users, blacklist: blacklist, jwt: jwt}
}

// newUser builds an account with a hashed password; the caller sets status
// and must_change_password.
func newUser(in RegisterInput) (*model.User, error) {
	hash, err := utils.HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	now := utils.Now()
	return &model.User{
		ID: uuid.New(), FullName: in.FullName, Email: in.Email, HashedPassword: hash, Role: in.Role,
		IDNumber: in.IDNumber, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// createUser stores u, reporting a taken email address as a ValueError.
func createUser(ctx context.Context, users repository.UserRepository, u *model.User) error {
	existing, err := users.GetByEmail(ctx, u.Email)
	if err != nil {
		return err
	}
	if existing != nil {
		return valueErr("Email already registered")
	}
	if err := users.Create(ctx, u); err != nil {
		// A soft-deleted account (or a concurrent registration) still
		// holds the address in the unique index.
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return valueErr("Email already registered")
		}
		return err
	}
	return nil
}

// Register records a teacher's or student's request for an account. It
// starts PENDING and cannot sign in until an admin approves it, so no
// token is issued.
func (s *AuthService) Register(ctx context.Context, in RegisterInput) (*model.User, error) {
	u, err := newUser(in)
	if err != nil {
		return nil, err
	}
	u.Status = model.StatusPending
	if err := createUser(ctx, s.users, u); err != nil {
		return nil, err
	}
	return u, nil
}

// Login checks the password first and only then the account status, so
// the status of an account is told only to someone who knows its password.
func (s *AuthService) Login(ctx context.Context, email, password string) (string, *model.User, error) {
	u, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		return "", nil, err
	}
	if u == nil {
		utils.CheckPassword(password, dummyPasswordHash)
		return "", nil, valueErr("Invalid email or password")
	}
	if u.IsDeleted {
		return "", nil, valueErr("User account is inactive")
	}
	if !utils.CheckPassword(password, u.HashedPassword) {
		return "", nil, valueErr("Invalid email or password")
	}
	if u.Status != model.StatusActive {
		return "", nil, &AccountStatusError{Status: u.Status}
	}
	token, err := s.jwt.CreateAccessToken(u.ID.String(), u.Role.APIValue())
	return token, u, err
}

// ChangePassword replaces the user's password after checking the current
// one, and clears the must-change flag an admin's create or reset set.
func (s *AuthService) ChangePassword(ctx context.Context, u *model.User, current, next string) error {
	if !utils.CheckPassword(current, u.HashedPassword) {
		return valueErr("Current password is incorrect.")
	}
	if current == next {
		return valueErr("New password must be different from the current password.")
	}
	hash, err := utils.HashPassword(next)
	if err != nil {
		return err
	}
	return s.users.Update(ctx, u, map[string]any{"hashed_password": hash, "must_change_password": false})
}

func (s *AuthService) Logout(ctx context.Context, token string) error {
	return s.blacklist.Add(ctx, token)
}

// Authenticate resolves a token to its user the way the Python
// get_current_user dependency does, returning its 401 detail on failure.
func (s *AuthService) Authenticate(ctx context.Context, token string) (*model.User, string, error) {
	if token == "" {
		return nil, "Not authenticated", nil
	}
	revoked, err := s.blacklist.IsBlacklisted(ctx, token)
	if err != nil {
		return nil, "", err
	}
	if revoked {
		return nil, "Token has been revoked", nil
	}
	claims, err := s.jwt.DecodeAccessToken(token)
	if err != nil {
		return nil, "Invalid or expired token", nil
	}
	if claims.Subject == "" {
		return nil, "Invalid token payload", nil
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil {
		return nil, "User not found or inactive", nil
	}
	u, err := s.users.Get(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if u == nil || u.IsDeleted {
		return nil, "User not found or inactive", nil
	}
	return u, "", nil
}
