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
type AdminHandler struct {
	svc       *service.UserAdminService
	dashboard *service.AdminDashboardService
}

func NewAdminHandler(svc *service.UserAdminService, dashboard *service.AdminDashboardService) *AdminHandler {
	return &AdminHandler{svc: svc, dashboard: dashboard}
}

// Dashboard is the admin Dashboard (PRD A-1, DASH; D-021).
func (h *AdminHandler) Dashboard(c echo.Context) error {
	d, err := h.dashboard.Dashboard(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, d)
}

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
	rows, err := h.svc.ListRows(c.Request().Context(), f, skip, limit)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, rows)
}

func (h *AdminHandler) Summary(c echo.Context) error {
	s, err := h.svc.Summary(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, s)
}

// GetUser is the admin user-detail screen's header. The screen's session
// list is fetched from its own route
// (/chat/teacher/student/:student_id/sessions), which an admin may call,
// so it is not repeated here.
func (h *AdminHandler) GetUser(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "user_id")
	if err := errs.Err(); err != nil {
		return err
	}
	d, err := h.svc.Detail(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, d)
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

// EditUser sets an account's name, email and ID number (A-3, D-043 Q-b).
func (h *AdminHandler) EditUser(c echo.Context) error {
	var errs utils.Errors
	// Path, then body, in FastAPI's order.
	id := pathUUID(c, &errs, "user_id")
	in := parseAdminEditUser(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	u, err := h.svc.Edit(c.Request().Context(), id, in)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.NewUserResponse(u))
}

// ImportValidate is the import wizard's preview step: it parses the CSV,
// checks every row (including against the accounts that already exist)
// and creates nothing, so an admin sees what would happen before it
// does. A file that cannot be read at all — no rows, a missing column,
// more rows than the cap — is a 400 naming what to fix; anything wrong
// with a single row is reported in that row's "problem".
func (h *AdminHandler) ImportValidate(c echo.Context) error {
	var errs utils.Errors
	text := parseAdminImport(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	rows, err := h.svc.ImportValidate(c.Request().Context(), text)
	if err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	return c.JSON(http.StatusOK, model.ImportPreview{Rows: importRows(rows)})
}

// Import creates an account for every row that passes. It answers 200
// rather than 201 because it is a report of a batch that may have
// created nothing: the body says how many were created, how many were
// skipped, and why each skipped row was.
//
// The one-time passwords are in this response and nowhere else — they
// are stored only as hashes and no route serves them again — so the
// browser builds the admin's download from this body.
func (h *AdminHandler) Import(c echo.Context) error {
	var errs utils.Errors
	text := parseAdminImport(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	out, err := h.svc.Import(c.Request().Context(), text)
	if err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	res := model.ImportResult{Created: out.Created, Skipped: out.Skipped, Rows: importRows(out.Rows),
		Passwords: make([]model.ImportedPassword, 0, len(out.Passwords))}
	for _, p := range out.Passwords {
		res.Passwords = append(res.Passwords, model.ImportedPassword{Email: p.Email, TemporaryPassword: p.TemporaryPassword})
	}
	return c.JSON(http.StatusOK, res)
}

// importRows is the wire form of the per-row verdicts, in the file's
// order. A row the file got wrong has no role, which is an empty string
// here rather than a made-up one.
func importRows(rows []service.ImportRow) []model.ImportRow {
	out := make([]model.ImportRow, len(rows))
	for i, r := range rows {
		out[i] = model.ImportRow{Line: r.Line, FullName: r.FullName, Email: r.Email,
			IDNumber: r.IDNumber, Role: r.Role.APIValue(), PasswordFromFile: r.Password != "", Problem: r.Problem}
	}
	return out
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

// Approve takes an optional body {"role": "teacher"|"student"}: the admin
// confirms or changes the requested role in the same request (PRD R-7).
func (h *AdminHandler) Approve(c echo.Context) error {
	var errs utils.Errors
	// Path, then body, in FastAPI's order.
	id := pathUUID(c, &errs, "user_id")
	role := parseAdminApprove(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	u, err := h.svc.ApproveAs(c.Request().Context(), middleware.CurrentUser(c), id, role)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.NewUserResponse(u))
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

// ChangeRole changes an account's role. It is deliberately not one of
// the statusChange actions above: the service refuses it with a 409 when
// the change would leave the platform without an admin, demote the caller
// themselves, or orphan the classes or enrollments that still reference
// the account.
func (h *AdminHandler) ChangeRole(c echo.Context) error {
	var errs utils.Errors
	// Path, then body, in FastAPI's order.
	id := pathUUID(c, &errs, "user_id")
	role := parseAdminChangeRole(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	u, err := h.svc.ChangeRole(c.Request().Context(), middleware.CurrentUser(c), id, role)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, model.NewUserResponse(u))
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
