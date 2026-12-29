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

// dummyPasswordHash is checked when the email is unknown, so a login for
// an unknown address takes as long as one with a wrong password.
// Hashing fails only without a random source, where no password can be set
// either; the empty hash then matches nothing.
var dummyPasswordHash, _ = utils.HashPassword("dummy-password-for-timing-equalization")

type RegisterInput struct {
	FullName string
	Email    string
	Password string
	Role     model.UserRole
	IDNumber *string
}

type AuthService struct {
	events.Hook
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

// createUser stores u, reporting a taken email address or ID number as
// FieldErrors with the PRD's words (AS-1).
func createUser(ctx context.Context, users repository.UserRepository, u *model.User) error {
	if err := takenFields(ctx, users, u.Email, idNumberOf(u), uuid.Nil); err != nil {
		return err
	}
	if err := users.Create(ctx, u); err != nil {
		// A concurrent request took one of them between the check and
		// the insert: the unique index refused it, so ask again which.
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return takenAfterRace(ctx, users, u.Email, idNumberOf(u), uuid.Nil)
		}
		return err
	}
	return nil
}

func idNumberOf(u *model.User) string {
	if u.IDNumber == nil {
		return ""
	}
	return *u.IDNumber
}

// takenFields is FieldErrors for the email and ID number another account
// than except already has, or nil.
func takenFields(ctx context.Context, users repository.UserRepository, email, idNumber string, except uuid.UUID) error {
	emailTaken, idTaken, err := users.AccountTaken(ctx, email, idNumber, except)
	if err != nil {
		return err
	}
	var out FieldErrors
	if emailTaken {
		out = append(out, FieldError{Field: "email", Msg: MsgTaken})
	}
	if idTaken {
		out = append(out, FieldError{Field: "id_number", Msg: MsgTaken})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// takenAfterRace explains a unique-index refusal: the fields now taken,
// or the email when the other write has gone again.
func takenAfterRace(ctx context.Context, users repository.UserRepository, email, idNumber string, except uuid.UUID) error {
	if err := takenFields(ctx, users, email, idNumber, except); err != nil {
		return err
	}
	return FieldErrors{{Field: "email", Msg: MsgTaken}}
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
	s.Emit(ctx, events.Event{Name: events.RegistrationSubmitted, UserID: events.ID(u.ID), Role: u.Role.APIValue(),
		Properties: events.Props{"requested_role": u.Role.APIValue()}})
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
		s.Emit(ctx, events.Event{Name: events.UserLoginFailed, Anonymous: true,
			Properties: events.Props{"reason": events.LoginUnknownEmail}})
		return "", nil, valueErr("Invalid email or password")
	}
	if u.IsDeleted {
		// A removed account is as closed as a suspended one; the PRD's
		// reasons have no separate code for it.
		s.loginFailed(ctx, u, events.LoginDeactivated)
		return "", nil, valueErr("User account is inactive")
	}
	if !utils.CheckPassword(password, u.HashedPassword) {
		s.loginFailed(ctx, u, events.LoginWrongPassword)
		return "", nil, valueErr("Invalid email or password")
	}
	if u.Status != model.StatusActive {
		s.loginFailed(ctx, u, loginStatusReason[u.Status])
		return "", nil, &AccountStatusError{Status: u.Status}
	}
	token, sid := s.jwt.CreateAccessToken(u.ID.String(), u.Role.APIValue())
	s.Emit(ctx, events.Event{Name: events.UserLoggedIn, UserID: events.ID(u.ID), Role: u.Role.APIValue(),
		SessionID: &sid, Properties: events.Props{"role": u.Role.APIValue()}})
	return token, u, nil
}

// loginStatusReason is user_login_failed.reason for an account that is
// not active. The PRD calls SUSPENDED "deactivated" (D-038).
var loginStatusReason = map[model.UserStatus]string{
	model.StatusPending:   events.LoginPending,
	model.StatusRejected:  events.LoginRejected,
	model.StatusSuspended: events.LoginDeactivated,
}

func (s *AuthService) loginFailed(ctx context.Context, u *model.User, reason string) {
	s.Emit(ctx, events.Event{Name: events.UserLoginFailed, UserID: events.ID(u.ID), Role: u.Role.APIValue(),
		Properties: events.Props{"reason": reason}})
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
	forced := u.MustChangePassword
	if err := s.users.Update(ctx, u, map[string]any{"hashed_password": hash, "must_change_password": false}); err != nil {
		return err
	}
	s.Emit(ctx, events.Event{Name: events.PasswordChanged, Properties: events.Props{"forced": forced}})
	return nil
}

// Logout revokes token. user_logged_out is recorded for a token that
// still decodes, with the minutes since it was issued.
func (s *AuthService) Logout(ctx context.Context, token string) error {
	if err := s.blacklist.Add(ctx, token); err != nil {
		return err
	}
	claims, err := s.jwt.DecodeAccessToken(token)
	if err != nil || claims.IssuedAt == nil {
		return nil
	}
	e := events.Event{Name: events.UserLoggedOut, Role: claims.Role, SessionID: claims.Sid(),
		Properties: events.Props{"session_minutes": events.Minutes(time.Since(claims.IssuedAt.Time).Seconds())}}
	if id, err := uuid.Parse(claims.Subject); err == nil {
		e.UserID = &id
	}
	s.Emit(ctx, e)
	return nil
}

// Authenticate resolves a token to its user the way the Python
// get_current_user dependency does, returning its 401 detail on failure.
//
// It also returns the token's claims, for the analytics actor (sid).
func (s *AuthService) Authenticate(ctx context.Context, token string) (*model.User, *utils.AccessClaims, string, error) {
	if token == "" {
		return nil, nil, "Not authenticated", nil
	}
	revoked, err := s.blacklist.IsBlacklisted(ctx, token)
	if err != nil {
		return nil, nil, "", err
	}
	if revoked {
		return nil, nil, "Token has been revoked", nil
	}
	claims, err := s.jwt.DecodeAccessToken(token)
	if err != nil {
		return nil, nil, "Invalid or expired token", nil
	}
	if claims.Subject == "" {
		return nil, nil, "Invalid token payload", nil
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil {
		return nil, nil, "User not found or inactive", nil
	}
	u, err := s.users.Get(ctx, id)
	if err != nil {
		return nil, nil, "", err
	}
	if u == nil || u.IsDeleted {
		return nil, nil, "User not found or inactive", nil
	}
	return u, claims, "", nil
}
