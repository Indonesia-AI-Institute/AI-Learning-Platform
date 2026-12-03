package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type HealthHandler struct{}

func NewHealthHandler() *HealthHandler { return &HealthHandler{} }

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
	return c.JSON(http.StatusOK, struct {
		Status    string          `json:"status"`
		Checks    map[string]bool `json:"checks"`
		Timestamp utils.IsoTime   `json:"timestamp"`
	}{"ready", map[string]bool{"api": true}, now()})
}

func (h *HealthHandler) Live(c echo.Context) error {
	return c.JSON(http.StatusOK, struct {
		Status    string        `json:"status"`
		Timestamp utils.IsoTime `json:"timestamp"`
	}{"alive", now()})
}
