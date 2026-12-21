package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// LiteracyHandler serves the literacy results, the attempt page with grade
// revisions (AS-6, D-013), the graders (A-8) and the teacher dashboard.
type LiteracyHandler struct {
	svc       *service.LiteracyService
	dashboard *service.TeacherDashboardService
}

func NewLiteracyHandler(svc *service.LiteracyService, dashboard *service.TeacherDashboardService) *LiteracyHandler {
	return &LiteracyHandler{svc: svc, dashboard: dashboard}
}

// literacyError maps a literacy service error: refused input is 422, a
// missing attempt, answer or class 404.
func literacyError(err error) error {
	if ve, ok := service.IsValueError(err); ok && service.IsRevisionInputError(ve.Msg) {
		return utils.NewHTTPError(http.StatusUnprocessableEntity, ve.Msg)
	}
	return serviceError(err, http.StatusNotFound)
}

var reviewStatuses = []string{model.ReviewNeedsManual, model.ReviewGrading, model.ReviewAIGraded, model.ReviewRevised}

func (h *LiteracyHandler) Results(c echo.Context) error {
	var errs utils.Errors
	skip := errs.QueryInt("skip", query(c, "skip"), utils.IntRule{Default: 0, Min: utils.Bound(0)})
	limit := errs.QueryInt("limit", query(c, "limit"), utils.IntRule{Default: 10, Min: utils.Bound(1), Max: utils.Bound(100)})
	q := service.LiteracyResultsQuery{Skip: skip, Limit: limit}
	if v := query(c, "class"); v != nil {
		q.Class = *v
	}
	if v := query(c, "q"); v != nil {
		q.Search = *v
	}
	if v := query(c, "status"); v != nil && *v != "" {
		ok := false
		for _, s := range reviewStatuses {
			ok = ok || s == *v
		}
		if !ok {
			errs.Add("enum", []any{"query", "status"}, "Input should be one of the review statuses", *v, nil)
		}
		q.Status = *v
	}
	if err := errs.Err(); err != nil {
		return err
	}
	res, err := h.svc.Results(c.Request().Context(), middleware.CurrentUser(c), q)
	if err != nil {
		return literacyError(err)
	}
	out := model.LiteracyResultsResponse{
		CanGrade: res.CanGrade, Class: res.Class, Total: res.Total, Skip: skip, Limit: limit,
		Tiles:   model.LiteracyTilesResponse{Submitted: res.Tiles.Submitted, NeedsGrading: res.Tiles.NeedsGrading, Students: res.Tiles.Students},
		Classes: make([]model.LiteracyClassOptionResponse, len(res.Classes)),
		Items:   make([]model.LiteracyResultResponse, len(res.Items)),
	}
	for i, k := range res.Classes {
		out.Classes[i] = model.LiteracyClassOptionResponse{ID: k.ID, Name: k.Name, Students: k.Students}
	}
	for i := range res.Items {
		r := &res.Items[i]
		var total *int
		if r.IsFinal {
			total = model.LiteracyPercent(r.MCScore+r.EssayScore, r.MCMax+r.EssayMax)
		}
		out.Items[i] = model.LiteracyResultResponse{
			AttemptID: r.AttemptID, StudentID: r.StudentID, FullName: r.FullName, IDNumber: r.IDNumber,
			MCScore: r.MCScore, MCMax: r.MCMax, EssayScore: r.EssayScore, EssayMax: r.EssayMax,
			IsFinal: r.IsFinal, Total: total, ReviewStatus: r.ReviewStatus(),
			SubmittedAt: utils.PyTime{Time: r.SubmittedAt},
		}
	}
	return c.JSON(http.StatusOK, out)
}

func attemptResponse(d *repository.LiteracyAttemptDetail) model.LiteracyAttemptResponse {
	a := &d.Attempt
	out := model.LiteracyAttemptResponse{
		ID:         a.ID,
		Student:    model.LiteracyStudentResponse{ID: d.Student.ID, FullName: d.Student.FullName, IDNumber: d.Student.IDNumber},
		ClassNames: d.ClassNames, SubmittedAt: utils.PyTimePtr(a.SubmittedAt),
		MCScore: a.MCScore, MCMax: a.MCMax, EssayScore: a.EssayScore, EssayMax: a.EssayMax, IsFinal: a.IsFinal,
		Answers: make([]model.LiteracyAnswerResponse, len(d.Answers)),
		// Only graders and admins reach the revision routes; View clears
		// this for a non-grader teacher.
		CanRevise: true,
	}
	if out.ClassNames == nil {
		out.ClassNames = []string{}
	}
	if a.IsFinal {
		out.Total = model.LiteracyPercent(a.MCScore+a.EssayScore, a.MCMax+a.EssayMax)
	}
	var statuses []string
	for i := range d.Answers {
		ans := &d.Answers[i]
		var by *string
		if ans.RevisedBy != nil {
			if name, ok := d.RevisedName[*ans.RevisedBy]; ok {
				by = &name
			}
		}
		out.Answers[i] = model.NewLiteracyAnswerResponse(ans, by)
		if ans.QType == model.LiteracyEssay {
			statuses = append(statuses, ans.Status())
		}
	}
	out.ReviewStatus = model.ReviewStatus(statuses)
	return out
}

