package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

type ChatHandler struct {
	sessions *service.SessionService
	conv     *service.ConversationService
	images   *service.ChatImageService
}

func NewChatHandler(sessions *service.SessionService, conv *service.ConversationService, images *service.ChatImageService) *ChatHandler {
	return &ChatHandler{sessions: sessions, conv: conv, images: images}
}

// imageURLs is each message's image URLs in the chat.
func (h *ChatHandler) imageURLs(ctx context.Context, sessionID uuid.UUID) (map[uuid.UUID][]string, error) {
	if h.images == nil {
		return nil, nil
	}
	ids, err := h.images.ByMessage(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	return service.ImageURLs(ids), nil
}

// llmError maps a failure to start a reply: nothing has been streamed yet,
// so it is an ordinary HTTP error. A provider failure or timeout reads as
// the PRD's "The tutor could not reply. Try again." (p.25, p.34).
func llmError(err error) error {
	if b, ok := llm.IsBanned(err); ok {
		return utils.NewHTTPError(http.StatusBadRequest, b.Error())
	}
	if service.IsChatImageRefusal(err) {
		ve, _ := service.IsValueError(err)
		return utils.NewHTTPError(http.StatusBadRequest, ve.Msg)
	}
	if ve, ok := service.IsValueError(err); ok {
		return utils.NewHTTPError(http.StatusNotFound, ve.Msg)
	}
	if pe, ok := service.IsPermissionError(err); ok {
		return utils.NewHTTPError(http.StatusForbidden, pe.Msg)
	}
	if ce, ok := service.IsConflictError(err); ok {
		return utils.NewHTTPError(http.StatusConflict, ce.Msg)
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	if errors.Is(err, service.ErrTutorTimeout) {
		log.Warn().Msg("chat.llm_timeout")
		return utils.NewHTTPError(http.StatusGatewayTimeout, service.MsgTutorFailed)
	}
	log.Error().Err(err).Msg("chat.llm_failed")
	return utils.NewHTTPError(http.StatusBadGateway, service.MsgTutorFailed)
}

// sse writes a reply as server-sent events, each one JSON so a token's
// spaces and newlines arrive intact: {"t": token} per token, then
// {"sources": [...]} when the tutor used the web (D-035), then
// {"done": true}. A failure after the first token is sent as
// {"error": "The tutor could not reply. Try again."} and ends the stream
// (PRD p.25 "Failures"). The status line goes out with the first event, so
// a failure before that is still an HTTP error.
type sse struct {
	c       echo.Context
	started bool
}

type sseEvent struct {
	Token   string        `json:"t,omitempty"`
	Sources model.Sources `json:"sources,omitempty"`
	Done    bool          `json:"done,omitempty"`
	Error   string        `json:"error,omitempty"`
}

func (s *sse) start() {
	if s.started {
		return
	}
	s.started = true
	h := s.c.Response().Header()
	h.Set(echo.HeaderContentType, "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	s.c.Response().WriteHeader(http.StatusOK)
}

func (s *sse) send(ev sseEvent) error {
	s.start()
	b, _ := json.Marshal(ev) // strings and a bool always marshal
	if _, err := io.WriteString(s.c.Response(), "data: "+string(b)+"\n\n"); err != nil {
		return err
	}
	s.c.Response().Flush()
	return nil
}

func (s *sse) token(t string) error { return s.send(sseEvent{Token: t}) }

// run streams the reply, then its sources, then "done".
func (s *sse) run(ctx context.Context, stream *service.SessionStream) error {
	err := stream.Run(ctx, s.token)
	if src := stream.Sources(); err == nil && len(src) > 0 {
		if werr := s.send(sseEvent{Sources: src}); werr != nil {
			panic(http.ErrAbortHandler)
		}
	}
	return s.finish(err)
}

func (s *sse) finish(err error) error {
	if err == nil {
		return s.send(sseEvent{Done: true})
	}
	if !s.started {
		return llmError(err)
	}
	if errors.Is(err, context.Canceled) {
		// The student left or pressed Stop: nobody is listening.
		panic(http.ErrAbortHandler)
	}
	log.Error().Err(err).Msg("chat.stream_failed")
	if werr := s.send(sseEvent{Error: service.MsgTutorFailed}); werr != nil {
		panic(http.ErrAbortHandler)
	}
	return nil
}

func chatViewResponse(v *service.ChatView) model.ChatSessionResponse {
	r := model.NewChatSessionResponse(v.Chat, v.Task, v.Status, v.ReadOnlyReason, v.ReadOnlyNote, &v.EndsAt)
	r.PromptsCount = v.Prompts
	return r
}

// CreateSession is Start chat (SS-2): the student's one chat on the task,
// 201 when it was just created, 200 when it already existed.
func (h *ChatHandler) CreateSession(c echo.Context) error {
	var errs utils.Errors
	taskID := pathUUID(c, &errs, "task_id")
	if err := errs.Err(); err != nil {
		return err
	}
	v, created, err := h.sessions.Start(c.Request().Context(), middleware.CurrentUser(c), taskID)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	return c.JSON(status, chatViewResponse(v))
}

// MySessions is the student's chats, newest first.
func (h *ChatHandler) MySessions(c echo.Context) error {
	var errs utils.Errors
	skip, limit := skipLimit(c, &errs, 100, false)
	if err := errs.Err(); err != nil {
		return err
	}
	vs, err := h.sessions.MyChats(c.Request().Context(), middleware.CurrentUser(c), skip, limit)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	out := make([]model.ChatSessionResponse, len(vs))
	for i := range vs {
		out[i] = chatViewResponse(&vs[i])
	}
	return c.JSON(http.StatusOK, out)
}

func (h *ChatHandler) SessionDetail(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "session_id")
	if err := errs.Err(); err != nil {
		return err
	}
	ctx := c.Request().Context()
	v, err := h.sessions.View(ctx, middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	r := chatViewResponse(v)
	r.AcceptsImages = h.images != nil && h.images.Accepts(ctx)
	return c.JSON(http.StatusOK, r)
}

// CompleteSession is Complete task (S-6, SS-4): 404 for a missing chat,
// 400 when the task is Not started or already Completed.
func (h *ChatHandler) CompleteSession(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "session_id")
	if err := errs.Err(); err != nil {
		return err
	}
	v, err := h.sessions.Complete(c.Request().Context(), middleware.CurrentUser(c), id)
	if ve, ok := service.IsValueError(err); ok && ve.Msg != service.MsgNoChat {
		return utils.NewHTTPError(http.StatusBadRequest, ve.Msg)
	}
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, chatViewResponse(v))
}

// StreamSession sends the student's message to the chat's tutor and
// streams the reply. The context is the chat's stored history.
func (h *ChatHandler) StreamSession(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "session_id")
	req := parseSendRequest(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	ctx := c.Request().Context()
	stream, err := h.conv.StartSessionStream(ctx, middleware.CurrentUser(c), id, req.Content, req.ImageIDs)
	if err != nil {
		return llmError(err)
	}
	return (&sse{c: c}).run(ctx, stream)
}

// RetrySession asks the tutor again for the message already stored, after
// a reply failed (PRD p.25 Retry, D-031 Q-3): 409 when the last message is
// a finished reply.
func (h *ChatHandler) RetrySession(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "session_id")
	if err := errs.Err(); err != nil {
		return err
	}
	ctx := c.Request().Context()
	stream, err := h.conv.RetrySessionStream(ctx, middleware.CurrentUser(c), id)
	if err != nil {
		return llmError(err)
	}
	return (&sse{c: c}).run(ctx, stream)
}

