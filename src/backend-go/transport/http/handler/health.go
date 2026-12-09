package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// ReadyCheck is one dependency /health/ready checks, such as "storage"
// (D-010: the API cannot serve files without it) or "redis" (D-016 Q-5:
// the API serves without it, but is not ready).
type ReadyCheck struct {
	Name  string
	Check func(context.Context) error
}

// HealthHandler answers the health routes. The worker and the scheduler
// serve its Live and Ready too, with their own checks.
type HealthHandler struct {
	checks []ReadyCheck
}

func NewHealthHandler(checks ...ReadyCheck) *HealthHandler {
	return &HealthHandler{checks: checks}
}

// Root is GET /. "docs" is null because this backend serves no API docs
// (the Python one serves /docs outside production).
func (h *HealthHandler) Root(c echo.Context) error {
	return c.JSON(http.StatusOK, struct {
		Service string  `json:"service"`
		Status  string  `json:"status"`
		Docs    *string `json:"docs"`
	}{"AI Learning Platform Backend", "running", nil})
}

func now() utils.IsoTime { return utils.IsoTime{Time: utils.Now()} }

func (h *HealthHandler) Health(c echo.Context) error {
	return c.JSON(http.StatusOK, struct {
		Status    string        `json:"status"`
		Service   string        `json:"service"`
		Timestamp utils.IsoTime `json:"timestamp"`
	}{"ok", "chatbot-backend", now()})
}

func (h *HealthHandler) Ready(c echo.Context) error {
	checks := map[string]bool{"api": true}
	status, code := "ready", http.StatusOK
	ctx, cancel := context.WithTimeout(c.Request().Context(), 5*time.Second)
	defer cancel()
	for _, rc := range h.checks {
		checks[rc.Name] = rc.Check(ctx) == nil
		if !checks[rc.Name] {
			status, code = "not_ready", http.StatusServiceUnavailable
		}
	}
	return c.JSON(code, struct {
		Status    string          `json:"status"`
		Checks    map[string]bool `json:"checks"`
		Timestamp utils.IsoTime   `json:"timestamp"`
	}{status, checks, now()})
}

func (h *HealthHandler) Live(c echo.Context) error {
	return c.JSON(http.StatusOK, struct {
		Status    string        `json:"status"`
		Timestamp utils.IsoTime `json:"timestamp"`
	}{"alive", now()})
}
