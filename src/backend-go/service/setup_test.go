package service

import (
	"context"
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// adminUsers answers only AdminExists; any other call panics.
type adminUsers struct {
	repository.UserRepository
	exists bool
}

func (u adminUsers) AdminExists(context.Context) (bool, error) { return u.exists, nil }

// SETUP_CODE is a toggle: set, it is the code (and never logged); unset, a
// code is generated for the startup log.
func TestSetupCodeConfiguredOrGenerated(t *testing.T) {
	ctx := context.Background()

	configured, err := NewSetupService(adminUsers{}, "my-fixed-code")
	if err != nil {
		t.Fatal(err)
	}
	if _, generated := configured.GeneratedCode(); generated {
		t.Error("a configured SETUP_CODE must not be reported as generated")
	}
	if err := configured.Verify(ctx, "MY FIXED CODE"); err != nil {
		t.Errorf("configured code rejected: %v", err)
	}
	if _, isPerm := IsPermissionError(configured.Verify(ctx, "other")); !isPerm {
		t.Error("a wrong code must be a PermissionError")
	}

	generated, err := NewSetupService(adminUsers{}, "  ")
	if err != nil {
		t.Fatal(err)
	}
	code, isGenerated := generated.GeneratedCode()
	if !isGenerated || code == "" {
		t.Fatalf("no code generated for an empty SETUP_CODE: %q %v", code, isGenerated)
	}
	if err := generated.Verify(ctx, code); err != nil {
		t.Errorf("generated code rejected: %v", err)
	}
	if err := generated.Verify(ctx, ""); err == nil {
		t.Error("an empty code was accepted")
	}
}

// Once any admin exists, setup is closed even with the right code.
func TestSetupClosedOnceAnAdminExists(t *testing.T) {
	s, err := NewSetupService(adminUsers{exists: true}, "code")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Verify(context.Background(), "code").(*ConflictError); !ok {
		t.Fatal("setup must answer a conflict once an admin exists")
	}
	if required, _ := s.Required(context.Background()); required {
		t.Fatal("setup reported as required with an admin present")
	}
}
