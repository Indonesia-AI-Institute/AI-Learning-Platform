package handler

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// AdminHandler is account management under /admin/users. Every route is
// admin-only (see the access map in routes.go).
type AdminHandler struct{ svc *service.UserAdminService }

func NewAdminHandler(svc *service.UserAdminService) *AdminHandler { return &AdminHandler{svc: svc} }

var (
	statusValues = []string{"pending", "active", "rejected", "suspended"}
	roleValues   = []string{"student", "teacher", "admin"}
)

func (h *AdminHandler) ListUsers(c echo.Context) error {
	var errs utils.Errors
	params := map[string]any{}
	for _, name := range []string{"status", "role"} {
		if v := query(c, name); v != nil {
			params[name] = *v
		}
	}
	status, _ := errs.Enum(params, []any{"query"}, "status", optional, statusValues...)
	role, _ := errs.Enum(params, []any{"query"}, "role", optional, roleValues...)
	skip := errs.QueryInt("skip", query(c, "skip"), utils.IntRule{Default: 0, Min: utils.Bound(0)})
	limit := errs.QueryInt("limit", query(c, "limit"), utils.IntRule{Default: 500, Min: utils.Bound(1), Max: utils.Bound(1000)})
	if err := errs.Err(); err != nil {
		return err
	}
	var f repository.UserFilter
	if status != nil {
		st := model.StatusFromAPI(*status)
		f.Status = &st
	}
	if role != nil {
		r := model.RoleFromAPI(*role)
		f.Role = &r
	}
	if q := query(c, "q"); q != nil {
		f.Query = *q
	}
	users, err := h.svc.List(c.Request().Context(), f, skip, limit)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, model.NewUserResponses(users))
}

func (h *AdminHandler) Summary(c echo.Context) error {
	s, err := h.svc.Summary(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, s)
}

func (h *AdminHandler) CreateUser(c echo.Context) error {
	var errs utils.Errors
	in := parseAdminCreateUser(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	u, password, err := h.svc.Create(c.Request().Context(), in)
	if err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	return c.JSON(http.StatusCreated, model.UserWithPassword{User: model.NewUserResponse(u), TemporaryPassword: password})
}

// statusChange runs one approve/reject/suspend/reactivate: 404 for an
// unknown user, 409 when the account's status does not allow it.
func (h *AdminHandler) statusChange(c echo.Context,
	do func(*service.UserAdminService, echo.Context, *model.User, uuid.UUID) (*model.User, error)) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "user_id")
	if err := errs.Err(); err != nil {
		return err
	}
	u, err := do(h.svc, c, middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.NewUserResponse(u))
}

func (h *AdminHandler) Approve(c echo.Context) error {
	return h.statusChange(c, func(s *service.UserAdminService, c echo.Context, a *model.User, id uuid.UUID) (*model.User, error) {
		return s.Approve(c.Request().Context(), a, id)
	})
}

func (h *AdminHandler) Reject(c echo.Context) error {
	return h.statusChange(c, func(s *service.UserAdminService, c echo.Context, a *model.User, id uuid.UUID) (*model.User, error) {
		return s.Reject(c.Request().Context(), a, id)
	})
}

func (h *AdminHandler) Suspend(c echo.Context) error {
	return h.statusChange(c, func(s *service.UserAdminService, c echo.Context, a *model.User, id uuid.UUID) (*model.User, error) {
		return s.Suspend(c.Request().Context(), a, id)
	})
}

func (h *AdminHandler) Reactivate(c echo.Context) error {
	return h.statusChange(c, func(s *service.UserAdminService, c echo.Context, a *model.User, id uuid.UUID) (*model.User, error) {
		return s.Reactivate(c.Request().Context(), a, id)
	})
}

func (h *AdminHandler) ResetPassword(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "user_id")
	if err := errs.Err(); err != nil {
		return err
	}
	u, password, err := h.svc.ResetPassword(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.UserWithPassword{User: model.NewUserResponse(u), TemporaryPassword: password})
}
