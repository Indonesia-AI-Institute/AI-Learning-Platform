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

// ChatReviewHandler serves the Chats tab, the chat review modal and the
// teacher's revision (PRD T-12..T-14, I-5..I-10, WP-6).
type ChatReviewHandler struct{ svc *service.ChatReviewService }

func NewChatReviewHandler(svc *service.ChatReviewService) *ChatReviewHandler {
	return &ChatReviewHandler{svc: svc}
}

// List is GET /classes/:class_id/chats?search=&task_id=&classifier=&skip=&limit=.
func (h *ChatReviewHandler) List(c echo.Context) error {
	var errs utils.Errors
	classID := pathUUID(c, &errs, "class_id")
	skip := errs.QueryInt("skip", query(c, "skip"), utils.IntRule{Default: 0, Min: utils.Bound(0)})
	limit := errs.QueryInt("limit", query(c, "limit"), utils.IntRule{Default: 20, Min: utils.Bound(1), Max: utils.Bound(100)})
	f := repository.ChatFilter{Skip: skip, Limit: limit}
	if v := query(c, "search"); v != nil {
		f.Search = *v
	}
	if v := query(c, "task_id"); v != nil && *v != "" {
		id, ok := errs.ParseUUID([]any{"query", "task_id"}, *v)
		if ok {
			f.TaskID = &id
		}
	}
	if v := query(c, "classifier"); v != nil && *v != "" && *v != "all" {
		if *v != "ai" && *v != "teacher" {
			errs.Add("enum", []any{"query", "classifier"}, "Input should be 'all', 'ai' or 'teacher'", *v,
				map[string]any{"expected": "'all', 'ai' or 'teacher'"})
		}
		f.Classifier = *v
	}
	if err := errs.Err(); err != nil {
		return err
	}
	rows, total, err := h.svc.Chats(c.Request().Context(), middleware.CurrentUser(c), classID, f)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	out := model.ChatListResponse{Items: make([]model.ChatListItemResponse, len(rows)), Total: total, Skip: skip, Limit: limit}
	for i := range rows {
		r := &rows[i]
		classifier := "AI"
		if r.Revised {
			classifier = "Teacher"
		}
		out.Items[i] = model.ChatListItemResponse{ChatID: r.ChatID, StudentID: r.StudentID, StudentName: r.StudentName,
			IDNumber: r.IDNumber, TaskID: r.TaskID, TaskTitle: r.TaskTitle, Prompts: r.Prompts, Level: r.Level,
			Classifier: classifier, AIStatus: r.AIStatus.Shown(), LastActive: utils.PyTime{Time: r.LastActive}}
	}
	return c.JSON(http.StatusOK, out)
}

// Review is GET /chats/:chat_id/review.
func (h *ChatReviewHandler) Review(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "chat_id")
	if err := errs.Err(); err != nil {
		return err
	}
	r, err := h.svc.Review(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, chatReviewResponse(r))
}

// Revise is PUT /chats/:chat_id/revision {level, reason}.
func (h *ChatReviewHandler) Revise(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "chat_id")
	var level, reason string
	if obj, ok := errs.BodyObject(middleware.Body(c)); ok {
		if v, _ := errs.Str(obj, body, "level", utils.StrRule{Field: required}); v != nil {
			level = *v
		}
		if v, _ := errs.Str(obj, body, "reason", utils.StrRule{Field: required}); v != nil {
			reason = *v
		}
	}
	if err := errs.Err(); err != nil {
		return err
	}
	r, err := h.svc.Revise(c.Request().Context(), middleware.CurrentUser(c), id, level, reason)
	if err != nil {
		if ve, ok := service.IsValueError(err); ok && ve.Msg != service.MsgNoChat {
			return utils.NewHTTPError(http.StatusBadRequest, ve.Msg)
		}
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, chatReviewResponse(r))
}

func chatReviewResponse(r *repository.ChatReview) model.ChatReviewResponse {
	ch := &r.Chat
	out := model.ChatReviewResponse{
		ChatID:     ch.ID,
		Student:    model.ChatReviewStudent{ID: ch.StudentID, Name: r.StudentName, IDNumber: r.IDNumber},
		Task:       model.ChatReviewTask{ID: ch.TaskID, Title: r.TaskTitle},
		LastActive: utils.PyTime{Time: r.LastActive},
		Prompts:    r.Prompts,
		Messages:   make([]model.ChatReviewMessage, len(r.Messages)),
		AI:         model.ChatAIClassification{Status: ch.AIStatus.Shown(), At: utils.PyTimePtr(ch.AIAt)},
		Classifier: ch.Classifier(),
	}
	if ch.AIStatus == model.ICAPReady || ch.AILevel != nil {
		out.AI.Level, out.AI.Reason = ch.AILevel, ch.AIReason
	}
	for i := range r.Messages {
		m := &r.Messages[i]
		out.Messages[i] = model.ChatReviewMessage{Role: m.Role.APIValue(), Content: m.Content, CreatedAt: utils.PyTime{Time: m.CreatedAt},
			Sources: m.Sources}
		for _, id := range r.Images[m.ID] {
			out.Messages[i].Images = append(out.Messages[i].Images, service.ChatImageURL(id))
		}
	}
	if ch.TeacherLevel != nil {
		out.Revision = &model.ChatTeacherRevision{Level: *ch.TeacherLevel, Reason: deref(ch.TeacherReason),
			RevisedByName: r.RevisedByName, RevisedAt: utils.PyTimePtr(ch.RevisedAt)}
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
