package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type ClassHandler struct{ svc *service.ClassService }

func NewClassHandler(svc *service.ClassService) *ClassHandler { return &ClassHandler{svc: svc} }

func classList(cs []model.Class) []model.ClassResponse {
	out := make([]model.ClassResponse, len(cs))
	for i := range cs {
		out[i] = model.NewClassResponse(&cs[i])
	}
	return out
}

func (h *ClassHandler) Create(c echo.Context) error {
	var errs utils.Errors
	in := parseClassCreate(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	class, err := h.svc.Create(c.Request().Context(), middleware.CurrentUser(c), in)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.NewClassResponse(class))
}

// ListByCourse is open to every signed-in user: students browse a
// course's classes before enrolling.
func (h *ClassHandler) ListByCourse(c echo.Context) error {
	var errs utils.Errors
	courseID := pathUUID(c, &errs, "course_id")
	skip, limit := skipLimit(c, &errs, 100, false)
	if err := errs.Err(); err != nil {
		return err
	}
	classes, err := h.svc.ListByCourse(c.Request().Context(), courseID, skip, limit)
	if err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	return c.JSON(http.StatusOK, classList(classes))
}

func (h *ClassHandler) ListMine(c echo.Context) error {
	var errs utils.Errors
	skip, limit := skipLimit(c, &errs, 100, false)
	if err := errs.Err(); err != nil {
		return err
	}
	classes, err := h.svc.ListMine(c.Request().Context(), middleware.CurrentUser(c), skip, limit)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, classList(classes))
}

func (h *ClassHandler) Detail(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "class_id")
	if err := errs.Err(); err != nil {
		return err
	}
	class, err := h.svc.Detail(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.NewClassResponse(class))
}

func (h *ClassHandler) Update(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "class_id")
	fields := parseClassUpdate(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	class, err := h.svc.Update(c.Request().Context(), middleware.CurrentUser(c), id, fields)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.NewClassResponse(class))
}

func (h *ClassHandler) Delete(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "class_id")
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), middleware.CurrentUser(c), id); err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, detailMessage{"deleted"})
}
