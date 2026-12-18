// Package middleware holds the request pipeline shared by all routes:
// body decoding, authentication, CORS and trailing-slash redirects, each
// matching the Python backend's FastAPI/Starlette behaviour.
package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// Access is what a route requires of the caller. The role checks differ
// only in their 403 message, which mirrors the Python dependency used.
type Access int

const (
	// Authenticated is the default for any route: get_current_user.
	Authenticated Access = iota
	// Public routes run without a user.
	Public
	// Teacher and Student are require_teacher / require_student.
	Teacher
	Student
	// TeacherGuard and StudentGuard are RoleGuard([...]).
	TeacherGuard
	StudentGuard
	// Admin is for account management; it has no Python counterpart.
	Admin
)

// Teacher routes also admit admins, who manage every teacher's
// classes and tasks (the services widen the ownership checks to match).

const (
	CookieName = "access_token"
	userKey    = "user"
)

type Auth struct {
	svc  *service.AuthService
	gate LiteracyGate
}

func NewAuth(svc *service.AuthService) *Auth { return &Auth{svc: svc} }

// LiteracyGate decides whether a user may use only the literacy test
// (PRD G-1..G-3). service.LiteracyTestService is the real one.
type LiteracyGate interface {
	Gated(ctx context.Context, u *model.User) (bool, error)
}

// WithLiteracyGate holds gated students at the literacy test (G-2). Without
// it no one is gated.
func (a *Auth) WithLiteracyGate(g LiteracyGate) *Auth {
	a.gate = g
	return a
}

// Require resolves the caller (cookie first, then a Bearer token) and
// enforces the route's access rule.
//
// A valid token is not enough: the account must still be ACTIVE (an admin
// may have suspended it since the token was issued), and a user who must
// change their password may only use the routes marked passwordChange.
// Both answer 403 with a coded detail the web app turns into the matching
// page.
//
// A student held at the literacy test may only use the routes marked
// literacyTest, after the password check (S-1: password first, then the
// test). Whether they are held is read on every request (G-3) and kept on
// the context for /auth/me.
func (a *Auth) Require(level Access, passwordChange, literacyTest bool) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if level == Public {
				return next(c)
			}
			user, claims, detail, err := a.svc.Authenticate(c.Request().Context(), TokenFromRequest(c.Request()))
			if err != nil {
				return err
			}
			if user == nil {
				return utils.NewHTTPError(http.StatusUnauthorized, detail)
			}
			gated, err := a.admit(c.Request().Context(), user, level, passwordChange, literacyTest)
			if err != nil {
				return err
			}
			c.Set(gatedKey, gated)
			c.Set(userKey, user)
			// Analytics events made by this request name its user and
			// sign-in (WP-11).
			r := c.Request()
			c.SetRequest(r.WithContext(events.WithActor(r.Context(), events.Actor{
				UserID: user.ID, Role: user.Role.APIValue(), SessionID: claims.Sid(),
			})))
			return next(c)
		}
	}
}

// admit applies the account checks to a signed-in user, in order: an
// active account, a set password, the literacy test (S-1), then the role.
// It reports whether the user is held at the literacy test.
func (a *Auth) admit(ctx context.Context, user *model.User, level Access, passwordChange, literacyTest bool) (bool, error) {
	if user.Status != model.StatusActive {
		e := &service.AccountStatusError{Status: user.Status}
		return false, accountError(e.Code(), e.Message())
	}
	if user.MustChangePassword && !passwordChange {
		return false, accountError(PasswordChangeRequired, "You must set a new password before you continue.")
	}
	gated, err := a.gated(ctx, user)
	if err != nil {
		return false, err
	}
	if gated && !literacyTest {
		return true, accountError(LiteracyTestRequired, service.MsgLiteracyRequired)
	}
	if msg := roleError(level, user.Role); msg != "" {
		return gated, utils.NewHTTPError(http.StatusForbidden, msg)
	}
	return gated, nil
}

// PasswordChangeRequired is the 403 code for a user who must set a new
// password first.
const PasswordChangeRequired = "password_change_required"

// LiteracyTestRequired is the 403 code for a student who must take the
// literacy test first (G-2).
const LiteracyTestRequired = "literacy_test_required"

const gatedKey = "literacy_gated"

func (a *Auth) gated(ctx context.Context, u *model.User) (bool, error) {
	if a.gate == nil {
		return false, nil
	}
	return a.gate.Gated(ctx, u)
}

// LiteracyGated is whether the caller is held at the literacy test.
func LiteracyGated(c echo.Context) bool {
	g, _ := c.Get(gatedKey).(bool)
	return g
}

func accountError(code, message string) error {
	return utils.NewHTTPError(http.StatusForbidden, model.AccountDetail{Code: code, Message: message})
}

func roleError(level Access, role model.UserRole) string {
	const guard = "You do not have permission to access this resource."
	teacherOrAdmin := role == model.RoleTeacher || role == model.RoleAdmin
	switch {
	case level == Teacher && !teacherOrAdmin:
		return "Requires teacher role"
	case level == Student && role != model.RoleStudent:
		return "Requires student role"
	case level == TeacherGuard && !teacherOrAdmin, level == StudentGuard && role != model.RoleStudent:
		return guard
	case level == Admin && role != model.RoleAdmin:
		return "Requires admin role"
	}
	return ""
}

// CurrentUser is the authenticated caller; nil on public routes.
func CurrentUser(c echo.Context) *model.User {
	u, _ := c.Get(userKey).(*model.User)
	return u
}

// TokenFromRequest prefers the httpOnly cookie the web app uses, then an
// Authorization: Bearer header (API clients, Swagger).
func TokenFromRequest(r *http.Request) string {
	if ck, err := r.Cookie(CookieName); err == nil && ck.Value != "" {
		return ck.Value
	}
	return BearerToken(r)
}

// BearerToken parses the header the way FastAPI's HTTPBearer does.
func BearerToken(r *http.Request) string {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || scheme == "" || token == "" || !strings.EqualFold(scheme, "bearer") {
		return ""
	}
	return token
}