func (h *ChatHandler) History(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "session_id")
	if err := errs.Err(); err != nil {
		return err
	}
	ctx := c.Request().Context()
	if _, err := h.sessions.Detail(ctx, middleware.CurrentUser(c), id); err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	msgs, err := h.conv.History(ctx, id)
	if err != nil {
		return err
	}
	imgs, err := h.imageURLs(ctx, id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, model.NewChatHistoryResponse(id, msgs, imgs))
}

// TeacherStudentSessions lists a student's sessions in the caller's own
// classes.
func (h *ChatHandler) TeacherStudentSessions(c echo.Context) error {
	var errs utils.Errors
	studentID := pathUUID(c, &errs, "student_id")
	var taskID *uuid.UUID
	if raw := query(c, "task_id"); raw != nil {
		if id, ok := errs.ParseUUID([]any{"query", "task_id"}, *raw); ok {
			taskID = &id
		}
	}
	skip, limit := skipLimit(c, &errs, 100, false)
	if err := errs.Err(); err != nil {
		return err
	}
	ctx := c.Request().Context()
	ss, err := h.sessions.ListForTeacher(ctx, middleware.CurrentUser(c), studentID, taskID, skip, limit)
	if err != nil {
		return err
	}
	statuses, err := h.sessions.Statuses(ctx, ss)
	if err != nil {
		return err
	}
	out := make([]model.TeacherSessionItem, len(ss))
	for i, s := range ss {
		var taskTitle *string
		if s.Task != nil {
			taskTitle = &s.Task.Title
		}
		out[i] = model.TeacherSessionItem{
			ID: s.ID.String(), StudentID: s.StudentID.String(), TaskID: s.TaskID.String(),
			TaskTitle: taskTitle, Status: statuses[s.ID],
			CreatedAt: utils.IsoTime{Time: s.CreatedAt}, CompletedAt: utils.IsoTimePtr(s.CompletedAt),
		}
	}
	return c.JSON(http.StatusOK, out)
}

