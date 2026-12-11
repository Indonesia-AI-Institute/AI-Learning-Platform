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
		out[i] = taskViewResponse(&vs[i])
	}
	return out
}

// taskViewResponse renders a task with, for a student, their own status
// and chat (S-4, D-024).
func taskViewResponse(v *service.TaskView) model.TaskResponse {
	r := model.NewTaskResponse(&v.Task, v.Class)
	if v.My != nil {
		status := v.My.Status
		r.MyStatus = &status
		r.MyChatID = v.My.ChatID
	}
	return r
}

// Create adds a task to a class the user manages.
func (h *TaskHandler) Create(c echo.Context) error {
	var errs utils.Errors
	classID := pathUUID(c, &errs, "class_id")
	in := parseTaskCreate(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	t, err := h.svc.Create(c.Request().Context(), middleware.CurrentUser(c), classID, in)
	if err != nil {
		return taskError(err)
	}
	return c.JSON(http.StatusCreated, model.NewTaskResponse(t, nil))
}

// ListByClass is the class's tasks, newest first, for its owner, an admin
// or an enrolled student.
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
	return c.JSON(http.StatusOK, taskViewResponse(v))
}

func (h *TaskHandler) Update(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "task_id")
	fields := parseTaskUpdate(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	t, err := h.svc.Update(c.Request().Context(), middleware.CurrentUser(c), id, fields)
	if err != nil {
		return taskError(err)
	}
	return c.JSON(http.StatusOK, model.NewTaskResponse(t, nil))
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
