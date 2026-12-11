package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// StudentHandler serves the student's literacy test, the student Dashboard
// (D-019, D-020) and the admin's P-0 setting that gates them.
type StudentHandler struct {
	test      *service.LiteracyTestService
	dashboard *service.StudentDashboardService
}

func NewStudentHandler(test *service.LiteracyTestService, dashboard *service.StudentDashboardService) *StudentHandler {
	return &StudentHandler{test: test, dashboard: dashboard}
}

// testError maps a refused test request: a bad answer is 422, a missing
// question 404, a test already taken or not started 409.
func testError(err error) error {
	if ve, ok := service.IsValueError(err); ok && service.IsTestInputError(ve.Msg) {
		return utils.NewHTTPError(http.StatusUnprocessableEntity, ve.Msg)
	}
	return serviceError(err, http.StatusNotFound)
}

func testResponse(v *service.TestView) model.LiteracyTestResponse {
	out := model.LiteracyTestResponse{State: v.State, Ready: v.Ready,
		Questions: make([]model.LiteracyTestQuestionResponse, len(v.Questions))}
	for i, q := range v.Questions {
		out.Questions[i] = model.LiteracyTestQuestionResponse{Position: q.Position, Type: q.Type, Prompt: q.Prompt,
			Options: q.Options, MaxScore: q.MaxScore, ChosenIndex: q.ChosenIndex, EssayText: q.EssayText}
	}
	if r := v.Result; r != nil {
		out.Result = &model.LiteracyTestResultResponse{MCScore: r.MCScore, MCMax: r.MCMax, EssayScore: r.EssayScore,
			EssayMax: r.EssayMax, Blank: r.Blank, Final: r.Final, Total: r.Total,
			SubmittedAt: utils.PyTime{Time: r.SubmittedAt}}
	}
	return out
}

func (h *StudentHandler) LiteracyTest(c echo.Context) error {
	v, err := h.test.Test(c.Request().Context(), middleware.CurrentUser(c))
	if err != nil {
		return testError(err)
	}
	return c.JSON(http.StatusOK, testResponse(v))
}

func (h *StudentHandler) StartLiteracyTest(c echo.Context) error {
	v, err := h.test.Start(c.Request().Context(), middleware.CurrentUser(c))
	if err != nil {
		return testError(err)
	}
	return c.JSON(http.StatusOK, testResponse(v))
}

// pathPosition reads a question position: a whole number from 1.
func pathPosition(c echo.Context, errs *utils.Errors) int {
	raw := c.Param("position")
	n, err := strconv.Atoi(raw)
	if err != nil {
		errs.Add("int_parsing", []any{"path", "position"},
			"Input should be a valid integer, unable to parse string as an integer", raw, nil)
		return 0
	}
	if n < 1 {
		errs.Add("greater_than_equal", []any{"path", "position"}, "Input should be greater than or equal to 1",
			n, map[string]any{"ge": 1})
	}
	return n
}

// parseTestAnswer reads {chosen_index: int|null} or {essay_text: str|null}:
// one of them, null to clear the answer.
func parseTestAnswer(errs *utils.Errors, raw any) service.TestAnswer {
	var out service.TestAnswer
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return out
	}
	v, hasChoice := obj["chosen_index"]
	_, hasEssay := obj["essay_text"]
	switch {
	case hasChoice && hasEssay:
		errs.Add("value_error", body, "Value error, Send chosen_index or essay_text, not both", obj, nil)
		return out
	case !hasChoice && !hasEssay:
		errs.Add("missing", []any{"body", "chosen_index"}, "Field required", obj, nil)
		return out
	case hasEssay:
		out.EssayText, _ = errs.Str(obj, body, "essay_text", utils.StrRule{Field: optionalNil})
		return out
	}
	switch n := v.(type) {
	case nil:
	case json.Number:
		i, err := strconv.Atoi(n.String())
		if err != nil {
			errs.Add("int_type", []any{"body", "chosen_index"}, "Input should be a valid integer", n, nil)
			break
		}
		out.ChosenIndex = &i
	default:
		errs.Add("int_type", []any{"body", "chosen_index"}, "Input should be a valid integer", n, nil)
	}
	return out
}

func (h *StudentHandler) SaveLiteracyAnswer(c echo.Context) error {
	var errs utils.Errors
	position := pathPosition(c, &errs)
	in := parseTestAnswer(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	if err := h.test.Save(c.Request().Context(), middleware.CurrentUser(c), position, in); err != nil {
		return testError(err)
	}
	return c.JSON(http.StatusOK, model.LiteracyAnswerSavedResponse{Position: position, SavedAt: utils.PyTime{Time: utils.Now()}})
}

func (h *StudentHandler) SubmitLiteracyTest(c echo.Context) error {
	v, err := h.test.Submit(c.Request().Context(), middleware.CurrentUser(c))
	if err != nil {
		return testError(err)
	}
	return c.JSON(http.StatusOK, testResponse(v))
}

func (h *StudentHandler) Dashboard(c echo.Context) error {
	d, err := h.dashboard.Dashboard(c.Request().Context(), middleware.CurrentUser(c))
	if err != nil {
		return err
	}
	out := model.StudentDashboardResponse{ActiveClasses: d.ActiveClasses, OngoingTasks: d.OngoingTasks,
		Literacy:      testResponse(d.Literacy),
		UpcomingTasks: make([]model.StudentTaskResponse, len(d.UpcomingTasks)),
		RecentChats:   make([]model.StudentChatResponse, len(d.RecentChats))}
	for i, t := range d.UpcomingTasks {
		out.UpcomingTasks[i] = model.StudentTaskResponse{ID: t.ID, Title: t.Title, ClassID: t.ClassID,
			ClassName: t.ClassName, DueDate: utils.PyTimePtr(t.DueDate)}
	}
	for i, r := range d.RecentChats {
		out.RecentChats[i] = model.StudentChatResponse{SessionID: r.SessionID, TaskID: r.TaskID, TaskTitle: r.TaskTitle,
			ClassID: r.ClassID, ClassName: r.ClassName, Messages: r.Messages, At: utils.PyTime{Time: r.At}}
	}
	return c.JSON(http.StatusOK, out)
}

func settingsResponse(s *service.LiteracySettings) model.LiteracySettingsResponse {
	return model.LiteracySettingsResponse{RequireLiteracyTest: s.RequireLiteracyTest, GateActive: s.GateActive, Reason: s.Reason}
}

func (h *StudentHandler) LiteracySettings(c echo.Context) error {
	s, err := h.test.Settings(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, settingsResponse(s))
}

// parseLiteracySettings reads {require_literacy_test: bool}.
func parseLiteracySettings(errs *utils.Errors, raw any) bool {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return false
	}
	v, _ := errs.Bool(obj, body, "require_literacy_test", required)
	return v != nil && *v
}

func (h *StudentHandler) SetLiteracySettings(c echo.Context) error {
	var errs utils.Errors
	on := parseLiteracySettings(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	s, err := h.test.SetRequire(c.Request().Context(), middleware.CurrentUser(c), on)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, settingsResponse(s))
}
