package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type CourseHandler struct{ svc *service.CourseService }

func NewCourseHandler(svc *service.CourseService) *CourseHandler { return &CourseHandler{svc: svc} }

func courseList(cs []model.Course) []model.CourseResponse {
	out := make([]model.CourseResponse, len(cs))
	for i := range cs {
		out[i] = model.NewCourseResponse(&cs[i])
	}
	return out
}

func (h *CourseHandler) Create(c echo.Context) error {
	var errs utils.Errors
	in := parseCourseCreate(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	course, err := h.svc.Create(c.Request().Context(), middleware.CurrentUser(c), in)
	if err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	return c.JSON(http.StatusOK, model.NewCourseResponse(course))
}

func (h *CourseHandler) ListActive(c echo.Context) error {
	var errs utils.Errors
	skip, limit := skipLimit(c, &errs, 100, false)
	if err := errs.Err(); err != nil {
		return err
	}
	courses, err := h.svc.ListActive(c.Request().Context(), skip, limit)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, courseList(courses))
}

func (h *CourseHandler) ListMine(c echo.Context) error {
	var errs utils.Errors
	skip, limit := skipLimit(c, &errs, 100, false)
	if err := errs.Err(); err != nil {
		return err
	}
	courses, err := h.svc.ListMine(c.Request().Context(), middleware.CurrentUser(c), skip, limit)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, courseList(courses))
}

func (h *CourseHandler) Detail(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "course_id")
	if err := errs.Err(); err != nil {
		return err
	}
	course, err := h.svc.Detail(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.NewCourseResponse(course))
}

func (h *CourseHandler) Update(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "course_id")
	fields := parseCourseUpdate(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	course, err := h.svc.Update(c.Request().Context(), middleware.CurrentUser(c), id, fields)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.NewCourseResponse(course))
}

type detailMessage struct {
	Detail string `json:"detail"`
}

func (h *CourseHandler) Delete(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "course_id")
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), middleware.CurrentUser(c), id); err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, detailMessage{"deleted"})
}
