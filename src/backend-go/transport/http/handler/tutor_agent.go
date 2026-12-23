package handler

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// AgentHandler is tutor agents: the Shared ones under /admin/agents (admin
// only), and under /agents the picker list (anyone who manages classes) and
// a teacher's own Private agents. See the access map in routes.go.
type AgentHandler struct {
	svc *service.TutorAgentService
	// webAvailable is whether Settings has each web tool on (D-035).
	webAvailable func(ctx context.Context) (search, fetch bool, err error)
}

func NewAgentHandler(svc *service.TutorAgentService) *AgentHandler { return &AgentHandler{svc: svc} }

// SetWebAvailable lets the agent form read whether Settings has each web
// tool on (AISettingsService.WebAvailable).
func (h *AgentHandler) SetWebAvailable(f func(ctx context.Context) (bool, bool, error)) {
	h.webAvailable = f
}

// WebTools is GET /agents/web-tools: whether Admin Settings has web search
// and fetch on, for the agent form's switches (a teacher cannot read
// Settings).
func (h *AgentHandler) WebTools(c echo.Context) error {
	out := model.AgentWebToolsResponse{}
	if h.webAvailable != nil {
		search, fetch, err := h.webAvailable(c.Request().Context())
		if err != nil {
			return err
		}
		out.Search, out.Fetch = search, fetch
	}
	return c.JSON(http.StatusOK, out)
}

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

// Usable is the task form's picker: with ?class_id=, the agents that
// class's tasks may use (Shared plus the owner's Private ones, PRD p.8).
func (h *AgentHandler) Usable(c echo.Context) error {
	var errs utils.Errors
	var classID *uuid.UUID
	if raw := query(c, "class_id"); raw != nil && *raw != "" {
		if id, ok := errs.ParseUUID([]any{"query", "class_id"}, *raw); ok {
			classID = &id
		}
	}
	if err := errs.Err(); err != nil {
		return err
	}
	rows, err := h.svc.Usable(c.Request().Context(), middleware.CurrentUser(c), classID)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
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

// A teacher's own Private agents under /agents (PRD T-15, D-025). Another
// teacher's agent is 404, a Shared one 403, an agent in use 409.

func (h *AgentHandler) CreateMine(c echo.Context) error {
	var errs utils.Errors
	in := parseAgentInput(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	a, err := h.svc.CreateMine(c.Request().Context(), middleware.CurrentUser(c), in)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return h.agentByID(c, http.StatusCreated, a)
}

func (h *AgentHandler) UpdateMine(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "agent_id")
	in := parseAgentInput(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	a, err := h.svc.UpdateMine(c.Request().Context(), middleware.CurrentUser(c), id, in)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return h.agentByID(c, http.StatusOK, a)
}

func (h *AgentHandler) DeleteMine(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "agent_id")
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.svc.DeleteMine(c.Request().Context(), middleware.CurrentUser(c), id); err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *AgentHandler) DuplicateMine(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "agent_id")
	if err := errs.Err(); err != nil {
		return err
	}
	a, err := h.svc.DuplicateMine(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return h.agentByID(c, http.StatusCreated, a)
}
