package middleware

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// gateFunc is a LiteracyGate from a function: the real one is
// service.LiteracyTestService, tested on its own.
type gateFunc func(*model.User) (bool, error)

func (g gateFunc) Gated(_ context.Context, u *model.User) (bool, error) { return g(u) }

// outcome is what admit answered: "" to pass, else the status and the
// detail's code (or its text).
func outcome(err error) (int, string) {
	if err == nil {
		return 0, ""
	}
	var ve *utils.ValidationError
	if errors.As(err, &ve) {
		return http.StatusUnprocessableEntity, ve.Error()
	}
	var he *utils.HTTPError
	if !errors.As(err, &he) {
		return -1, err.Error()
	}
	if d, ok := he.Detail.(model.AccountDetail); ok {
		return he.Status, d.Code
	}
	return he.Status, he.Error()
}

// TestLiteracyGate: PRD G-2 (the API holds a student who has not submitted
// on every request, except the test itself), S-1 (password first) and the
// order of the account checks.
func TestLiteracyGate(t *testing.T) {
	student := func() *model.User {
		return &model.User{Role: model.RoleStudent, Status: model.StatusActive}
	}
	held := gateFunc(func(u *model.User) (bool, error) { return u.Role == model.RoleStudent, nil })
	open := gateFunc(func(*model.User) (bool, error) { return false, nil })
	broken := gateFunc(func(*model.User) (bool, error) { return false, errors.New("db down") })

	cases := []struct {
		name           string
		user           func() *model.User
		gate           LiteracyGate
		level          Access
		passwordChange bool
		literacyTest   bool
		status         int
		detail         string
		gated          bool
	}{
		{"held student, ordinary route", student, held, Authenticated, false, false, 403, LiteracyTestRequired, true},
		{"held student, student route", student, held, Student, false, false, 403, LiteracyTestRequired, true},
		{"held student, teacher route is the gate too", student, held, Teacher, false, false, 403, LiteracyTestRequired, true},
		{"held student, the test route", student, held, Student, false, true, 0, "", true},
		{"held student, /auth/me", student, held, Authenticated, true, true, 0, "", true},
		{"student who submitted", student, open, Student, false, false, 0, "", false},
		{"no gate wired", student, nil, Student, false, false, 0, "", false},
		{"teacher is never held", func() *model.User {
			return &model.User{Role: model.RoleTeacher, Status: model.StatusActive}
		}, held, Teacher, false, false, 0, "", false},
		{"admin is never held", func() *model.User {
			return &model.User{Role: model.RoleAdmin, Status: model.StatusActive}
		}, held, Admin, false, false, 0, "", false},
		{"password comes before the test (S-1)", func() *model.User {
			u := student()
			u.MustChangePassword = true
			return u
		}, held, Student, false, true, 403, PasswordChangeRequired, false},
		{"suspended comes first", func() *model.User {
			u := student()
			u.Status = model.StatusSuspended
			return u
		}, held, Student, true, true, 403, "account_suspended", false},
		{"role still checked after the gate", student, open, Admin, false, false, 403, "Requires admin role", false},
		{"gate failure is an error", student, broken, Student, false, false, -1, "db down", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := NewAuth(nil)
			if c.gate != nil {
				a.WithLiteracyGate(c.gate)
			}
			gated, err := a.admit(context.Background(), c.user(), c.level, c.passwordChange, c.literacyTest)
			status, detail := outcome(err)
			if status != c.status || detail != c.detail {
				t.Fatalf("got %d %q, want %d %q", status, detail, c.status, c.detail)
			}
			if err == nil && gated != c.gated {
				t.Fatalf("gated = %v, want %v", gated, c.gated)
			}
		})
	}
}
