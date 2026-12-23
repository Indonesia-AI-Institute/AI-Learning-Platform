package service

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/web"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// Admin Settings for AI (PRD P-1..P-5, p.31 saving settings; WP-5a,
// D-027). The texts are the PRD's and the design's.
const (
	MsgConnName      = "Give the connection a name."
	MsgConnNameLen   = "The name can be at most 60 characters."
	MsgConnNameTaken = "A connection with this name already exists."
	MsgConnKey       = "Enter the API key."
	MsgConnBase      = "A base URL is required for this type."
	MsgConnBaseURL   = "Enter a full address, such as https://api.example.com/v1."
	MsgConnHTTPS     = "Use an https:// address."
	MsgNoConnection  = "Connection not found."
	MsgTemperature   = "Temperature must be between 0 and 1."
	MsgMaxTokens     = "Max output tokens must be between 256 and 8,192."
	MsgModelID       = "Enter the model ID."
	MsgModelIDLen    = "The model ID can be at most 200 characters."
	MsgChooseConn    = "Choose a provider connection."
	MsgConnGone      = "That connection no longer exists. Choose another one."
	MsgPromptEmpty   = "The prompt cannot be empty."
	MsgPromptLen     = "The prompt can be at most 20,000 characters."
	// MsgConnNotTested refuses a newly chosen connection that has not
	// passed its test (PRD flow 9: "Only a tested connection can serve
	// models"; WP-17, D-043 Q-c).
	MsgConnNotTested = "Test this connection first. Only a connection that passed its test can serve models."
)

// MsgNoChatModel is logged when a tutor reply cannot be sent; the student
// gets the chat's 502 (llmError).
const MsgNoChatModel = "No chat model is set in Admin Settings."

const (
	MaxConnNameLen = 60
	MaxModelIDLen  = 200
	MaxPromptLen   = 20_000
	MinMaxTokens   = 256
	MaxMaxTokens   = 8192
)

// Job names, as the remove dialog names what uses a connection (P-3).
const (
	JobChat  = "Chat model"
	JobICAP  = "ICAP classifier"
	JobEssay = "Essay grader"
)

var aiInputMsgs = map[string]bool{
	MsgConnName: true, MsgConnNameLen: true, MsgConnNameTaken: true, MsgConnKey: true, MsgConnBase: true,
	MsgConnBaseURL: true, MsgConnHTTPS: true, MsgTemperature: true, MsgMaxTokens: true, MsgModelID: true,
	MsgModelIDLen: true, MsgChooseConn: true, MsgConnGone: true, MsgPromptEmpty: true, MsgPromptLen: true,
	MsgConnNotTested: true,
}

// IsAISettingsInputError reports whether msg refuses what the admin wrote
// (422).
func IsAISettingsInputError(msg string) bool { return aiInputMsgs[msg] }

// TypeLabel is each connection type as the screen names it.
var TypeLabel = map[string]string{
	llm.TypeOpenAI: "OpenAI", llm.TypeGemini: "Gemini", llm.TypeClaude: "Claude",
	llm.TypeOpenRouter: "OpenRouter", llm.TypeCompatible: "OpenAI compatible",
}

// ConnectionInUseError refuses removing a connection a job uses (P-3).
type ConnectionInUseError struct {
	Name   string
	UsedBy []string
}

func (e *ConnectionInUseError) Error() string {
	return e.Name + " is used by the " + joinAnd(e.UsedBy) + ". Choose another connection for that job and save first."
}

