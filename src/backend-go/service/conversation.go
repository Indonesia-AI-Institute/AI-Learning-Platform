package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/agent"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

const (
	// The context window is estimated at 4 characters per token, keeping
	// the newest messages that fit in 12000 tokens minus 2000 reserved for
	// the reply.
	contextMaxTokens     = 12000
	contextReserveTokens = 2000
	// Streamed text is saved every 20 characters, so a reload mid-answer
	// shows most of it.
	flushChars = 20
)

const (
	// summaryReserveTokens is the room kept for the summary of the turns
	// that no longer fit; summarySlackTokens is how much further back a
	// new summary reaches, so the next turns fit without another one.
	summaryReserveTokens = 600
	summarySlackTokens   = 3000
	maxSummaryChars      = 2000
	summaryIntro         = "Summary of the earlier part of this chat, which is no longer shown in full:\n"
	summaryPrompt        = "You summarise the earlier part of a tutoring chat for the tutor who continues it. " +
		"Keep what the task asks, the student's ideas, reasoning and mistakes, what the tutor has already " +
		"explained or hinted, and any answer the tutor has already given. Write at most 200 words of plain " +
		"sentences, in the language of the chat. Do not address the student."
)

// ReplyTimeout is how long the tutor may take to start a reply, and the
// longest gap between two parts of it (PRD p.34: provider error or
// timeout, 30 s).
const ReplyTimeout = 30 * time.Second

// MsgTutorFailed is shown when the tutor could not reply (PRD p.25, p.34).
const MsgTutorFailed = "The tutor could not reply. Try again."

// ErrTutorTimeout is a reply that did not start, or stalled, within
// ReplyTimeout.
var ErrTutorTimeout = errors.New("tutor reply timed out")

const (
	msgNothingToRetry = "There is nothing to retry."
	msgStillReplying  = "The tutor is still replying."
	// tutorAgent is the base agent every task chat speaks through, with the
	// task's tutor agent's prompt.
	tutorAgent = "direct_tutor"
)

type ConversationService struct {
	events.Hook
	sessions   *SessionService
	history    repository.ChatHistoryRepository
	agents     *agent.Registry
	analytics  *AnalyticsService
	tutors     *TutorAgentService
	images     TutorImageLoader
	multimodal func(context.Context) bool
	// chatImages are the students' own images (D-031 Q-1); nil in tests
	// that do not need them.
	chatImages *ChatImageService
	// summarize writes the summary of turns that no longer fit (D-031 Q-2);
	// nil keeps dropping them.
	summarize Summarizer
	// timeout is ReplyTimeout; tests shorten it.
	timeout time.Duration
	// webSettings and webRunner are the tutor's web tools (D-035); nil
	// gives the tutor none.
	webSettings func(context.Context) (*WebTools, error)
	webRunner   WebRunner
}

// tutorTurn is the tutor for one reply: the agent, the task's images and
// the tutor agent's web switches.
type tutorTurn struct {
	ag     agent.Agent
	images []uuid.UUID
	web    webSwitch
	// classID is the task's class, for the chat's analytics events; nil
	// when the task was not read.
	classID *uuid.UUID
}

// Summarizer asks the Chat model for a reply to msgs, for the summary of a
// long chat's oldest turns.
type Summarizer func(ctx context.Context, msgs []llm.Message) (string, error)

// SetChatImages lets students attach images and the tutor see them (PRD
// p.24, D-031 Q-1).
func (c *ConversationService) SetChatImages(ci *ChatImageService) { c.chatImages = ci }

// SetSummarizer turns on summaries of the turns that no longer fit the
// context (PRD p.35, D-031 Q-2).
func (c *ConversationService) SetSummarizer(f Summarizer) { c.summarize = f }

// withImageNotes writes a message's images as "[Image]" for a reader that
// cannot see them (a text-only model, the ICAP classifier).
func withImageNotes(content string, n int) string {
	if n <= 0 {
		return content
	}
	notes := strings.TrimSpace(strings.Repeat("[Image] ", n))
	if content == "" {
		return notes
	}
	return content + "\n" + notes
}

// TutorImageLoader reads task images for the tutor (TaskImageService).
type TutorImageLoader interface {
	Load(ctx context.Context, ids []uuid.UUID) []TutorImage
}

