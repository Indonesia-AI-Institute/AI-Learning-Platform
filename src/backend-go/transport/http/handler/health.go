package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// HealthHandler answers the health routes. storage, when set, is checked
// by /health/ready (D-010: the API cannot serve files without it).
type HealthHandler struct {
	storage func(context.Context) error
}

func NewHealthHandler(storage func(context.Context) error) *HealthHandler {
	return &HealthHandler{storage: storage}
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
	if h.storage != nil {
		ctx, cancel := context.WithTimeout(c.Request().Context(), 5*time.Second)
		defer cancel()
		checks["storage"] = h.storage(ctx) == nil
		if !checks["storage"] {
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