// joinAnd lists names as "a", "a and b", "a, b and c".
func joinAnd(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// ConnectionTester runs the connection test (llm.ListModels in the API).
type ConnectionTester func(ctx context.Context, t llm.Target) (time.Duration, error)

// LiteracySettingsReader gives the General tab's literacy gate (P-0).
type LiteracySettingsReader interface {
	Settings(ctx context.Context) (*LiteracySettings, error)
}

type AISettingsService struct {
	events.Hook
	repo          repository.AISettingsRepository
	box           *utils.SecretBox
	internalHosts []string
	test          ConnectionTester
	literacy      LiteracySettingsReader
	// icapChanged runs after a save that changed the ICAP connection, model
	// or prompt: it queues every Failed classification again (D-028 Q-3).
	icapChanged func(ctx context.Context) (int, error)
	now         func() time.Time
	// web runs Test search and Test fetch (D-035).
	web *web.Client
}

// SetWebClient replaces the web client (tests point it at httptest).
func (s *AISettingsService) SetWebClient(c *web.Client) { s.web = c }

// OnICAPChange sets what runs after the ICAP settings change.
func (s *AISettingsService) OnICAPChange(f func(ctx context.Context) (int, error)) { s.icapChanged = f }

func NewAISettingsService(repo repository.AISettingsRepository, box *utils.SecretBox, internalHosts []string,
	test ConnectionTester, literacy LiteracySettingsReader) *AISettingsService {
	return &AISettingsService{repo: repo, box: box, internalHosts: internalHosts, test: test, literacy: literacy,
		now: func() time.Time { return time.Now().UTC() }, web: web.NewClient()}
}

// ConnectionView is a connection as the table shows it: never the key.
type ConnectionView struct {
	model.AIConnection
	UsedBy []string
}

// ConnectionInput is the add or edit modal. A nil or blank APIKey on edit
// keeps the stored key; a blank BaseURL uses the type's default.
type ConnectionInput struct {
	Type    string
	Name    string
	APIKey  *string
	BaseURL string
}

// usedBy names the jobs that use a connection.
func usedBy(id uuid.UUID, s *model.SchoolSettings) []string {
	out := []string{}
	for _, j := range []struct {
		name string
		conn *uuid.UUID
	}{{JobChat, s.ChatConnectionID}, {JobICAP, s.ICAPConnectionID}, {JobEssay, s.EssayConnectionID}} {
		if j.conn != nil && *j.conn == id {
			out = append(out, j.name)
		}
	}
	return out
}

func (s *AISettingsService) Connections(ctx context.Context) ([]ConnectionView, error) {
	conns, err := s.repo.Connections(ctx)
	if err != nil {
		return nil, err
	}
	st, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ConnectionView, len(conns))
	for i := range conns {
		out[i] = ConnectionView{AIConnection: conns[i], UsedBy: usedBy(conns[i].ID, st)}
	}
	return out, nil
}

// MaskKey is what the screen shows of a key: its first 3 and last 4
// characters, or only its last 2 when it is short.
func MaskKey(key string) string {
	r := []rune(key)
	if len(r) >= 12 {
		return string(r[:3]) + "…" + string(r[len(r)-4:])
	}
	if len(r) > 2 {
		return "…" + string(r[len(r)-2:])
	}
	return "…"
}

// CheckBaseURL returns the base URL to store: the type's default when
// blank, without a trailing slash, https:// unless the host is one the
// server allows over http:// (LLM_INTERNAL_HOSTS, D-027 Q-4).
func CheckBaseURL(typ, raw string, internalHosts []string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		if typ == llm.TypeCompatible {
			return "", valueErr(MsgConnBase)
		}
		return llm.DefaultBaseURL[typ], nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return "", valueErr(MsgConnBaseURL)
	}
	if u.Scheme == "http" {
		host := strings.ToLower(u.Hostname())
		if !slices.Contains(internalHosts, host) {
			return "", valueErr(MsgConnHTTPS)
		}
	}
	if utf8.RuneCountInString(raw) > 500 {
		return "", valueErr(MsgConnBaseURL)
	}
	return raw, nil
}

func (s *AISettingsService) checkName(ctx context.Context, name string, except *uuid.UUID) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", valueErr(MsgConnName)
	}
	if utf8.RuneCountInString(name) > MaxConnNameLen {
		return "", valueErr(MsgConnNameLen)
	}
	taken, err := s.repo.NameTaken(ctx, name, except)
	if err != nil {
		return "", err
	}
	if taken {
		return "", valueErr(MsgConnNameTaken)
	}
	return name, nil
}

func keyOf(in ConnectionInput) string {
	if in.APIKey == nil {
		return ""
	}
	return strings.TrimSpace(*in.APIKey)
}

