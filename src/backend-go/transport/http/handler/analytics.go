package handler

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type AnalyticsHandler struct {
	analytics *service.AnalyticsService
	sessions  *service.SessionService
}

func NewAnalyticsHandler(analytics *service.AnalyticsService, sessions *service.SessionService) *AnalyticsHandler {
	return &AnalyticsHandler{analytics: analytics, sessions: sessions}
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func (h *AnalyticsHandler) Me(c echo.Context) error {
	r, err := h.analytics.ForUser(c.Request().Context(), middleware.CurrentUser(c).ID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, r)
}

func (h *AnalyticsHandler) MyClassifications(c echo.Context) error {
	st, err := h.analytics.MyClassifications(c.Request().Context(), middleware.CurrentUser(c).ID)
	if err != nil {
		return err
	}
	if st == nil {
		return c.JSON(http.StatusOK, struct {
			Message string `json:"message"`
			Data    any    `json:"data"`
		}{"No classification data yet.", nil})
	}
	return c.JSON(http.StatusOK, struct {
		Data *model.ClassificationStats `json:"data"`
	}{st})
}

// scoped answers a teacher's (or an admin's) per-resource analytics as
// {"<key>": "<id>", "<listKey>": [...]}. Failures are logged and reported
// with the route's own message, as in the Python routes.
func scoped[T any](c echo.Context, param, listKey, failMsg string,
	fetch func(id uuid.UUID, teacherID *uuid.UUID) ([]T, error)) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, param)
	if err := errs.Err(); err != nil {
		return err
	}
	rows, err := fetch(id, middleware.CurrentUser(c).TeacherScope())
	if err != nil {
		log.Error().Err(err).Str(param, id.String()).Msg("analytics.fetch_failed")
		return utils.NewHTTPError(http.StatusInternalServerError, failMsg)
	}
	b, err := utils.MarshalJSON(nonNil(rows))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, orderedPair{param, id.String(), listKey, b})
}

// orderedPair renders {"<k1>": "<v1>", "<k2>": <raw json>} with its keys
// in that order.
type orderedPair struct {
	k1, v1, k2 string
	raw        []byte
}

func (p orderedPair) MarshalJSON() ([]byte, error) {
	k1, _ := utils.MarshalJSON(p.k1)
	v1, _ := utils.MarshalJSON(p.v1)
	k2, _ := utils.MarshalJSON(p.k2)
	out := append([]byte("{"), k1...)
	out = append(append(append(out, ':'), v1...), ',')
	out = append(append(out, k2...), ':')
	return append(append(out, p.raw...), '}'), nil
}

func (h *AnalyticsHandler) Class(c echo.Context) error {
	return scoped(c, "class_id", "students", "Failed to fetch class analytics.", func(id uuid.UUID, t *uuid.UUID) ([]model.StudentAnalytics, error) {
		return h.analytics.ForClass(c.Request().Context(), id, t)
	})
}

func (h *AnalyticsHandler) ClassClassifications(c echo.Context) error {
	return scoped(c, "class_id", "students", "Failed to fetch class classifications.", func(id uuid.UUID, t *uuid.UUID) ([]model.ClassificationStats, error) {
		return h.analytics.ClassificationsByClass(c.Request().Context(), id, t)
	})
}

func (h *AnalyticsHandler) CourseClassifications(c echo.Context) error {
	return scoped(c, "course_id", "students", "Failed to fetch course classifications.", func(id uuid.UUID, t *uuid.UUID) ([]model.ClassificationStats, error) {
		return h.analytics.ClassificationsByCourse(c.Request().Context(), id, t)
	})
}

func (h *AnalyticsHandler) Task(c echo.Context) error {
	return scoped(c, "task_id", "students", "Failed to fetch task analytics.", func(id uuid.UUID, t *uuid.UUID) ([]model.StudentAnalytics, error) {
		return h.analytics.ForTask(c.Request().Context(), id, t)
	})
}

func (h *AnalyticsHandler) TaskClassifications(c echo.Context) error {
	return scoped(c, "task_id", "students", "Failed to fetch task classifications.", func(id uuid.UUID, t *uuid.UUID) ([]model.ClassificationStats, error) {
		return h.analytics.ClassificationsByTask(c.Request().Context(), id, t)
	})
}

func (h *AnalyticsHandler) StudentClassifications(c echo.Context) error {
	return scoped(c, "student_id", "data", "Failed to fetch student classifications.", func(id uuid.UUID, t *uuid.UUID) ([]model.ClassificationStats, error) {
		return h.analytics.ClassificationsByStudent(c.Request().Context(), id, t)
	})
}

// Session is one ended session's analytics, for the teacher who owns its
// course.
func (h *AnalyticsHandler) Session(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "session_id")
	if err := errs.Err(); err != nil {
		return err
	}
	ctx := c.Request().Context()
	if _, err := h.sessions.Detail(ctx, middleware.CurrentUser(c), id); err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	a, err := h.analytics.ForSession(ctx, id)
	if err != nil {
		return err
	}
	if a == nil {
		return utils.NewHTTPError(http.StatusNotFound, "Analytics not found. Session may not have been ended yet.")
	}
	return c.JSON(http.StatusOK, a)
}