// SetTaskImages lets the tutor see the task's images when the Chat model
// accepts images (Admin Settings, PRD P-4; D-012, D-027), read on every
// message. Off, the tutor still gets the instructions' text, with each
// image named by its caption.
func (c *ConversationService) SetTaskImages(loader TutorImageLoader, multimodal func(context.Context) bool) {
	c.images, c.multimodal = loader, multimodal
}

// tutorImages is the task's images as the model receives them, or nil when
// the model cannot take images.
func (c *ConversationService) tutorImages(ctx context.Context, ids []uuid.UUID) []llm.Image {
	if c.images == nil || len(ids) == 0 || c.multimodal == nil || !c.multimodal(ctx) {
		return nil
	}
	var out []llm.Image
	for _, img := range c.images.Load(ctx, ids) {
		out = append(out, llm.Image{ContentType: img.ContentType, Data: img.Data})
	}
	return out
}

// withImages attaches the task's images to the first student turn left in
// the context, so they go with every request (models keep no state) and
// sit where both OpenAI and Anthropic accept images: in a user message.
func withImages(msgs []llm.Message, imgs []llm.Image) []llm.Message {
	if len(imgs) == 0 {
		return msgs
	}
	for i := range msgs {
		if msgs[i].Role == "user" {
			out := append([]llm.Message(nil), msgs...)
			out[i].Images = append(append([]llm.Image(nil), imgs...), out[i].Images...)
			return out
		}
	}
	return msgs
}

func NewConversationService(sessions *SessionService, history repository.ChatHistoryRepository, agents *agent.Registry,
	analytics *AnalyticsService, tutors *TutorAgentService) *ConversationService {
	return &ConversationService{sessions: sessions, history: history, agents: agents,
		analytics: analytics, tutors: tutors, timeout: ReplyTimeout}
}

// taskAgent is the tutor for a session's chat: the base agent speaking with
// the prompt of the task's tutor agent (or the default agent's). With no
// tutor agent at all, the base agent keeps its own YAML prompt. It also
// returns the images the task's instructions show, in their order.
func (c *ConversationService) taskAgent(ctx context.Context, user *model.User, sess *model.ChatSession,
	base agent.Agent) (*tutorTurn, error) {
	prompted, ok := base.(agent.Prompted)
	if !ok || c.tutors == nil {
		return &tutorTurn{ag: base}, nil
	}
	task, err := c.sessions.tasks.Get(ctx, sess.TaskID)
	if err != nil || task == nil {
		return &tutorTurn{ag: base}, err
	}
	tutor, err := c.tutors.Resolve(ctx, &task.AgentID)
	if err != nil || tutor == nil {
		return &tutorTurn{ag: base, classID: events.ID(task.ClassID)}, err
	}
	class, err := c.sessions.classes.Get(ctx, task.ClassID)
	if err != nil {
		return nil, err
	}
	// The prompt takes the instructions as text (PRD p.26); the images
	// travel separately, when the model can see them.
	var images []uuid.UUID
	pc := PromptContext{TaskTitle: task.Title, StudentName: user.FullName}
	if task.Description != nil {
		text, ids := InstructionsText(*task.Description)
		pc.TaskInstructions, images = &text, ids
	}
	if class != nil {
		pc.ClassName = class.Name
	}
	return &tutorTurn{ag: prompted.WithPrompt(AssemblePrompt(tutor, pc)), images: images,
		web: webSwitch{search: tutor.WebSearch, fetch: tutor.WebFetch}, classID: events.ID(task.ClassID)}, nil
}

// trimContext keeps the newest messages whose estimated size fits.
func trimContext(msgs []llm.Message) []llm.Message {
	return msgs[keepFrom(msgs, contextMaxTokens-contextReserveTokens):]
}

func (c *ConversationService) addMessage(ctx context.Context, m *model.ChatHistory) error {
	last, err := c.history.LastMessageIndex(ctx, m.SessionID)
	if err != nil {
		return err
	}
	idx := last + 1
	m.ID, m.MessageIndex = uuid.New(), &idx
	return c.history.Create(ctx, m)
}