func (s *AISettingsService) CreateConnection(ctx context.Context, admin *model.User, in ConnectionInput) (*ConnectionView, error) {
	name, err := s.checkName(ctx, in.Name, nil)
	if err != nil {
		return nil, err
	}
	key := keyOf(in)
	if key == "" && in.Type != llm.TypeCompatible {
		return nil, valueErr(MsgConnKey)
	}
	base, err := CheckBaseURL(in.Type, in.BaseURL, s.internalHosts)
	if err != nil {
		return nil, err
	}
	now := s.now()
	c := &model.AIConnection{ID: uuid.New(), Name: name, Type: in.Type, BaseURL: base, Status: model.ConnNotTested,
		CreatedBy: &admin.ID, UpdatedBy: &admin.ID, CreatedAt: now, UpdatedAt: now}
	fields := []string{"type", "name", "base_url"}
	if key != "" {
		if c.APIKeyEnc, err = s.box.Seal(key); err != nil {
			return nil, err
		}
		mask := MaskKey(key)
		c.KeyMask = &mask
		fields = append(fields, "api_key")
	}
	if err := s.repo.CreateConnection(ctx, c, repository.Audit{Actor: &admin.ID, Area: model.AuditConnection, Subject: &c.Name, Fields: fields}); err != nil {
		return nil, err
	}
	s.Emit(ctx, events.Event{Name: events.ProviderAdded, Properties: events.Props{"provider_type": string(c.Type)}})
	return &ConnectionView{AIConnection: *c, UsedBy: []string{}}, nil
}

func (s *AISettingsService) UpdateConnection(ctx context.Context, admin *model.User, id uuid.UUID, in ConnectionInput) (*ConnectionView, error) {
	c, err := s.repo.Connection(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, valueErr(MsgNoConnection)
	}
	name, err := s.checkName(ctx, in.Name, &id)
	if err != nil {
		return nil, err
	}
	base, err := CheckBaseURL(in.Type, in.BaseURL, s.internalHosts)
	if err != nil {
		return nil, err
	}
	key := keyOf(in)
	if key == "" && c.APIKeyEnc == nil && in.Type != llm.TypeCompatible {
		return nil, valueErr(MsgConnKey)
	}
	var fields []string
	if name != c.Name {
		fields = append(fields, "name")
	}
	if in.Type != c.Type {
		fields = append(fields, "type")
	}
	if base != c.BaseURL {
		fields = append(fields, "base_url")
	}
	if key != "" {
		if c.APIKeyEnc, err = s.box.Seal(key); err != nil {
			return nil, err
		}
		mask := MaskKey(key)
		c.KeyMask = &mask
		fields = append(fields, "api_key")
	}
	st, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, err
	}
	// A new type, key or address has not been tested (PRD p.31). A
	// connection a model uses is tested on save (flow 9, D-043 plan Q-3):
	// a failure keeps the old values serving and saves nothing.
	if slices.ContainsFunc(fields, func(f string) bool { return f != "name" }) {
		if used := usedBy(c.ID, st); len(used) > 0 {
			t := llm.Target{Type: in.Type, BaseURL: base, APIKey: key}
			if key == "" && c.APIKeyEnc != nil {
				if t.APIKey, err = s.box.Open(c.APIKeyEnc); err != nil {
					return nil, err
				}
			}
			took, err := s.test(ctx, t)
			if err != nil {
				log.Warn().Err(err).Str("connection", c.Name).Msg("ai_connection.edit_test_failed")
				return nil, conflictErr(fmt.Sprintf("The test failed, so the change was not saved: %s. %s still serves %s.",
					strings.TrimSuffix(llm.TestFailure(err, base), "."), c.Name, joinAnd(used)))
			}
			msg, now := fmt.Sprintf("Responded in %d ms", took.Milliseconds()), s.now()
			c.Status, c.StatusMessage, c.TestedAt = model.ConnConnected, &msg, &now
			fields = append(fields, "test")
		} else {
			msg := "Not tested since the last change"
			c.Status, c.StatusMessage, c.TestedAt = model.ConnNotTested, &msg, nil
		}
	}
	c.Name, c.Type, c.BaseURL, c.UpdatedBy, c.UpdatedAt = name, in.Type, base, &admin.ID, s.now()
	if err := s.repo.UpdateConnection(ctx, c, repository.Audit{Actor: &admin.ID, Area: model.AuditConnection, Subject: &c.Name, Fields: fields}); err != nil {
		return nil, err
	}
	return &ConnectionView{AIConnection: *c, UsedBy: usedBy(c.ID, st)}, nil
}

