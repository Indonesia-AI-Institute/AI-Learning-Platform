package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// ClassHandler is the teacher routes for classes: a teacher creates and
// runs their own classes (an admin passes too, with every class in scope).
// detailMessage is a {"detail": ...} body.
type detailMessage struct {
	Detail string `json:"detail"`
}

type ClassHandler struct{ svc *service.ClassService }

func NewClassHandler(svc *service.ClassService) *ClassHandler { return &ClassHandler{svc: svc} }

func (h *ClassHandler) classList(cs []model.Class) []model.ClassResponse {
	now := h.svc.Now()
	out := make([]model.ClassResponse, len(cs))
	for i := range cs {
		out[i] = model.NewClassResponse(&cs[i], now)
	}
	return out
}

func (h *ClassHandler) Create(c echo.Context) error {
	var errs utils.Errors
	user := middleware.CurrentUser(c)
	in := parseClass(&errs, middleware.Body(c), user.IsAdmin())
	if err := errs.Err(); err != nil {
		return err
	}
	class, err := h.svc.Create(c.Request().Context(), user, in)
	if err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	return c.JSON(http.StatusCreated, model.NewClassResponse(class, h.svc.Now()))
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
	return c.JSON(http.StatusOK, h.classList(classes))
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
	return c.JSON(http.StatusOK, model.NewClassResponse(class, h.svc.Now()))
}

func (h *ClassHandler) Update(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "class_id")
	in := parseClass(&errs, middleware.Body(c), false)
	if err := errs.Err(); err != nil {
		return err
	}
	class, err := h.svc.Update(c.Request().Context(), middleware.CurrentUser(c), id, in)
	if err != nil {
		return notFoundOr400(err)
	}
	return c.JSON(http.StatusOK, model.NewClassResponse(class, h.svc.Now()))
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
