package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// SetupHandler serves first-run setup (creating the first admin). All of
// its routes are public: the setup code is the credential.
type SetupHandler struct{ svc *service.SetupService }

func NewSetupHandler(svc *service.SetupService) *SetupHandler { return &SetupHandler{svc: svc} }

func (h *SetupHandler) Status(c echo.Context) error {
	required, err := h.svc.Required(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, model.SetupStatus{SetupRequired: required})
}

func (h *SetupHandler) Verify(c echo.Context) error {
	var errs utils.Errors
	code := parseSetupVerify(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.svc.Verify(c.Request().Context(), code); err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	return c.JSON(http.StatusOK, struct {
		Valid bool `json:"valid"`
	}{true})
}

func (h *SetupHandler) CreateAdmin(c echo.Context) error {
	var errs utils.Errors
	code, in := parseSetupAdmin(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	u, err := h.svc.CreateAdmin(c.Request().Context(), code, in)
	if err != nil {
		return serviceError(err, http.StatusBadRequest)
	}
	return c.JSON(http.StatusCreated, model.NewUserResponse(u))
}