// buildContext is the session's conversation (aborted replies left out)
// as the tutor receives it. When it does not fit the context window, the
// oldest turns are replaced by a summary (PRD p.35, D-031 Q-2), stored on
// the chat and reused until more turns fall out; without a summary they
// are dropped. A student's images go with their message when the Chat
// model accepts images, else as "[Image]". The tutor's own prompt is
// added in front by the agent (Go rule 4); no caller adds a system
// message (D-031 Q-5).
func (c *ConversationService) buildContext(ctx context.Context, sess *model.ChatSession) ([]llm.Message, error) {
	rows, err := c.history.ListForContext(ctx, sess.ID)
	if err != nil {
		return nil, err
	}
	multimodal := c.multimodal != nil && c.multimodal(ctx)
	var imgs map[uuid.UUID][]uuid.UUID
	if c.chatImages != nil {
		if imgs, err = c.chatImages.ByMessage(ctx, sess.ID); err != nil {
			return nil, err
		}
	}
	turns := make([]llm.Message, len(rows))
	for i, r := range rows {
		content := r.Content
		if !multimodal {
			content = withImageNotes(content, len(imgs[r.ID]))
		}
		turns[i] = llm.Message{Role: r.Role.APIValue(), Content: content}
	}
	summary, start := c.fitContext(ctx, sess, rows, turns)
	msgs := make([]llm.Message, 0, len(rows)-start+1)
	if summary != "" {
		msgs = append(msgs, llm.Message{Role: "system", Content: summaryIntro + summary})
	}
	for i := start; i < len(rows); i++ {
		m := turns[i]
		if ids := imgs[rows[i].ID]; multimodal && len(ids) > 0 {
			for _, img := range c.chatImages.Load(ctx, ids) {
				m.Images = append(m.Images, llm.Image{ContentType: img.ContentType, Data: img.Data})
			}
		}
		msgs = append(msgs, m)
	}
	return msgs, nil
}

func tokensOf(msgs []llm.Message) int {
	n := 0
	for _, m := range msgs {
		n += max(1, utf8.RuneCountInString(m.Content)/4)
	}
	return n
}

// keepFrom is the first of the newest messages that fit in budget tokens.
func keepFrom(msgs []llm.Message, budget int) int {
	total, start := 0, len(msgs)
	for i := len(msgs) - 1; i >= 0; i-- {
		tokens := max(1, utf8.RuneCountInString(msgs[i].Content)/4)
		if total+tokens > budget {
			break
		}
		total += tokens
		start = i
	}
	return start
}

// fitContext picks the summary and the first turn sent in full.
func (c *ConversationService) fitContext(ctx context.Context, sess *model.ChatSession, rows []model.ChatHistory, turns []llm.Message) (string, int) {
	budget := contextMaxTokens - contextReserveTokens
	if tokensOf(turns) <= budget {
		return "", 0
	}
	// The stored summary still serves while the turns after it fit.
	prev, from := "", 0
	if sess.ContextSummary != nil && sess.ContextSummaryUntil != nil {
		prev = *sess.ContextSummary
		for from < len(rows) && *rows[from].MessageIndex <= *sess.ContextSummaryUntil {
			from++
		}
		if tokensOf(turns[from:]) <= budget-summaryReserveTokens {
			return prev, from
		}
	}
	start := max(keepFrom(turns, budget-summaryReserveTokens-summarySlackTokens), from)
	if c.summarize == nil || start == from {
		return "", keepFrom(turns, budget)
	}
	text, err := c.summarizeTurns(ctx, prev, rows[from:start], turns[from:start])
	if err != nil {
		log.Warn().Err(err).Str("session_id", sess.ID.String()).Msg("conversation.summary_failed")
		return "", keepFrom(turns, budget)
	}
	until := *rows[start-1].MessageIndex
	if err := c.sessions.SaveContextSummary(context.WithoutCancel(ctx), sess.ID, text, until); err != nil {
		log.Error().Err(err).Msg("conversation.summary_save_failed")
	}
	sess.ContextSummary, sess.ContextSummaryUntil = &text, &until
	return text, start
}