func (s *AISettingsService) DeleteConnection(ctx context.Context, admin *model.User, id uuid.UUID) error {
	c, err := s.repo.Connection(ctx, id)
	if err != nil {
		return err
	}
	if c == nil {
		return valueErr(MsgNoConnection)
	}
	st, err := s.repo.Settings(ctx)
	if err != nil {
		return err
	}
	if used := usedBy(id, st); len(used) > 0 {
		return &ConnectionInUseError{Name: c.Name, UsedBy: used}
	}
	return s.repo.DeleteConnection(ctx, id, repository.Audit{Actor: &admin.ID, Area: model.AuditConnection, Subject: &c.Name, Fields: []string{"removed"}})
}

// target opens a connection's key for a call.
func (s *AISettingsService) target(c *model.AIConnection) (llm.Target, error) {
	t := llm.Target{Type: c.Type, BaseURL: c.BaseURL}
	if c.APIKeyEnc != nil {
		key, err := s.box.Open(c.APIKeyEnc)
		if err != nil {
			return t, err
		}
		t.APIKey = key
	}
	return t, nil
}

// TestConnection lists the provider's models and stores the result
// (PRD p.31, D-027 Q-5).
func (s *AISettingsService) TestConnection(ctx context.Context, admin *model.User, id uuid.UUID) (*ConnectionView, error) {
	c, err := s.repo.Connection(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, valueErr(MsgNoConnection)
	}
	var msg string
	t, err := s.target(c)
	if err != nil {
		c.Status, msg = model.ConnUnreachable, "The stored key cannot be read. Enter the key again."
	} else if took, err := s.test(ctx, t); err != nil {
		c.Status, msg = model.ConnUnreachable, llm.TestFailure(err, c.BaseURL)
		log.Warn().Err(err).Str("connection", c.Name).Msg("ai_connection.test_failed")
	} else {
		c.Status, msg = model.ConnConnected, fmt.Sprintf("Responded in %d ms", took.Milliseconds())
	}
	now := s.now()
	c.StatusMessage, c.TestedAt, c.UpdatedAt = &msg, &now, now
	if err := s.repo.UpdateConnection(ctx, c, repository.Audit{Actor: &admin.ID, Area: model.AuditConnection, Subject: &c.Name, Fields: []string{"test"}}); err != nil {
		return nil, err
	}
	result := events.ResultFailed
	if c.Status == model.ConnConnected {
		result = events.ResultOK
	}
	s.Emit(ctx, events.Event{Name: events.ProviderTested,
		Properties: events.Props{"provider_type": string(c.Type), "result": result}})
	st, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, err
	}
	return &ConnectionView{AIConnection: *c, UsedBy: usedBy(c.ID, st)}, nil
}

// ChatModelView is the Chat model section (P-4).
type ChatModelView struct {
	ConnectionID *uuid.UUID
	Model        *string
	Temperature  float64
	MaxTokens    int
	Multimodal   bool
}

// PromptView is the ICAP or Essay grader section (P-5).
type PromptView struct {
	ConnectionID  *uuid.UUID
	Model         *string
	Prompt        string
	Version       int
	DefaultPrompt string
}

// SettingsView is the Settings page: the literacy gate (read only, D-035),
// AI providers and Web search and fetch.
type SettingsView struct {
	Literacy *LiteracySettings
	Chat     ChatModelView
	ICAP     PromptView
	Essay    PromptView
	Web      WebView
}

func defaultPrompt(kind string) string {
	if kind == model.PromptEssay {
		return DefaultEssayPrompt
	}
	return DefaultICAPPrompt
}

func (s *AISettingsService) prompt(ctx context.Context, kind string) (string, int, error) {
	p, err := s.repo.LatestPrompt(ctx, kind)
	if err != nil {
		return "", 0, err
	}
	if p == nil {
		return defaultPrompt(kind), 0, nil
	}
	return p.Text, p.Version, nil
}

func (s *AISettingsService) Get(ctx context.Context) (*SettingsView, error) {
	st, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, err
	}
	lit, err := s.literacy.Settings(ctx)
	if err != nil {
		return nil, err
	}
	out := &SettingsView{Literacy: lit,
		Chat: ChatModelView{st.ChatConnectionID, st.ChatModel, st.ChatTemperature, st.ChatMaxTokens, st.ChatMultimodal},
		Web:  webView(st)}
	for _, p := range []struct {
		kind string
		conn *uuid.UUID
		mdl  *string
		into *PromptView
	}{{model.PromptICAP, st.ICAPConnectionID, st.ICAPModel, &out.ICAP}, {model.PromptEssay, st.EssayConnectionID, st.EssayModel, &out.Essay}} {
		text, version, err := s.prompt(ctx, p.kind)
		if err != nil {
			return nil, err
		}
		*p.into = PromptView{ConnectionID: p.conn, Model: p.mdl, Prompt: text, Version: version, DefaultPrompt: defaultPrompt(p.kind)}
	}
	return out, nil
}

