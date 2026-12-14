package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// AISettingsHandler is Admin Settings: the provider connections and the
// Settings page's save (PRD P-0..P-5, D-027). Admin only (routes.go).
type AISettingsHandler struct{ svc *service.AISettingsService }

func NewAISettingsHandler(svc *service.AISettingsService) *AISettingsHandler {
	return &AISettingsHandler{svc: svc}
}

// aiSettingsError: what the admin wrote is 422, a connection in use 409
// with the jobs named, a missing connection 404.
func aiSettingsError(err error) error {
	var inUse *service.ConnectionInUseError
	if errors.As(err, &inUse) {
		return utils.NewHTTPError(http.StatusConflict, model.AIConnectionInUseResponse{Message: inUse.Error(), UsedBy: inUse.UsedBy})
	}
	if ve, ok := service.IsValueError(err); ok && service.IsAISettingsInputError(ve.Msg) {
		return utils.NewHTTPError(http.StatusUnprocessableEntity, ve.Msg)
	}
	return serviceError(err, http.StatusNotFound)
}

func connectionResponse(c *service.ConnectionView) model.AIConnectionResponse {
	out := model.AIConnectionResponse{ID: c.ID, Name: c.Name, Type: c.Type, BaseURL: c.BaseURL, KeyMask: c.KeyMask,
		Status: c.Status, StatusMessage: c.StatusMessage, UsedBy: c.UsedBy}
	if c.TestedAt != nil {
		out.TestedAt = &utils.PyTime{Time: *c.TestedAt}
	}
	if out.UsedBy == nil {
		out.UsedBy = []string{}
	}
	return out
}

var connectionTypes = []string{llm.TypeOpenAI, llm.TypeGemini, llm.TypeClaude, llm.TypeOpenRouter, llm.TypeCompatible}

// parseConnection reads the add or edit modal. The field rules with the
// PRD's messages are the service's; here only the types.
func parseConnection(errs *utils.Errors, raw any) service.ConnectionInput {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return service.ConnectionInput{}
	}
	typ, _ := errs.Enum(obj, body, "type", required, connectionTypes...)
	name, _ := errs.Str(obj, body, "name", utils.StrRule{Field: required, MaxLen: 500})
	key, _ := errs.Str(obj, body, "api_key", utils.StrRule{Field: optionalNil, MaxLen: 4096})
	base, _ := errs.Str(obj, body, "base_url", utils.StrRule{Field: optionalNil, MaxLen: 2000})
	if errs.Len() > 0 {
		return service.ConnectionInput{}
	}
	in := service.ConnectionInput{Type: *typ, Name: *name, APIKey: key}
	if base != nil {
		in.BaseURL = *base
	}
	return in
}

func (h *AISettingsHandler) Connections(c echo.Context) error {
	conns, err := h.svc.Connections(c.Request().Context())
	if err != nil {
		return err
	}
	out := model.AIConnectionsResponse{Connections: make([]model.AIConnectionResponse, len(conns))}
	for i := range conns {
		out.Connections[i] = connectionResponse(&conns[i])
	}
	return c.JSON(http.StatusOK, out)
}