func (h *ChatHandler) TeacherHistory(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "session_id")
	if err := errs.Err(); err != nil {
		return err
	}
	ctx := c.Request().Context()
	s, err := h.sessions.GetForTeacher(ctx, middleware.CurrentUser(c), id)
	if err != nil {
		return err
	}
	if s == nil {
		return utils.NewHTTPError(http.StatusNotFound, "Session not found or access denied.")
	}
	msgs, err := h.conv.History(ctx, id)
	if err != nil {
		return err
	}
	imgs, err := h.imageURLs(ctx, id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, model.NewChatHistoryResponse(id, msgs, imgs))
}

// ChatImageResponse is an uploaded chat image; url is under the API prefix.
type ChatImageResponse struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// UploadImage takes one image for the student's chat as
// multipart/form-data, field "file" (PRD p.24, D-031 Q-1).
func (h *ChatHandler) UploadImage(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "session_id")
	if err := errs.Err(); err != nil {
		return err
	}
	req := c.Request()
	req.Body = http.MaxBytesReader(c.Response(), req.Body, service.MaxChatImageSize+(1<<20))
	fh, err := c.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return utils.NewHTTPError(http.StatusRequestEntityTooLarge, service.MsgChatImageSize)
		}
		errs.Add("missing", []any{"body", "file"}, "Field required", nil, nil)
		return errs.Err()
	}
	if fh.Size > service.MaxChatImageSize {
		return utils.NewHTTPError(http.StatusRequestEntityTooLarge, service.MsgChatImageSize)
	}
	// The body limit is below what a form keeps in memory: this cannot fail.
	f, _ := fh.Open()
	defer f.Close()
	img, err := h.images.Upload(req.Context(), middleware.CurrentUser(c), id, fh.Size, f)
	if err != nil {
		return llmError(err)
	}
	return c.JSON(http.StatusCreated, ChatImageResponse{ID: img.ID.String(), URL: service.ChatImageURL(img.ID)})
}

// Image streams a chat image to whoever may read the chat. An image never
// changes, so the browser may keep it.
func (h *ChatHandler) Image(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "image_id")
	if err := errs.Err(); err != nil {
		return err
	}
	img, obj, err := h.images.Open(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	defer obj.Body.Close()
	hdr := c.Response().Header()
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Cache-Control", "private, max-age=86400, immutable")
	hdr.Set(echo.HeaderContentLength, strconv.FormatInt(obj.Size, 10))
	return c.Stream(http.StatusOK, img.ContentType, obj.Body)
}