// ChatInput and PromptInput are the sections of one save; a section left
// out stays as it is.
type ChatInput struct {
	ConnectionID *uuid.UUID
	Model        *string
	Temperature  float64
	MaxTokens    int
	Multimodal   bool
}

type PromptInput struct {
	ConnectionID *uuid.UUID
	Model        *string
	Prompt       string
}

// SettingsInput is a Save changes body. The literacy switch is not here:
// it is saved on the Literacy test page (D-035), so a Settings save never
// writes back a value it read before that page changed it.
type SettingsInput struct {
	Chat  *ChatInput
	ICAP  *PromptInput
	Essay *PromptInput
	Web   *WebInput
}

// checkJob validates a job's connection and model: both or neither, a
// connection that exists, a model ID of 1 to 200 characters. A connection
// newly chosen (not current) must have passed its test (flow 9); one the
// job already has is not checked again, so saving another section never
// fails because of it.
func (s *AISettingsService) checkJob(ctx context.Context, conn *uuid.UUID, mdl *string, current *uuid.UUID) (*uuid.UUID, *string, error) {
	var m *string
	if mdl != nil {
		if t := strings.TrimSpace(*mdl); t != "" {
			m = &t
		}
	}
	if conn == nil {
		if m != nil {
			return nil, nil, valueErr(MsgChooseConn)
		}
		return nil, nil, nil
	}
	if m == nil {
		return nil, nil, valueErr(MsgModelID)
	}
	if utf8.RuneCountInString(*m) > MaxModelIDLen {
		return nil, nil, valueErr(MsgModelIDLen)
	}
	c, err := s.repo.Connection(ctx, *conn)
	if err != nil {
		return nil, nil, err
	}
	if c == nil {
		return nil, nil, valueErr(MsgConnGone)
	}
	if !sameConn(conn, current) && c.Status != model.ConnConnected {
		return nil, nil, valueErr(MsgConnNotTested)
	}
	return conn, m, nil
}

func checkPrompt(text string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", valueErr(MsgPromptEmpty)
	}
	if utf8.RuneCountInString(text) > MaxPromptLen {
		return "", valueErr(MsgPromptLen)
	}
	return text, nil
}