func (h *LiteracyHandler) Attempt(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "attempt_id")
	if err := errs.Err(); err != nil {
		return err
	}
	d, canRevise, err := h.svc.View(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return literacyError(err)
	}
	out := attemptResponse(d)
	out.CanRevise = canRevise
	return c.JSON(http.StatusOK, out)
}

// parseRevision reads {score, reason}. The score must be a JSON integer;
// its range and the reason's length are the service's PRD checks.
func parseRevision(errs *utils.Errors, raw any) (int, string) {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return 0, ""
	}
	var score int
	switch v := obj["score"].(type) {
	case nil:
		if _, present := obj["score"]; !present {
			errs.Add("missing", []any{"body", "score"}, "Field required", obj, nil)
		} else {
			errs.Add("int_type", []any{"body", "score"}, "Input should be a valid integer", v, nil)
		}
	case json.Number:
		n, err := strconv.Atoi(v.String())
		if err != nil {
			errs.Add("int_type", []any{"body", "score"}, "Input should be a valid integer", v, nil)
		}
		score = n
	default:
		errs.Add("int_type", []any{"body", "score"}, "Input should be a valid integer", v, nil)
	}
	reason, _ := errs.Str(obj, body, "reason", utils.StrRule{Field: required})
	if reason == nil {
		return score, ""
	}
	return score, *reason
}

func (h *LiteracyHandler) Revise(c echo.Context) error {
	var errs utils.Errors
	attemptID := pathUUID(c, &errs, "attempt_id")
	answerID := pathUUID(c, &errs, "answer_id")
	score, reason := parseRevision(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	d, err := h.svc.Revise(c.Request().Context(), middleware.CurrentUser(c), attemptID, answerID, score, reason)
	if err != nil {
		return literacyError(err)
	}
	return c.JSON(http.StatusOK, attemptResponse(d))
}

func (h *LiteracyHandler) Restore(c echo.Context) error {
	var errs utils.Errors
	attemptID := pathUUID(c, &errs, "attempt_id")
	answerID := pathUUID(c, &errs, "answer_id")
	if err := errs.Err(); err != nil {
		return err
	}
	d, err := h.svc.Restore(c.Request().Context(), middleware.CurrentUser(c), attemptID, answerID)
	if err != nil {
		return literacyError(err)
	}
	return c.JSON(http.StatusOK, attemptResponse(d))
}

func gradersResponse(rows []repository.LiteracyGraderRow) []model.LiteracyGraderResponse {
	out := make([]model.LiteracyGraderResponse, len(rows))
	for i, r := range rows {
		out[i] = model.LiteracyGraderResponse{UserID: r.UserID, FullName: r.FullName, Email: r.Email,
			AddedAt: utils.PyTime{Time: r.AddedAt}}
	}
	return out
}

func (h *LiteracyHandler) Graders(c echo.Context) error {
	rows, err := h.svc.Graders(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, gradersResponse(rows))
}

// parseGraders reads {user_ids: [uuid, ...]}.
func parseGraders(errs *utils.Errors, raw any) []uuid.UUID {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return nil
	}
	items, ok := errs.List(obj, body, "user_ids", required, 500)
	if !ok {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(items))
	for i, it := range items {
		s, isStr := it.(string)
		if !isStr {
			errs.Add("uuid_type", []any{"body", "user_ids", i}, "UUID input should be a string, bytes or UUID object", it, nil)
			continue
		}
		if id, ok := errs.ParseUUID([]any{"body", "user_ids", i}, s); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

func (h *LiteracyHandler) SetGraders(c echo.Context) error {
	var errs utils.Errors
	ids := parseGraders(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	rows, err := h.svc.SetGraders(c.Request().Context(), middleware.CurrentUser(c), ids)
	if err != nil {
		return literacyError(err)
	}
	return c.JSON(http.StatusOK, gradersResponse(rows))
}

func (h *LiteracyHandler) TeacherDashboard(c echo.Context) error {
	d, err := h.dashboard.Dashboard(c.Request().Context(), middleware.CurrentUser(c))
	if err != nil {
		return err
	}
	out := model.TeacherDashboardResponse{
		Classes: d.Classes, ClassesByState: d.ByState, Students: d.Students, ChatsToday: d.ChatsToday,
		LiteracyAverage: d.LiteracyAverage, LiteracyCount: d.LiteracyCount,
		MyClasses:   make([]model.DashboardClassResponse, len(d.TopClasses)),
		RecentChats: make([]model.DashboardChatResponse, len(d.RecentChats)),
	}
	for i, k := range d.TopClasses {
		out.MyClasses[i] = model.DashboardClassResponse{ID: k.ID, Name: k.Name, Description: k.Description,
			State: k.State, Tasks: k.Tasks, Students: k.Students}
	}
	for i, r := range d.RecentChats {
		out.RecentChats[i] = model.DashboardChatResponse{SessionID: r.SessionID, StudentName: r.StudentName,
			TaskTitle: r.TaskTitle, ClassName: r.ClassName, At: utils.PyTime{Time: r.At}}
	}
	return c.JSON(http.StatusOK, out)
}