// summarizeTurns asks the Chat model to fold the turns into the summary so
// far.
func (c *ConversationService) summarizeTurns(ctx context.Context, prev string, rows []model.ChatHistory, turns []llm.Message) (string, error) {
	var b strings.Builder
	if prev != "" {
		b.WriteString("Summary so far:\n" + prev + "\n\nWhat followed:\n")
	}
	for i := range rows {
		who := "Tutor"
		if rows[i].Role == model.MessageRoleUser {
			who = "Student"
		}
		b.WriteString(who + ": " + turns[i].Content + "\n\n")
	}
	sctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	text, err := c.summarize(sctx, []llm.Message{
		{Role: "system", Content: summaryPrompt},
		{Role: "user", Content: b.String()},
	})
	if err != nil {
		return "", err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("empty summary")
	}
	if r := []rune(text); len(r) > maxSummaryChars {
		text = string(r[:maxSummaryChars])
	}
	return text, nil
}

// SessionStream is an accepted chat turn whose reply is being streamed.
type SessionStream struct {
	c           *ConversationService
	stream      llm.Stream
	release     context.CancelFunc
	assistantID uuid.UUID
	started     time.Time
	// sources are the web pages the tool rounds brought in (D-035), sent
	// before "done" and saved with the reply; extra is the rounds' usage.
	sources model.Sources
	extra   llm.Usage
	// sess and turn name the chat in the reply's analytics events.
	sess *model.ChatSession
	turn *tutorTurn
}

// Sources are the reply's web sources; nil when it used none.
func (s *SessionStream) Sources() model.Sources { return s.sources }

// StartSessionStream records the student's message and opens the tutor's
// reply stream. The chat is classified once, as a whole, after it is
// completed (ICAP, WP-6), never per message (D-003). Everything that
// can fail before the stream opens fails here, so the caller can still
// answer with an HTTP error instead of a broken stream.
func (c *ConversationService) StartSessionStream(ctx context.Context, user *model.User, sessionID uuid.UUID,
	content string, imageIDs []uuid.UUID) (*SessionStream, error) {
	sess, tt, err := c.turn(ctx, user, sessionID)
	if err != nil {
		return nil, err
	}
	if len(imageIDs) > 0 {
		if c.chatImages == nil {
			return nil, valueErr(MsgNoChatImages)
		}
		if err := c.chatImages.Check(ctx, sess.ID, imageIDs); err != nil {
			return nil, err
		}
	}
	// Writes from here on must not be cut short by the client leaving.
	db := context.WithoutCancel(ctx)
	userID := user.ID
	userMsg := &model.ChatHistory{SessionID: sess.ID, UserID: &userID, Role: model.MessageRoleUser,
		Content: content, Status: model.MessageCompleted}
	if err := c.addMessage(db, userMsg); err != nil {
		return nil, err
	}
	if len(imageIDs) > 0 {
		if err := c.chatImages.Attach(db, sess.ID, userMsg.ID, imageIDs); err != nil {
			return nil, err
		}
	}
	c.Emit(ctx, chatEvent(events.MessageSent, sess, tt, events.Props{
		"length_bucket": events.LengthBucket(utf8.RuneCountInString(content)), "has_image": len(imageIDs) > 0}))
	return c.reply(ctx, sess, tt)
}

// chatEvent is an event of a chat turn: the chat's task and class.
func chatEvent(name string, sess *model.ChatSession, tt *tutorTurn, p events.Props) events.Event {
	e := events.Event{Name: name, TaskID: events.ID(sess.TaskID), Properties: p}
	if tt != nil {
		e.ClassID = tt.classID
	}
	return e
}

// replyEnded records a tutor reply that did not complete: stopped when
// the student left (the request's context ended), else failed.
func (c *ConversationService) replyEnded(ctx context.Context, sess *model.ChatSession, tt *tutorTurn, provider string, err error, clientGone bool) {
	name, code := events.TutorReplyFailed, events.ReplyProviderError
	switch {
	case clientGone || ctx.Err() != nil:
		name, code = events.TutorReplyStopped, events.ReplyClientGone
	case errors.Is(err, ErrTutorTimeout):
		code = events.ReplyTimeout
	}
	p := events.Props{"error_code": code}
	if provider != "" {
		p["provider_type"] = provider
	}
	c.Emit(ctx, chatEvent(name, sess, tt, p))
}

