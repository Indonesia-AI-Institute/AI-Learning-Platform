package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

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
	// historyLimit is how many messages the history endpoints return.
	historyLimit = 50
	// classifyTimeout bounds the background classification call.
	classifyTimeout = 3 * time.Minute
)

type ConversationService struct {
	sessions   *SessionService
	history    repository.ChatHistoryRepository
	agents     *agent.Registry
	classifier *agent.Classifier
	analytics  *AnalyticsService
	tutors     *TutorAgentService
	images     TutorImageLoader
	multimodal bool
}

// TutorImageLoader reads task images for the tutor (TaskImageService).
type TutorImageLoader interface {
	Load(ctx context.Context, ids []uuid.UUID) []TutorImage
}

// SetTaskImages lets the tutor see the task's images when the chat model
// is multimodal (DEFAULT_LLM_MULTIMODAL, D-012). Off, the tutor still gets
// the instructions' text, with each image named by its caption.
func (c *ConversationService) SetTaskImages(loader TutorImageLoader, multimodal bool) {
	c.images, c.multimodal = loader, multimodal
}

// tutorImages is the task's images as the model receives them, or nil when
// the model cannot take images.
func (c *ConversationService) tutorImages(ctx context.Context, ids []uuid.UUID) []llm.Image {
	if !c.multimodal || c.images == nil || len(ids) == 0 {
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
			out[i].Images = imgs
			return out
		}
	}
	return msgs
}

func NewConversationService(sessions *SessionService, history repository.ChatHistoryRepository, agents *agent.Registry,
	classifier *agent.Classifier, analytics *AnalyticsService, tutors *TutorAgentService) *ConversationService {
	return &ConversationService{sessions: sessions, history: history, agents: agents, classifier: classifier,
		analytics: analytics, tutors: tutors}
}

