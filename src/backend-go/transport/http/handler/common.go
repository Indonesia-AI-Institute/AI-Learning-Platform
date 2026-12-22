// Package handler holds the HTTP handlers. Each one validates its input
// into pydantic-style errors (path parameters, then query, then body, as
// FastAPI orders them), calls a service, and maps the service's errors to
// the status codes the matching Python route uses.
package handler

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// pathUUID reads a UUID path parameter.
func pathUUID(c echo.Context, errs *utils.Errors, name string) uuid.UUID {
	raw := c.Param(name)
	if v, err := url.PathUnescape(raw); err == nil {
		raw = v
	}
	id, _ := errs.ParseUUID([]any{"path", name}, raw)
	return id
}

// query returns the last value of a query parameter, as Starlette does.
func query(c echo.Context, name string) *string {
	vals, ok := c.QueryParams()[name]
	if !ok || len(vals) == 0 {
		return nil
	}
	return &vals[len(vals)-1]
}

// skipLimit reads skip/limit. bounded applies Query(ge=0) / Query(ge=1,
// le=100), which only some Python routes declare.
func skipLimit(c echo.Context, errs *utils.Errors, defaultLimit int, bounded bool) (int, int) {
	skipRule, limitRule := utils.IntRule{Default: 0}, utils.IntRule{Default: defaultLimit}
	if bounded {
		skipRule.Min = utils.Bound(0)
		limitRule.Min, limitRule.Max = utils.Bound(1), utils.Bound(100)
	}
	return errs.QueryInt("skip", query(c, "skip"), skipRule), errs.QueryInt("limit", query(c, "limit"), limitRule)
}

// serviceError maps a service error the way the Python route's try/except
// does: ValueError to valueStatus, PermissionError to 403. Anything else
// is an internal error and is logged, not shown.
func serviceError(err error, valueStatus int) error {
	if fe, ok := service.IsFieldErrors(err); ok {
		return fieldErrors(fe)
	}
	if e, ok := service.IsValueError(err); ok {
		return utils.NewHTTPError(valueStatus, e.Msg)
	}
	if e, ok := service.IsPermissionError(err); ok {
		return utils.NewHTTPError(http.StatusForbidden, e.Msg)
	}
	if e, ok := err.(*service.ConflictError); ok {
		return utils.NewHTTPError(http.StatusConflict, e.Msg)
	}
	if e, ok := err.(*service.UnavailableError); ok {
		return utils.NewHTTPError(http.StatusServiceUnavailable, e.Msg)
	}
	if e, ok := service.IsAccountStatusError(err); ok {
		return utils.NewHTTPError(http.StatusForbidden, model.AccountDetail{Code: e.Code(), Message: e.Message()})
	}
	return err
}

// taskError maps a refused task write: missing class, task or agent is
// 404 (as before), refused instructions are 422 with the PRD's text.
func taskError(err error) error {
	if ve, ok := service.IsValueError(err); ok {
		switch ve.Msg {
		case service.MsgNoInstructions, service.MsgTooManyImages:
			return utils.NewHTTPError(http.StatusUnprocessableEntity, ve.Msg)
		}
	}
	return serviceError(err, http.StatusNotFound)
}

func notEmpty(requiredMsg string) func(string) (string, error) {
	return func(v string) (string, error) {
		v = strings.TrimFunc(v, isPySpace)
		if v == "" {
			return "", valueMsg(requiredMsg)
		}
		return v, nil
	}
}

// pyStripped strips like str.strip(), leaving "" for whitespace-only text.
func pyStripped(v string) (string, error) { return strings.TrimFunc(v, isPySpace), nil }

type valueMsg string

func (m valueMsg) Error() string { return string(m) }

// isPySpace is str.isspace() for one character.
func isPySpace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\v', '\f', '\r', 0x1c, 0x1d, 0x1e, 0x1f, 0x85, 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// noContent is a 204 as FastAPI sends it, with a JSON content type and no
// body.
func noContent(c echo.Context) error {
	c.Response().Header().Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	return c.NoContent(http.StatusNoContent)
}

// queryEnum reads an optional query parameter that must be one of values;
// "" when absent or empty.
func queryEnum(c echo.Context, errs *utils.Errors, name string, values ...string) string {
	v := query(c, name)
	if v == nil || *v == "" {
		return ""
	}
	for _, ok := range values {
		if *v == ok {
			return *v
		}
	}
	errs.Add("enum", []any{"query", name}, "Input should be "+strings.Join(values, ", "), *v,
		map[string]any{"expected": strings.Join(values, ", ")})
	return ""
}

// fieldErrors answers refused field values as a 422 validation error at
// body.<field>, so a form shows each under its field (AS-1).
func fieldErrors(fe service.FieldErrors) error {
	var errs utils.Errors
	for _, f := range fe {
		errs.Add("value_error", []any{"body", f.Field}, f.Msg, nil, nil)
	}
	return errs.Err()
}
