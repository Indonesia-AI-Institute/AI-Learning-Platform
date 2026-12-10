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

// SETUP_CODE is a toggle: set, it is the code (and never logged); unset,
// a code is generated for the startup log. Once any admin exists, setup is
// closed even with the right code.
func TestSetupVerify(t *testing.T) {
	cases := []struct {
		name          string
		configured    string
		adminExists   bool
		guess         func(generated string) string
		wantGenerated bool
		check         func(err error) bool
	}{
		{"configured code, any case and spacing", "my-fixed-code", false, func(string) string { return "MY FIXED CODE" }, false,
			func(err error) bool { return err == nil }},
		{"configured code, wrong guess", "my-fixed-code", false, func(string) string { return "other" }, false,
			func(err error) bool { _, ok := IsPermissionError(err); return ok }},
		{"generated code", "  ", false, func(g string) string { return g }, true,
			func(err error) bool { return err == nil }},
		{"generated code, empty guess", "  ", false, func(string) string { return "" }, true,
			func(err error) bool { return err != nil }},
		{"closed once an admin exists", "code", true, func(string) string { return "code" }, false,
			func(err error) bool { _, ok := err.(*ConflictError); return ok }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, err := NewSetupService(adminUsers{exists: c.adminExists}, c.configured)
			if err != nil {
				t.Fatal(err)
			}
			code, generated := s.GeneratedCode()
			if generated != c.wantGenerated || (generated && code == "") {
				t.Fatalf("generated %v %q", generated, code)
			}
			if err := s.Verify(context.Background(), c.guess(code)); !c.check(err) {
				t.Fatalf("Verify: %v", err)
			}
			if required, _ := s.Required(context.Background()); required == c.adminExists {
				t.Fatalf("required = %v with admin present = %v", required, c.adminExists)
			}
		})
	}
}