func (h *AISettingsHandler) CreateConnection(c echo.Context) error {
	var errs utils.Errors
	in := parseConnection(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	conn, err := h.svc.CreateConnection(c.Request().Context(), middleware.CurrentUser(c), in)
	if err != nil {
		return aiSettingsError(err)
	}
	return c.JSON(http.StatusCreated, connectionResponse(conn))
}

func (h *AISettingsHandler) UpdateConnection(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "connection_id")
	in := parseConnection(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	conn, err := h.svc.UpdateConnection(c.Request().Context(), middleware.CurrentUser(c), id, in)
	if err != nil {
		return aiSettingsError(err)
	}
	return c.JSON(http.StatusOK, connectionResponse(conn))
}

func (h *AISettingsHandler) DeleteConnection(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "connection_id")
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.svc.DeleteConnection(c.Request().Context(), middleware.CurrentUser(c), id); err != nil {
		return aiSettingsError(err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *AISettingsHandler) TestConnection(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "connection_id")
	if err := errs.Err(); err != nil {
		return err
	}
	conn, err := h.svc.TestConnection(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return aiSettingsError(err)
	}
	return c.JSON(http.StatusOK, connectionResponse(conn))
}

func adminSettingsResponse(v *service.SettingsView) model.AdminSettingsResponse {
	prompt := func(p service.PromptView) model.PromptSettingsResponse {
		return model.PromptSettingsResponse{ConnectionID: p.ConnectionID, Model: p.Model, Prompt: p.Prompt, Version: p.Version, DefaultPrompt: p.DefaultPrompt}
	}
	return model.AdminSettingsResponse{
		General: settingsResponse(v.Literacy),
		Chat: model.ChatModelSettingsResponse{ConnectionID: v.Chat.ConnectionID, Model: v.Chat.Model, Temperature: v.Chat.Temperature,
			MaxTokens: v.Chat.MaxTokens, Multimodal: v.Chat.Multimodal},
		ICAP:  prompt(v.ICAP),
		Essay: prompt(v.Essay),
	}
}

func (h *AISettingsHandler) Settings(c echo.Context) error {
	v, err := h.svc.Get(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, adminSettingsResponse(v))
}

// numberAt reads a JSON number (a whole or a fraction) at loc.
func numberAt(errs *utils.Errors, obj map[string]any, loc []any, name string) *float64 {
	raw, ok := obj[name]
	at := append(append([]any{}, loc...), name)
	if !ok {
		errs.Add("missing", at, "Field required", obj, nil)
		return nil
	}
	if n, isNum := raw.(json.Number); isNum {
		if f, err := n.Float64(); err == nil {
			return &f
		}
	}
	errs.Add("float_type", at, "Input should be a valid number", raw, nil)
	return nil
}

// intAt reads a whole JSON number at loc.
func intAt(errs *utils.Errors, obj map[string]any, loc []any, name string) *int {
	f := numberAt(errs, obj, loc, name)
	if f == nil {
		return nil
	}
	if *f != float64(int(*f)) {
		errs.Add("int_from_float", append(append([]any{}, loc...), name),
			"Input should be a valid integer, got a number with a fractional part", *f, nil)
		return nil
	}
	i := int(*f)
	return &i
}

// section returns the object under name, or nil when the body leaves it
// out (a save may send only the sections it changed).
func section(errs *utils.Errors, obj map[string]any, name string) (map[string]any, []any) {
	raw, ok := obj[name]
	if !ok || raw == nil {
		return nil, nil
	}
	loc := []any{"body", name}
	sec, ok := errs.NestedObject(loc, raw)
	if !ok {
		return nil, nil
	}
	return sec, loc
}

func parsePrompt(errs *utils.Errors, obj map[string]any, name string) *service.PromptInput {
	sec, loc := section(errs, obj, name)
	if sec == nil {
		return nil
	}
	conn, _ := errs.UUID(sec, loc, "connection_id", optionalNil)
	mdl, _ := errs.Str(sec, loc, "model", utils.StrRule{Field: optionalNil, MaxLen: 1000})
	text, _ := errs.Str(sec, loc, "prompt", utils.StrRule{Field: required, MaxLen: 100_000})
	if text == nil {
		return nil
	}
	return &service.PromptInput{ConnectionID: conn, Model: mdl, Prompt: *text}
}

// parseSettings reads a Save changes body: any of general, chat, icap and
// essay.
func parseSettings(errs *utils.Errors, raw any) service.SettingsInput {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return service.SettingsInput{}
	}
	var in service.SettingsInput
	if sec, loc := section(errs, obj, "general"); sec != nil {
		in.RequireLiteracyTest, _ = errs.Bool(sec, loc, "require_literacy_test", required)
	}
	if sec, loc := section(errs, obj, "chat"); sec != nil {
		conn, _ := errs.UUID(sec, loc, "connection_id", optionalNil)
		mdl, _ := errs.Str(sec, loc, "model", utils.StrRule{Field: optionalNil, MaxLen: 1000})
		temp := numberAt(errs, sec, loc, "temperature")
		maxTokens := intAt(errs, sec, loc, "max_tokens")
		mm, _ := errs.Bool(sec, loc, "multimodal", required)
		if temp != nil && maxTokens != nil && mm != nil {
			in.Chat = &service.ChatInput{ConnectionID: conn, Model: mdl, Temperature: *temp, MaxTokens: *maxTokens, Multimodal: *mm}
		}
	}
	in.ICAP = parsePrompt(errs, obj, "icap")
	in.Essay = parsePrompt(errs, obj, "essay")
	return in
}

func (h *AISettingsHandler) SaveSettings(c echo.Context) error {
	var errs utils.Errors
	in := parseSettings(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	v, err := h.svc.Save(c.Request().Context(), middleware.CurrentUser(c), in)
	if err != nil {
		return aiSettingsError(err)
	}
	return c.JSON(http.StatusOK, adminSettingsResponse(v))
}
