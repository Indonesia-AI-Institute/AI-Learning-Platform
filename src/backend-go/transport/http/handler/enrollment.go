package handler

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type EnrollmentHandler struct{ svc *service.EnrollmentService }

func NewEnrollmentHandler(svc *service.EnrollmentService) *EnrollmentHandler {
	return &EnrollmentHandler{svc: svc}
}

func enrollmentList(es []model.Enrollment) []model.EnrollmentResponse {
	out := make([]model.EnrollmentResponse, len(es))
	for i := range es {
		out[i] = model.NewEnrollmentResponse(&es[i])
	}
	return out
}

func (h *EnrollmentHandler) Enroll(c echo.Context) error {
	var errs utils.Errors
	classID := parseEnrollmentCreate(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	e, err := h.svc.Enroll(c.Request().Context(), middleware.CurrentUser(c), classID)
	if err != nil {
		if ve, ok := service.IsValueError(err); ok {
			msg := strings.ToLower(ve.Msg)
			switch {
			case strings.Contains(msg, "not found"):
				return utils.NewHTTPError(http.StatusNotFound, ve.Msg)
			case strings.Contains(msg, "already enrolled"):
				return utils.NewHTTPError(http.StatusConflict, ve.Msg)
			}
		}
		return serviceError(err, http.StatusBadRequest)
	}
	return c.JSON(http.StatusCreated, model.NewEnrollmentResponse(e))
}

func (h *EnrollmentHandler) Unenroll(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "enrollment_id")
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.svc.Unenroll(c.Request().Context(), middleware.CurrentUser(c), id); err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return noContent(c)
}

func (h *EnrollmentHandler) ListMine(c echo.Context) error {
	var errs utils.Errors
	skip, limit := skipLimit(c, &errs, 20, true)
	if err := errs.Err(); err != nil {
		return err
	}
	es, err := h.svc.ListMine(c.Request().Context(), middleware.CurrentUser(c), skip, limit)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, enrollmentList(es))
}

func (h *EnrollmentHandler) ListByClass(c echo.Context) error {
	var errs utils.Errors
	classID := pathUUID(c, &errs, "class_id")
	skip, limit := skipLimit(c, &errs, 20, true)
	if err := errs.Err(); err != nil {
		return err
	}
	es, err := h.svc.ListByClass(c.Request().Context(), middleware.CurrentUser(c), classID, skip, limit)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, enrollmentList(es))
}
