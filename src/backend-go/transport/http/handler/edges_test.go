package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// Each kind of service error has one status; an error of no known kind is
// passed on, to be logged and answered as a 500.
func TestErrorStatus(t *testing.T) {
	boom := errors.New("boom")
	service404 := func(err error) error { return serviceError(err, http.StatusNotFound) }
	value := func(msg string) error { return &service.ValueError{Msg: msg} }
	cases := []struct {
		name string
		by   func(error) error
		err  error
		want int // 0: passed on
	}{
		{"service: value", service404, value("No."), 404},
		{"service: permission", service404, &service.PermissionError{Msg: "No."}, 403},
		{"service: conflict", service404, &service.ConflictError{Msg: "No."}, 409},
		{"service: unavailable", service404, &service.UnavailableError{Msg: "No."}, 503},
		{"service: account", service404, &service.AccountStatusError{Status: model.StatusSuspended}, 403},
		{"service: other", service404, boom, 0},
		{"task: no instructions", taskError, value(service.MsgNoInstructions), 422},
		{"task: too many images", taskError, value(service.MsgTooManyImages), 422},
		{"task: missing", taskError, value("Task not found."), 404},
		{"class: missing", notFoundOr400, value("Class not found."), 404},
		{"class: refused", notFoundOr400, value("No."), 400},
		{"settings: in use", aiSettingsError, &service.ConnectionInUseError{Name: "Main", UsedBy: []string{"Chat"}}, 409},
		{"settings: missing", aiSettingsError, value("Connection not found."), 404},
		{"chat: banned words", llmError, &llm.BannedError{Keywords: []string{"x"}}, 400},
		{"chat: image refused", llmError, value(service.MsgChatImageType), 400},
		{"chat: missing", llmError, value(service.MsgNoChat), 404},
		{"chat: not yours", llmError, &service.PermissionError{Msg: "No."}, 403},
		{"chat: read-only", llmError, &service.ConflictError{Msg: "No."}, 409},
		{"chat: the student left", llmError, context.Canceled, 0},
		{"chat: too slow", llmError, service.ErrTutorTimeout, 504},
		{"chat: provider", llmError, boom, 502},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.by(c.err)
			he, ok := got.(*utils.HTTPError)
			if c.want == 0 {
				if ok || !errors.Is(got, c.err) {
					t.Fatalf("got %v, want the error itself", got)
				}
				return
			}
			if !ok || he.Status != c.want {
				t.Fatalf("got %v, want %d", got, c.want)
			}
		})
	}
}

// A list is written as [], never as null.
func TestEmptyListsAreNotNull(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"rows", nonNil[int](nil), `[]`},
		{"jobs of a connection", connectionResponse(&service.ConnectionView{}), `"used_by":[]`},
		{"classes of a student", attemptResponse(&repository.LiteracyAttemptDetail{}), `"class_names":[]`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, err := json.Marshal(c.v)
			if err != nil || !strings.Contains(string(b), c.want) {
				t.Fatalf("%s %v, want %s", b, err, c.want)
			}
		})
	}
}

// What a handler answers when an optional part is not wired.
func TestHandlersWithoutTheirOptions(t *testing.T) {
	agentID := uuid.New()
	cases := []struct {
		name   string
		body   any
		call   func(c echo.Context) error
		status int
		text   string
	}{
		{"service root", nil, NewHealthHandler().Root, 200, `"docs":null`},
		{"no invitation codes", map[string]any{"code": "ABCD-2345"}, NewEnrollmentHandler(nil, nil).JoinByCode, 404, "Not Found"},
		{"no chat images", nil, func(c echo.Context) error {
			urls, err := NewChatHandler(nil, nil, nil).imageURLs(c.Request().Context(), agentID)
			if err != nil {
				return err
			}
			return c.JSON(http.StatusOK, urls)
		}, 200, "null"},
		// The route already asks for a student; the handler checks again.
		{"a teacher joins", map[string]any{"code": "ABCD-2345"}, func(c echo.Context) error {
			c.Set("user", &model.User{Role: model.RoleTeacher})
			return NewEnrollmentHandler(nil, &service.AdminCatalogService{}).JoinByCode(c)
		}, 403, "Only students can enroll in class."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw, err := json.Marshal(c.body)
			if err != nil {
				t.Fatal(err)
			}
			e, rec := echo.New(), httptest.NewRecorder()
			e.HTTPErrorHandler = utils.ErrorHandler
			e.POST("/", c.call, middleware.ParseBody)
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(raw)))
			req.Header.Set("Content-Type", "application/json")
			e.ServeHTTP(rec, req)
			if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.text) {
				t.Fatalf("answered %d %s", rec.Code, rec.Body)
			}
		})
	}
}