// taskAgent is the tutor for a session's chat: the base agent speaking with
// the prompt of the task's tutor agent (or the default agent's). With no
// tutor agent at all, the base agent keeps its own YAML prompt. It also
// returns the images the task's instructions show, in their order.
func (c *ConversationService) taskAgent(ctx context.Context, user *model.User, sess *model.ChatSession,
	base agent.Agent) (agent.Agent, []uuid.UUID, error) {
	prompted, ok := base.(agent.Prompted)
	if !ok || c.tutors == nil {
		return base, nil, nil
	}
	task, err := c.sessions.tasks.Get(ctx, sess.TaskID)
	if err != nil || task == nil {
		return base, nil, err
	}
	tutor, err := c.tutors.Resolve(ctx, &task.AgentID)
	if err != nil || tutor == nil {
		return base, nil, err
	}
	class, err := c.sessions.classes.Get(ctx, task.ClassID)
	if err != nil {
		return nil, nil, err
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
	return prompted.WithPrompt(AssemblePrompt(tutor, pc)), images, nil
}

// trimContext keeps the newest messages whose estimated size fits.
func trimContext(msgs []llm.Message) []llm.Message {
	budget := contextMaxTokens - contextReserveTokens
	total, start := 0, len(msgs)
	for i := len(msgs) - 1; i >= 0; i-- {
		tokens := max(1, utf8.RuneCountInString(msgs[i].Content)/4)
		if total+tokens > budget {
			break
		}
		total += tokens
		start = i
	}
	return msgs[start:]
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

// buildContext is the session's conversation (aborted replies left out),
// after an optional caller system prompt, trimmed to the context window.
func (c *ConversationService) buildContext(ctx context.Context, sessionID uuid.UUID, systemPrompt *string) ([]llm.Message, error) {
	rows, err := c.history.ListForContext(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	var msgs []llm.Message
	if systemPrompt != nil && *systemPrompt != "" {
		msgs = append(msgs, llm.Message{Role: "system", Content: *systemPrompt})
	}
	for _, r := range rows {
		msgs = append(msgs, llm.Message{Role: r.Role.APIValue(), Content: r.Content})
	}
	return trimContext(msgs), nil
}

// SessionStream is an accepted chat turn whose reply is being streamed.
type SessionStream struct {
	c           *ConversationService
	stream      llm.Stream
	assistantID uuid.UUID
	started     time.Time
}

// StartSessionStream records the student's message, starts classifying it
// in the background, and opens the tutor's reply stream. Everything that
// can fail before the first token fails here, so the caller can still
// answer with an HTTP error instead of a broken stream.
func (c *ConversationService) StartSessionStream(ctx context.Context, user *model.User, sessionID uuid.UUID,
	agentType, content string, systemPrompt *string) (*SessionStream, error) {
	sess, err := c.sessions.Detail(ctx, user, sessionID)
	if err != nil {
		return nil, err
	}
	if !sess.IsActive {
		return nil, valueErr(MsgSessionInactive)
	}
	if user.Role == model.RoleStudent {
		task, err := c.sessions.tasks.Get(ctx, sess.TaskID)
		if err != nil {
			return nil, err
		}
		if task == nil {
			return nil, valueErr(msgNoTask)
		}
		if _, err := c.sessions.ChatOpen(ctx, user.ID, task); err != nil {
			return nil, err
		}
	}
	ag, err := c.agents.Get(agentType)
	if err != nil {
		return nil, err
	}
	ag, images, err := c.taskAgent(ctx, user, sess, ag)
	if err != nil {
		return nil, err
	}
	// Writes from here on must not be cut short by the client leaving.
	db := context.WithoutCancel(ctx)
	userID := user.ID
	userMsg := &model.ChatHistory{SessionID: sessionID, UserID: &userID, Role: model.MessageRoleUser,
		Content: content, Status: model.MessageCompleted}
	if err := c.addMessage(db, userMsg); err != nil {
		return nil, err
	}
	msgs, err := c.buildContext(db, sessionID, systemPrompt)
	if err != nil {
		return nil, err
	}
	msgs = withImages(msgs, c.tutorImages(db, images))
	assistant := &model.ChatHistory{SessionID: sessionID, Role: model.MessageRoleAssistant, Status: model.MessageStreaming}
	if err := c.addMessage(db, assistant); err != nil {
		return nil, err
	}

	go c.classify(userMsg, sess, content)

	started := time.Now()
	stream, err := ag.OpenStream(ctx, msgs)
	if err != nil {
		c.abort(db, assistant.ID)
		return nil, err
	}
	return &SessionStream{c: c, stream: stream, assistantID: assistant.ID, started: started}, nil
}

// classify never fails the chat; a failed classification is stored as
// "no category", as in the Python backend.
func (c *ConversationService) classify(msg *model.ChatHistory, sess *model.ChatSession, content string) {
	ctx, cancel := context.WithTimeout(context.Background(), classifyTimeout)
	defer cancel()
	flags := c.classifier.Classify(ctx, content)
	if err := c.analytics.SaveClassification(ctx, msg, sess, flags); err != nil {
		log.Warn().Err(err).Msg("conversation.classification_failed")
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
	defer s.stream.Close()
	db := context.WithoutCancel(ctx)
	h := s.c.history
	var full, buf []byte
	var usage llm.Usage
	var finish *string

	flush := func() {
		if len(buf) == 0 {
			return
		}
		if err := h.AppendContent(db, s.assistantID, string(buf)); err != nil {
			log.Error().Err(err).Msg("conversation.flush_failed")
		}
		buf = buf[:0]
	}
	fail := func(err error) error {
		flush()
		s.c.abort(db, s.assistantID)
		return err
	}

	for {
		ev, err := s.stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fail(err)
		}
		switch ev.Type {
		case "start":
			if err := h.Update(db, s.assistantID, map[string]any{"model_name": ev.Model, "provider_name": ev.Provider}); err != nil {
				return fail(err)
			}
		case "token":
			full = append(full, ev.Content...)
			buf = append(buf, ev.Content...)
			if err := emit(ev.Content); err != nil {
				return fail(err)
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
	return h.Update(db, s.assistantID, map[string]any{
		"content":          string(full),
		"status":           model.MessageCompleted,
		"input_tokens":     usage.PromptTokens,
		"output_tokens":    usage.CompletionTokens,
		"latency_ms":       int(time.Since(s.started).Milliseconds()),
		"message_metadata": metaStr,
	})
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

// DirectStream and DirectGenerate are the session-less tutor endpoints:
// the caller sends the whole conversation and nothing is stored.
func (c *ConversationService) DirectStream(ctx context.Context, msgs []llm.Message) (llm.Stream, error) {
	ag, err := c.agents.Get("direct_tutor")
	if err != nil {
		return nil, err
	}
	return ag.OpenStream(ctx, msgs)
}

func (c *ConversationService) DirectGenerate(ctx context.Context, msgs []llm.Message) (*llm.Response, error) {
	ag, err := c.agents.Get("direct_tutor")
	if err != nil {
		return nil, err
	}
	return ag.Generate(ctx, msgs)
}

// History returns up to 50 messages of a session in order.
func (c *ConversationService) History(ctx context.Context, sessionID uuid.UUID) ([]model.ChatHistory, error) {
	return c.history.ListMessages(ctx, sessionID, historyLimit)
}
