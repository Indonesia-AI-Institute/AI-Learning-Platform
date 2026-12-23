package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// SetupService runs first-run setup: while no admin account exists, anyone
// holding the setup code may create the first one. The code proves the
// caller controls the server: it is SETUP_CODE from the environment, or
// one generated at startup and written to the server log. Once an admin
// exists, setup is closed for good (later admins are created by an admin).
type SetupService struct {
	users     repository.UserRepository
	code      string
	generated bool
}

// NewSetupService uses configured as the code, or generates one when it is
// empty.
func NewSetupService(users repository.UserRepository, configured string) (*SetupService, error) {
	s := &SetupService{users: users, code: configured}
	if utils.NormalizeSetupCode(configured) == "" {
		code, err := utils.NewSetupCode()
		if err != nil {
			return nil, err
		}
		s.code, s.generated = code, true
	}
	return s, nil
}

// GeneratedCode is the code to log at startup, if it was not configured.
func (s *SetupService) GeneratedCode() (string, bool) { return s.code, s.generated }

func (s *SetupService) Required(ctx context.Context) (bool, error) {
	exists, err := s.users.AdminExists(ctx)
	return !exists, err
}

// Verify checks a setup code before the admin form is shown.
func (s *SetupService) Verify(ctx context.Context, code string) error {
	required, err := s.Required(ctx)
	if err != nil {
		return err
	}
	if !required {
		return conflictErr("Setup is already complete.")
	}
	if !utils.SetupCodesMatch(s.code, code) {
		return permissionErr("Invalid setup code.")
	}
	return nil
}

// CreateAdmin creates the first admin: active, with the password they chose.
func (s *SetupService) CreateAdmin(ctx context.Context, code string, in RegisterInput) (*model.User, error) {
	if err := s.Verify(ctx, code); err != nil {
		return nil, err
	}
	in.Role = model.RoleAdmin
	u, err := newUser(in)
	if err != nil {
		return nil, err
	}
	u.Status = model.StatusActive
	if err := takenFields(ctx, s.users, u.Email, idNumberOf(u), uuid.Nil); err != nil {
		return nil, err
	}
	switch err := s.users.CreateFirstAdmin(ctx, u); {
	case errors.Is(err, repository.ErrSetupComplete):
		return nil, conflictErr("Setup is already complete.")
	case errors.Is(err, repository.ErrDuplicateEmail):
		return nil, takenAfterRace(ctx, s.users, u.Email, idNumberOf(u), uuid.Nil)
	case err != nil:
		return nil, err
	}
	return u, nil
}