func sameConn(a, b *uuid.UUID) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
func sameStr(a, b *string) bool     { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// Save applies one press of Save changes: every section is checked, a
// changed prompt becomes its next version, and one audit row lists the
// fields that changed (PRD p.31). Nothing changed writes nothing.
func (s *AISettingsService) Save(ctx context.Context, admin *model.User, in SettingsInput) (*SettingsView, error) {
	st, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, err
	}
	jobs := repository.AIJobs{
		ChatConnectionID: st.ChatConnectionID, ChatModel: st.ChatModel, ChatTemperature: st.ChatTemperature,
		ChatMaxTokens: st.ChatMaxTokens, ChatMultimodal: st.ChatMultimodal,
		ICAPConnectionID: st.ICAPConnectionID, ICAPModel: st.ICAPModel,
		EssayConnectionID: st.EssayConnectionID, EssayModel: st.EssayModel}
	var fields []string
	changed := func(name string, same bool) {
		if !same {
			fields = append(fields, name)
		}
	}
	if c := in.Chat; c != nil {
		if c.Temperature < 0 || c.Temperature > 1 {
			return nil, valueErr(MsgTemperature)
		}
		if c.MaxTokens < MinMaxTokens || c.MaxTokens > MaxMaxTokens {
			return nil, valueErr(MsgMaxTokens)
		}
		conn, mdl, err := s.checkJob(ctx, c.ConnectionID, c.Model, jobs.ChatConnectionID)
		if err != nil {
			return nil, err
		}
		changed("chat.connection", sameConn(conn, jobs.ChatConnectionID))
		changed("chat.model", sameStr(mdl, jobs.ChatModel))
		changed("chat.temperature", c.Temperature == jobs.ChatTemperature)
		changed("chat.max_tokens", c.MaxTokens == jobs.ChatMaxTokens)
		changed("chat.multimodal", c.Multimodal == jobs.ChatMultimodal)
		jobs.ChatConnectionID, jobs.ChatModel, jobs.ChatTemperature, jobs.ChatMaxTokens, jobs.ChatMultimodal =
			conn, mdl, c.Temperature, c.MaxTokens, c.Multimodal
	}
	if err := s.saveWeb(st, in.Web, &jobs, changed); err != nil {
		return nil, err
	}
	var prompts []model.AIPrompt
	for _, p := range []struct {
		kind string
		in   *PromptInput
		conn **uuid.UUID
		mdl  **string
	}{{model.PromptICAP, in.ICAP, &jobs.ICAPConnectionID, &jobs.ICAPModel}, {model.PromptEssay, in.Essay, &jobs.EssayConnectionID, &jobs.EssayModel}} {
		if p.in == nil {
			continue
		}
		conn, mdl, err := s.checkJob(ctx, p.in.ConnectionID, p.in.Model, *p.conn)
		if err != nil {
			return nil, err
		}
		text, err := checkPrompt(p.in.Prompt)
		if err != nil {
			return nil, err
		}
		changed(p.kind+".connection", sameConn(conn, *p.conn))
		changed(p.kind+".model", sameStr(mdl, *p.mdl))
		*p.conn, *p.mdl = conn, mdl
		current, version, err := s.prompt(ctx, p.kind)
		if err != nil {
			return nil, err
		}
		// Version 0 is the default no one has saved yet: saving it as it is
		// still records version 1.
		if text != current || version == 0 {
			changed(p.kind+".prompt", false)
			prompts = append(prompts, model.AIPrompt{Kind: p.kind, Text: text, CreatedAt: s.now(), UpdatedAt: s.now()})
		}
	}
	if len(fields) > 0 {
		if err := s.repo.SaveSettings(ctx, jobs, prompts, admin.ID,
			repository.Audit{Actor: &admin.ID, Area: model.AuditSettings, Fields: fields}); err != nil {
			return nil, err
		}
		// The field names, as the audit row has them (PRD p.31).
		s.Emit(ctx, events.Event{Name: events.SettingsSaved, Properties: events.Props{"fields_changed": fields}})
		for _, p := range prompts {
			if _, version, err := s.prompt(ctx, p.Kind); err == nil {
				s.Emit(ctx, events.Event{Name: events.PromptUpdated,
					Properties: events.Props{"prompt": p.Kind, "version": version}})
			}
		}
		if s.icapChanged != nil && slices.ContainsFunc(fields, func(f string) bool {
			return strings.HasPrefix(f, model.PromptICAP+".")
		}) {
			// The save stands; a failed re-queue is retried by the sweep.
			if n, err := s.icapChanged(context.WithoutCancel(ctx)); err != nil {
				log.Error().Err(err).Msg("icap.requeue_failed")
			} else if n > 0 {
				log.Info().Int("chats", n).Msg("icap.requeued_after_settings")
			}
		}
	}
	return s.Get(ctx)
}

// ChatTarget is the Chat model for the tutor, read on every reply
// (llm.ChatTarget).
func (s *AISettingsService) ChatTarget(ctx context.Context) (llm.Target, error) {
	st, err := s.repo.Settings(ctx)
	if err != nil {
		return llm.Target{}, err
	}
	if st.ChatConnectionID == nil || st.ChatModel == nil {
		return llm.Target{}, &llm.ConfigError{Msg: MsgNoChatModel}
	}
	c, err := s.repo.Connection(ctx, *st.ChatConnectionID)
	if err != nil {
		return llm.Target{}, err
	}
	if c == nil {
		return llm.Target{}, &llm.ConfigError{Msg: MsgNoChatModel}
	}
	t, err := s.target(c)
	if err != nil {
		return llm.Target{}, &llm.ConfigError{Msg: "The key of connection " + c.Name + " cannot be read: " + err.Error()}
	}
	temp := st.ChatTemperature
	t.Model, t.Temperature, t.MaxTokens = *st.ChatModel, &temp, st.ChatMaxTokens
	return t, nil
}

