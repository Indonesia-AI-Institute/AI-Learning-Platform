package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type EnrollmentHandler struct {
	svc *service.EnrollmentService
	// codes resolves invitation codes (Go only); nil disables joining by code.
	codes *service.AdminCatalogService
}

func NewEnrollmentHandler(svc *service.EnrollmentService, codes *service.AdminCatalogService) *EnrollmentHandler {
	return &EnrollmentHandler{svc: svc, codes: codes}
}

func enrollmentList(es []model.Enrollment) []model.EnrollmentResponse {
	out := make([]model.EnrollmentResponse, len(es))
	for i := range es {
		out[i] = model.NewEnrollmentResponse(&es[i])
	}
	return out
}

// JoinByCode enrolls the student in the class an invitation code opens.
// It is the only way into a class (PRD C-4, S-2; decision D-007): there is
// no route that enrolls by class ID. An unknown or expired code is a 404.
func (h *EnrollmentHandler) JoinByCode(c echo.Context) error {
	var errs utils.Errors
	code := parseJoinCode(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	if h.codes == nil {
		return utils.NewHTTPError(http.StatusNotFound, "Not Found")
	}
	user := middleware.CurrentUser(c)
	if user.Role != model.RoleStudent {
		return utils.NewHTTPError(http.StatusForbidden, "Only students can enroll in class.")
	}
	class, err := h.codes.ClassForInviteCode(c.Request().Context(), code)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	e, created, err := h.svc.Join(c.Request().Context(), user, class.ID)
	if err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	status := http.StatusCreated
	if !created {
		status = http.StatusOK
	}
	return c.JSON(status, model.NewEnrollmentResponse(e))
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