// RetrySessionStream asks the tutor again for the message already stored,
// after a reply failed or was stopped (PRD p.25 "Failures": the student's
// message is kept; D-031 Q-3). Nothing is stored twice; the failed reply
// stays out of the context, as every aborted reply does.
func (c *ConversationService) RetrySessionStream(ctx context.Context, user *model.User, sessionID uuid.UUID) (*SessionStream, error) {
	sess, tt, err := c.turn(ctx, user, sessionID)
	if err != nil {
		return nil, err
	}
	last, err := c.history.LastMessage(ctx, sess.ID)
	if err != nil {
		return nil, err
	}
	switch {
	case last == nil:
		return nil, conflictErr(msgNothingToRetry)
	case last.Role == model.MessageRoleUser:
	case last.Status == model.MessageAborted:
	case last.Status == model.MessageStreaming:
		return nil, conflictErr(msgStillReplying)
	default:
		return nil, conflictErr(msgNothingToRetry)
	}
	return c.reply(ctx, sess, tt)
}

// turn checks the student may write in the chat now and resolves its tutor.
func (c *ConversationService) turn(ctx context.Context, user *model.User, sessionID uuid.UUID) (*model.ChatSession, *tutorTurn, error) {
	sess, err := c.sessions.Detail(ctx, user, sessionID)
	if err != nil {
		return nil, nil, err
	}
	if err := c.sessions.CanSend(ctx, user, sess); err != nil {
		return nil, nil, err
	}
	ag, err := c.agents.Get(tutorAgent)
	if err != nil {
		return nil, nil, err
	}
	tt, err := c.taskAgent(ctx, user, sess, ag)
	if err != nil {
		return nil, nil, err
	}
	return sess, tt, nil
}

// reply opens the tutor's reply to the stored conversation: an assistant
// row in "streaming" state, then the provider's stream. The provider must
// accept within the timeout.
func (c *ConversationService) reply(ctx context.Context, sess *model.ChatSession, tt *tutorTurn) (*SessionStream, error) {
	db := context.WithoutCancel(ctx)
	msgs, err := c.buildContext(db, sess)
	if err != nil {
		return nil, err
	}
	msgs = withImages(msgs, c.tutorImages(db, tt.images))
	assistant := &model.ChatHistory{SessionID: sess.ID, Role: model.MessageRoleAssistant, Status: model.MessageStreaming}
	if err := c.addMessage(db, assistant); err != nil {
		return nil, err
	}

	started := time.Now()
	// The web tools' rounds come first (D-035); the reply's own limit
	// counts from their end.
	var tools toolOutcome
	if w := c.toolsFor(db, tt.web); w != nil {
		if tu, ok := tt.ag.(agent.ToolUser); ok {
			tools = c.useTools(ctx, tu, msgs, w)
			if ctx.Err() != nil {
				c.abort(db, assistant.ID)
				c.replyEnded(ctx, sess, tt, "", ctx.Err(), true)
				return nil, ctx.Err()
			}
		}
	}
	out := &SessionStream{c: c, assistantID: assistant.ID, started: started, sources: tools.sources, extra: tools.usage,
		sess: sess, turn: tt}
	if tools.answer != nil {
		out.stream, out.release = &textStream{resp: tools.answer}, func() {}
		return out, nil
	}
	if tools.msgs != nil {
		msgs = tools.msgs
	}
	streamCtx, release := context.WithCancel(ctx)
	timer := time.AfterFunc(c.timeout, release)
	stream, err := tt.ag.OpenStream(streamCtx, msgs)
	timedOut := !timer.Stop()
	if err != nil || timedOut {
		release()
		if stream != nil {
			stream.Close()
		}
		c.abort(db, assistant.ID)
		if timedOut {
			err = ErrTutorTimeout
		}
		c.replyEnded(ctx, sess, tt, "", err, false)
		return nil, err
	}
	out.stream, out.release = stream, release
	return out, nil
}

type recvResult struct {
	ev  llm.Event
	err error
}

// recvWithin is the stream's next event, or ErrTutorTimeout when none
// comes within d. The caller closes the stream after a timeout, which
// ends the pending Recv.
func recvWithin(stream llm.Stream, d time.Duration) (llm.Event, error) {
	ch := make(chan recvResult, 1)
	go func() {
		ev, err := stream.Recv()
		ch <- recvResult{ev, err}
	}()
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case r := <-ch:
		return r.ev, r.err
	case <-t.C:
		return llm.Event{}, ErrTutorTimeout
	}
}

