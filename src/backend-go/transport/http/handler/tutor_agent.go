package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// AgentHandler is tutor agents: their management under /admin/agents
// (admin only) and the picker list under /agents (anyone who manages
// courses). See the access map in routes.go.
type AgentHandler struct{ svc *service.TutorAgentService }

func NewAgentHandler(svc *service.TutorAgentService) *AgentHandler { return &AgentHandler{svc: svc} }

func agentRows(rows []repository.AgentRow) []model.TutorAgentResponse {
	out := make([]model.TutorAgentResponse, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = model.NewTutorAgentResponse(&r.TutorAgent, r.OwnerName, r.OwnerRole, r.TaskCount)
	}
	return out
}

// agentByID renders one agent the way the list does, owner and task count
// included, so the screen can replace a card with the response.
func (h *AgentHandler) agentByID(c echo.Context, status int, a *model.TutorAgent) error {
	rows, err := h.svc.List(c.Request().Context())
	if err != nil {
		return err
	}
	for _, r := range agentRows(rows) {
		if r.ID == a.ID {
			return c.JSON(status, r)
		}
	}
	return c.JSON(status, model.NewTutorAgentResponse(a, nil, nil, 0))
}

func (h *AgentHandler) List(c echo.Context) error {
	rows, err := h.svc.List(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, agentRows(rows))
}

// Usable is the task form's picker: the agents the user may attach.
func (h *AgentHandler) Usable(c echo.Context) error {
	rows, err := h.svc.Usable(c.Request().Context(), middleware.CurrentUser(c))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, agentRows(rows))
}

func (h *AgentHandler) Create(c echo.Context) error {
	var errs utils.Errors
	in := parseAgentInput(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	a, err := h.svc.Create(c.Request().Context(), middleware.CurrentUser(c), in)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return h.agentByID(c, http.StatusCreated, a)
}

func (h *AgentHandler) Update(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "agent_id")
	in := parseAgentInput(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	a, err := h.svc.Update(c.Request().Context(), id, in)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return h.agentByID(c, http.StatusOK, a)
}

func (h *AgentHandler) Delete(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "agent_id")
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), id); err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *AgentHandler) MakeDefault(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "agent_id")
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.svc.MakeDefault(c.Request().Context(), id); err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return h.List(c)
}

func (h *AgentHandler) Duplicate(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "agent_id")
	if err := errs.Err(); err != nil {
		return err
	}
	a, err := h.svc.Duplicate(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return h.agentByID(c, http.StatusCreated, a)
}
