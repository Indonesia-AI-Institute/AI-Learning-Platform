package handler

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// cookieMaxAge is 24 hours, though the token inside expires after 60
// minutes, as in the Python backend.
const cookieMaxAge = 60 * 60 * 24

type AuthHandler struct {
	svc          *service.AuthService
	secure       bool
	cookieDomain string
}

func NewAuthHandler(svc *service.AuthService, cfg *utils.Config) *AuthHandler {
	return &AuthHandler{svc: svc, secure: cfg.IsProduction(), cookieDomain: cfg.CookieDomain}
}

func (h *AuthHandler) cookie(value string, maxAge int) *http.Cookie {
	ck := &http.Cookie{
		Name: middleware.CookieName, Value: value, Path: "/", Domain: h.cookieDomain, MaxAge: maxAge,
		HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode,
	}
	if maxAge < 0 {
		ck.Expires = time.Now() // Starlette's delete_cookie sends expires=now
	}
	return ck
}

// Register records an account request. It is PENDING until an admin
// approves it, so unlike the Python backend no token or cookie is issued:
// the answer is the pending account.
func (h *AuthHandler) Register(c echo.Context) error {
	var errs utils.Errors
	in := parseRegister(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	u, err := h.svc.Register(c.Request().Context(), in)
	if err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	return c.JSON(http.StatusCreated, model.NewUserResponse(u))
}

func (h *AuthHandler) Login(c echo.Context) error {
	var errs utils.Errors
	email, password := parseLogin(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	token, u, err := h.svc.Login(c.Request().Context(), email, password)
	if err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	c.SetCookie(h.cookie(token, cookieMaxAge))
	return c.JSON(http.StatusOK, model.TokenResponse{
		AccessToken: token, TokenType: "bearer", Role: u.Role.APIValue(), MustChangePassword: u.MustChangePassword,
	})
}

// ChangePassword sets the caller's own password. It is the one route
// (besides /auth/me) open to a user who must change their password.
func (h *AuthHandler) ChangePassword(c echo.Context) error {
	var errs utils.Errors
	current, next := parseChangePassword(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	u := middleware.CurrentUser(c)
	if err := h.svc.ChangePassword(c.Request().Context(), u, current, next); err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	return c.JSON(http.StatusOK, model.NewUserResponse(u))
}

// Logout revokes the caller's token and clears the cookie. The Python
// backend revoked only a Bearer token, leaving the cookie's token (what the
// web app uses) valid until it expired; both are revoked here.
func (h *AuthHandler) Logout(c echo.Context) error {
	r := c.Request()
	tokens := []string{middleware.BearerToken(r)}
	if ck, err := r.Cookie(middleware.CookieName); err == nil && ck.Value != tokens[0] {
		tokens = append(tokens, ck.Value)
	}
	for _, t := range tokens {
		if t == "" {
			continue
		}
		if err := h.svc.Logout(r.Context(), t); err != nil {
			log.Error().Err(err).Msg("auth.logout_failed")
			return utils.NewHTTPError(http.StatusBadRequest, "Logout failed")
		}
	}
	c.SetCookie(h.cookie("", -1))
	return c.JSON(http.StatusOK, struct {
		Message string `json:"message"`
	}{"Logged out successfully"})
}

func (h *AuthHandler) Me(c echo.Context) error {
	return c.JSON(http.StatusOK, model.MeResponse{
		UserResponse:         model.NewUserResponse(middleware.CurrentUser(c)),
		LiteracyTestRequired: middleware.LiteracyGated(c),
	})
}
