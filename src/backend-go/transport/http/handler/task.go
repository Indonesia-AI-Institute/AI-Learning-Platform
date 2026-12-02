package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type TaskHandler struct{ svc *service.TaskService }

func NewTaskHandler(svc *service.TaskService) *TaskHandler { return &TaskHandler{svc: svc} }

func taskList(vs []service.TaskView) []model.TaskResponse {
	out := make([]model.TaskResponse, len(vs))
	for i := range vs {
		out[i] = model.NewTaskResponse(&vs[i].Task, vs[i].Class, true)
	}
	return out
}

func (h *TaskHandler) Create(c echo.Context) error {
	var errs utils.Errors
	courseID := pathUUID(c, &errs, "course_id")
	in := parseTaskCreate(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	t, err := h.svc.Create(c.Request().Context(), middleware.CurrentUser(c), courseID, in)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusCreated, model.NewTaskResponse(t, nil, false))
}

func (h *TaskHandler) ListByCourse(c echo.Context) error {
	var errs utils.Errors
	courseID := pathUUID(c, &errs, "course_id")
	skip, limit := skipLimit(c, &errs, 20, true)
	if err := errs.Err(); err != nil {
		return err
	}
	vs, err := h.svc.ListByCourse(c.Request().Context(), middleware.CurrentUser(c), courseID, skip, limit)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, taskList(vs))
}

func (h *TaskHandler) ListByClass(c echo.Context) error {
	var errs utils.Errors
	classID := pathUUID(c, &errs, "class_id")
	skip, limit := skipLimit(c, &errs, 20, true)
	if err := errs.Err(); err != nil {
		return err
	}
	vs, err := h.svc.ListByClass(c.Request().Context(), middleware.CurrentUser(c), classID, skip, limit)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, taskList(vs))
}

func (h *TaskHandler) Detail(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "task_id")
	if err := errs.Err(); err != nil {
		return err
	}
	v, err := h.svc.Detail(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.NewTaskResponse(&v.Task, v.Class, true))
}

func (h *TaskHandler) Update(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "task_id")
	fields, classID, _ := parseTaskUpdate(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	t, err := h.svc.Update(c.Request().Context(), middleware.CurrentUser(c), id, fields, classID)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.NewTaskResponse(t, nil, false))
}

func (h *TaskHandler) Delete(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "task_id")
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), middleware.CurrentUser(c), id); err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return noContent(c)
}