func (c *ConversationService) abort(ctx context.Context, messageID uuid.UUID) {
	if err := c.history.Update(ctx, messageID, map[string]any{"status": model.MessageAborted}); err != nil {
		log.Error().Err(err).Msg("conversation.abort_failed")
	}
}

// Run streams the reply through emit and stores it. If the provider fails
// or emit fails (the client went away), the partial reply is kept but
// marked aborted, so it is left out of later context; the Python backend
// left it in "streaming" state.
func (s *SessionStream) Run(ctx context.Context, emit func(token string) error) error {
	defer s.release()
	defer s.stream.Close()
	db := context.WithoutCancel(ctx)
	h := s.c.history
	var full, buf []byte
	var usage llm.Usage
	var finish *string
	var provider string
	firstToken := -1

	flush := func() {
		if len(buf) == 0 {
			return
		}
		if err := h.AppendContent(db, s.assistantID, string(buf)); err != nil {
			log.Error().Err(err).Msg("conversation.flush_failed")
		}
		buf = buf[:0]
	}
	fail := func(err error, clientGone bool) error {
		flush()
		s.c.abort(db, s.assistantID)
		s.c.replyEnded(ctx, s.sess, s.turn, provider, err, clientGone)
		return err
	}

	for {
		ev, err := recvWithin(s.stream, s.c.timeout)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fail(err, false)
		}
		switch ev.Type {
		case "start":
			provider = ev.Provider
			if err := h.Update(db, s.assistantID, map[string]any{"model_name": ev.Model, "provider_name": ev.Provider}); err != nil {
				return fail(err, false)
			}
		case "token":
			if firstToken < 0 {
				firstToken = int(time.Since(s.started).Milliseconds())
			}
			full = append(full, ev.Content...)
			buf = append(buf, ev.Content...)
			if err := emit(ev.Content); err != nil {
				return fail(err, true)
			}
			if utf8.RuneCount(buf) >= flushChars {
				flush()
			}
		case "done":
			usage, finish = ev.Usage, ev.FinishReason
		}
	}
	flush()
	meta, _ := json.Marshal(map[string]any{"finish_reason": finish})
	metaStr := pyJSONSpacing(meta)
	cols := map[string]any{
		"content":          string(full),
		"status":           model.MessageCompleted,
		"input_tokens":     usage.PromptTokens + s.extra.PromptTokens,
		"output_tokens":    usage.CompletionTokens + s.extra.CompletionTokens,
		"latency_ms":       int(time.Since(s.started).Milliseconds()),
		"message_metadata": metaStr,
	}
	if len(s.sources) > 0 {
		cols["sources"] = s.sources
	}
	if err := h.Update(db, s.assistantID, cols); err != nil {
		return err
	}
	if s.sess != nil {
		total := int(time.Since(s.started).Milliseconds())
		if firstToken < 0 {
			firstToken = total
		}
		s.c.Emit(ctx, chatEvent(events.TutorReplyCompleted, s.sess, s.turn,
			events.Props{"first_token_ms": firstToken, "total_ms": total}))
	}
	return nil
}

// pyJSONSpacing writes a one-key object the way Python's json.dumps does
// ({"k": v}), so metadata rows look the same whichever backend wrote them.
func pyJSONSpacing(b []byte) string {
	s := string(b)
	if len(s) > 2 && s[0] == '{' {
		var m map[string]json.RawMessage
		if json.Unmarshal(b, &m) == nil && len(m) == 1 {
			for k, v := range m {
				key, _ := json.Marshal(k)
				return "{" + string(key) + ": " + string(v) + "}"
			}
		}
	}
	return s
}

// History is every message of a session in order (SS-3: Continue chat
// opens the full history), leaving out replies that failed before they
// said anything.
func (c *ConversationService) History(ctx context.Context, sessionID uuid.UUID) ([]model.ChatHistory, error) {
	rows, err := c.history.ListMessages(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	out := rows[:0]
	for _, r := range rows {
		if r.Status == model.MessageAborted && r.Content == "" {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}
