package handler

import (
	"context"
	"errors"
	"io"
	"net/http"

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
}

func NewChatHandler(sessions *service.SessionService, conv *service.ConversationService) *ChatHandler {
	return &ChatHandler{sessions: sessions, conv: conv}
}

// llmError maps a failure to start a reply. The Python backend raised
// these inside an already-started 200 stream (or as a bare 500); here they
// are ordinary HTTP errors because nothing has been sent yet.
func llmError(err error) error {
	if b, ok := llm.IsBanned(err); ok {
		return utils.NewHTTPError(http.StatusBadRequest, b.Error())
	}
	if ve, ok := service.IsValueError(err); ok {
		return utils.NewHTTPError(http.StatusNotFound, ve.Msg)
	}
	if pe, ok := service.IsPermissionError(err); ok {
		return utils.NewHTTPError(http.StatusForbidden, pe.Msg)
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	log.Error().Err(err).Msg("chat.llm_failed")
	return utils.NewHTTPError(http.StatusBadGateway, "The AI tutor is unavailable right now. Please try again.")
}

// sse writes the response stream: "data: <token>\n\n" per token, then
// "data: [DONE]\n\n", the Python sse_stream_wrapper format. Tokens go out
// raw, so one containing a newline spans lines, as in Python. The status
// line is only sent with the first token, so a failure before that is
// still an HTTP error; a failure after it drops the connection, which the
// client sees as a broken stream rather than a clean end.
type sse struct {
	c       echo.Context
	started bool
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

func (s *sse) write(data string) error {
	s.start()
	if _, err := io.WriteString(s.c.Response(), "data: "+data+"\n\n"); err != nil {
		return err
	}
	s.c.Response().Flush()
	return nil
}

func (s *sse) finish(err error) error {
	if err == nil {
		return s.write("[DONE]")
	}
	if !s.started {
		return llmError(err)
	}
	if !errors.Is(err, context.Canceled) {
		log.Error().Err(err).Msg("chat.stream_failed")
	}
	panic(http.ErrAbortHandler)
}

// pipe relays a stateless stream's tokens.
func pipe(stream llm.Stream, emit func(string) error) error {
	defer stream.Close()
	for {
		ev, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if ev.Type == "token" {
			if err := emit(ev.Content); err != nil {
				return err
			}
		}
	}
}

// directMessages is the caller's conversation after its optional system
// prompt; the tutor's own prompt is added in front by the agent.
func directMessages(req chatRequest) []llm.Message {
	var msgs []llm.Message
	if req.SystemPrompt != nil && *req.SystemPrompt != "" {
		msgs = append(msgs, llm.Message{Role: "system", Content: *req.SystemPrompt})
	}
	return append(msgs, req.Messages...)
}

func (h *ChatHandler) DirectStream(c echo.Context) error {
	var errs utils.Errors
	req := parseChatRequest(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	stream, err := h.conv.DirectStream(c.Request().Context(), directMessages(req))
	if err != nil {
		return llmError(err)
	}
	out := &sse{c: c}
	return out.finish(pipe(stream, out.write))
}

func (h *ChatHandler) DirectGenerate(c echo.Context) error {
	var errs utils.Errors
	req := parseChatRequest(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	resp, err := h.conv.DirectGenerate(c.Request().Context(), directMessages(req))
	if err != nil {
		return llmError(err)
	}
	text := ""
	if resp.Content != nil {
		text = *resp.Content
	}
	return c.JSON(http.StatusOK, model.ChatResponse{ResponseText: text})
}

func chatViewResponse(v *service.ChatView) model.ChatSessionResponse {
	return model.NewChatSessionResponse(v.Chat, v.Task, v.Status, v.ReadOnlyReason, v.ReadOnlyNote, &v.EndsAt)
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
	v, err := h.sessions.View(c.Request().Context(), middleware.CurrentUser(c), id)
	if err != nil {
		return serviceError(err, http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, chatViewResponse(v))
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

// StreamSession sends the last message of the request to the session's
// tutor and streams the reply. Only that message is used: the context is
// the session's stored history.
func (h *ChatHandler) StreamSession(c echo.Context) error {
	var errs utils.Errors
	id := pathUUID(c, &errs, "session_id")
	req := parseChatRequest(&errs, middleware.Body(c))
	if err := errs.Err(); err != nil {
		return err
	}
	if len(req.Messages) == 0 {
		return utils.NewHTTPError(http.StatusBadRequest, "No message provided")
	}
	ctx := c.Request().Context()
	content := req.Messages[len(req.Messages)-1].Content
	stream, err := h.conv.StartSessionStream(ctx, middleware.CurrentUser(c), id, "direct_tutor", content, req.SystemPrompt)
	if err != nil {
		return llmError(err)
	}
	out := &sse{c: c}
	return out.finish(stream.Run(ctx, out.write))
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
	return c.JSON(http.StatusOK, model.NewChatHistoryResponse(id, msgs))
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
	return c.JSON(http.StatusOK, model.NewChatHistoryResponse(id, msgs))
}
