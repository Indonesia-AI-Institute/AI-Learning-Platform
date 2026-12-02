// Package middleware holds the request pipeline shared by all routes:
// body decoding, authentication, CORS and trailing-slash redirects, each
// matching the Python backend's FastAPI/Starlette behaviour.
package middleware

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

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

// Teacher routes also admit admins, who manage every teacher's courses,
// classes and tasks (the services widen the ownership checks to match).

const (
	CookieName = "access_token"
	userKey    = "user"
)

type Auth struct{ svc *service.AuthService }

func NewAuth(svc *service.AuthService) *Auth { return &Auth{svc: svc} }

// Require resolves the caller (cookie first, then a Bearer token) and
// enforces the route's access rule.
//
// A valid token is not enough: the account must still be ACTIVE (an admin
// may have suspended it since the token was issued), and a user who must
// change their password may only use the routes marked passwordChange.
// Both answer 403 with a coded detail the web app turns into the matching
// page.
func (a *Auth) Require(level Access, passwordChange bool) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if level == Public {
				return next(c)
			}
			user, detail, err := a.svc.Authenticate(c.Request().Context(), TokenFromRequest(c.Request()))
			if err != nil {
				return err
			}
			if user == nil {
				return utils.NewHTTPError(http.StatusUnauthorized, detail)
			}
			if user.Status != model.StatusActive {
				e := &service.AccountStatusError{Status: user.Status}
				return accountError(e.Code(), e.Message())
			}
			if user.MustChangePassword && !passwordChange {
				return accountError(PasswordChangeRequired, "You must set a new password before you continue.")
			}
			if msg := roleError(level, user.Role); msg != "" {
				return utils.NewHTTPError(http.StatusForbidden, msg)
			}
			c.Set(userKey, user)
			return next(c)
		}
	}
}

// PasswordChangeRequired is the 403 code for a user who must set a new
// password first.
const PasswordChangeRequired = "password_change_required"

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