// ChatMultimodal says whether the tutor gets a task's images (P-4).
func (s *AISettingsService) ChatMultimodal(ctx context.Context) bool {
	st, err := s.repo.Settings(ctx)
	if err != nil {
		log.Warn().Err(err).Msg("ai_settings.read_failed")
		return false
	}
	return st.ChatMultimodal
}

// JobTarget is the connection, model and current prompt of the ICAP
// classifier or the essay grader (P-5), for their jobs (WP-6, WP-7).
func (s *AISettingsService) JobTarget(ctx context.Context, kind string) (llm.Target, string, int, error) {
	st, err := s.repo.Settings(ctx)
	if err != nil {
		return llm.Target{}, "", 0, err
	}
	conn, mdl := st.ICAPConnectionID, st.ICAPModel
	if kind == model.PromptEssay {
		conn, mdl = st.EssayConnectionID, st.EssayModel
	}
	if conn == nil || mdl == nil {
		return llm.Target{}, "", 0, &llm.ConfigError{Msg: "No model is set for the " + kind + " job in Admin Settings."}
	}
	c, err := s.repo.Connection(ctx, *conn)
	if err != nil {
		return llm.Target{}, "", 0, err
	}
	if c == nil {
		return llm.Target{}, "", 0, &llm.ConfigError{Msg: "The " + kind + " job's connection no longer exists."}
	}
	t, err := s.target(c)
	if err != nil {
		return llm.Target{}, "", 0, err
	}
	t.Model = *mdl
	text, version, err := s.prompt(ctx, kind)
	return t, text, version, err
}

// Start runs at API start: version 1 of each prompt, then the one-time
// import of the .env.be provider (D-027 Q-2). A failure is logged, never
// fatal: the admin can set everything in Settings.
func (s *AISettingsService) Start(ctx context.Context, env llm.Target, envOK bool, envMultimodal bool) {
	for _, kind := range []string{model.PromptICAP, model.PromptEssay} {
		if err := s.repo.AddFirstPrompt(ctx, kind, defaultPrompt(kind)); err != nil {
			log.Warn().Err(err).Str("kind", kind).Msg("ai_settings.default_prompt_failed")
		}
	}
	if !envOK {
		return
	}
	c, jobs, err := s.importPlan(env, envMultimodal)
	if err != nil {
		log.Warn().Err(err).Msg("ai_settings.import_failed")
		return
	}
	done, err := s.repo.ImportOnce(ctx, c, jobs)
	switch {
	case err != nil:
		log.Warn().Err(err).Msg("ai_settings.import_failed")
	case done:
		log.Info().Str("connection", c.Name).Str("model", env.Model).Msg("ai_settings.imported_env_provider")
	}
}

// importPlan turns the .env.be provider into a connection and points the
// three jobs at it, with the Chat model's limits brought into range.
func (s *AISettingsService) importPlan(env llm.Target, multimodal bool) (*model.AIConnection, repository.AIJobs, error) {
	base := env.BaseURL
	if base == "" {
		base = llm.DefaultBaseURL[env.Type]
	}
	now := s.now()
	c := &model.AIConnection{ID: uuid.New(), Name: TypeLabel[env.Type] + " (from .env.be)", Type: env.Type,
		BaseURL: strings.TrimRight(base, "/"), Status: model.ConnNotTested, CreatedAt: now, UpdatedAt: now}
	if env.APIKey != "" {
		sealed, err := s.box.Seal(env.APIKey)
		if err != nil {
			return nil, repository.AIJobs{}, err
		}
		mask := MaskKey(env.APIKey)
		c.APIKeyEnc, c.KeyMask = sealed, &mask
	}
	temp := 1.0
	if env.Temperature != nil {
		temp = min(max(*env.Temperature, 0), 1)
	}
	maxTokens := 1024
	if env.MaxTokens > 0 {
		maxTokens = min(max(env.MaxTokens, MinMaxTokens), MaxMaxTokens)
	}
	mdl := env.Model
	jobs := repository.AIJobs{ChatConnectionID: &c.ID, ChatModel: &mdl, ChatTemperature: temp, ChatMaxTokens: maxTokens,
		ChatMultimodal: multimodal, ICAPConnectionID: &c.ID, ICAPModel: &mdl, EssayConnectionID: &c.ID, EssayModel: &mdl}
	return c, jobs, nil
}
