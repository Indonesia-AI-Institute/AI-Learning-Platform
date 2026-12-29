package service

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/voocel/litellm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// fakeAISettings keeps Admin Settings in memory.
type fakeAISettings struct {
	conns    []model.AIConnection
	settings model.SchoolSettings
	prompts  []model.AIPrompt
	audits   []repository.Audit
}

func newFakeAISettings() *fakeAISettings {
	return &fakeAISettings{settings: model.SchoolSettings{ID: 1, RequireLiteracyTest: true, ChatTemperature: 1, ChatMaxTokens: 1024, ChatMultimodal: true,
		WebSearchProvider: model.SearchTavily, WebSearchResults: 5, WebSearchSafe: true, WebFetchMode: model.FetchDirect,
		WebFetchReader: model.ReaderJina, WebFetchTimeout: 15, WebFetchMaxMB: 2, WebFetchRobots: true}}
}

func (f *fakeAISettings) audit(a repository.Audit) {
	if len(a.Fields) > 0 {
		f.audits = append(f.audits, a)
	}
}

func (f *fakeAISettings) Connections(context.Context) ([]model.AIConnection, error) {
	return f.conns, nil
}

func (f *fakeAISettings) Connection(_ context.Context, id uuid.UUID) (*model.AIConnection, error) {
	for i := range f.conns {
		if f.conns[i].ID == id {
			c := f.conns[i]
			return &c, nil
		}
	}
	return nil, nil
}

func (f *fakeAISettings) NameTaken(_ context.Context, name string, except *uuid.UUID) (bool, error) {
	for _, c := range f.conns {
		if strings.EqualFold(c.Name, name) && (except == nil || c.ID != *except) {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeAISettings) CreateConnection(_ context.Context, c *model.AIConnection, a repository.Audit) error {
	f.conns = append(f.conns, *c)
	f.audit(a)
	return nil
}

func (f *fakeAISettings) UpdateConnection(_ context.Context, c *model.AIConnection, a repository.Audit) error {
	for i := range f.conns {
		if f.conns[i].ID == c.ID {
			f.conns[i] = *c
		}
	}
	f.audit(a)
	return nil
}

func (f *fakeAISettings) DeleteConnection(_ context.Context, id uuid.UUID, a repository.Audit) error {
	out := f.conns[:0]
	for _, c := range f.conns {
		if c.ID != id {
			out = append(out, c)
		}
	}
	f.conns = out
	f.audit(a)
	return nil
}

func (f *fakeAISettings) Settings(context.Context) (*model.SchoolSettings, error) {
	s := f.settings
	return &s, nil
}

func (f *fakeAISettings) apply(j repository.AIJobs) {
	s := &f.settings
	s.ChatConnectionID, s.ChatModel, s.ChatTemperature, s.ChatMaxTokens, s.ChatMultimodal =
		j.ChatConnectionID, j.ChatModel, j.ChatTemperature, j.ChatMaxTokens, j.ChatMultimodal
	s.ICAPConnectionID, s.ICAPModel, s.EssayConnectionID, s.EssayModel = j.ICAPConnectionID, j.ICAPModel, j.EssayConnectionID, j.EssayModel
	if w := j.WebSearch; w != nil {
		s.WebSearchEnabled, s.WebSearchProvider, s.WebSearchKeyEnc, s.WebSearchKeyMask, s.WebSearchEngineID, s.WebSearchURL =
			w.Enabled, w.Provider, w.KeyEnc, w.KeyMask, w.EngineID, w.URL
		s.WebSearchResults, s.WebSearchSafe, s.WebSearchBlocked = w.Results, w.Safe, w.Blocked
	}
	if w := j.WebFetch; w != nil {
		s.WebFetchEnabled, s.WebFetchMode, s.WebFetchReader, s.WebFetchKeyEnc, s.WebFetchKeyMask =
			w.Enabled, w.Mode, w.Reader, w.KeyEnc, w.KeyMask
		s.WebFetchTimeout, s.WebFetchMaxMB, s.WebFetchRobots, s.WebFetchAllowed = w.Timeout, w.MaxMB, w.Robots, w.Allowed
	}
}

func (f *fakeAISettings) latest(kind string) int {
	v := 0
	for _, p := range f.prompts {
		if p.Kind == kind && p.Version > v {
			v = p.Version
		}
	}
	return v
}

func (f *fakeAISettings) SaveSettings(_ context.Context, jobs repository.AIJobs, prompts []model.AIPrompt, _ uuid.UUID, a repository.Audit) error {
	f.apply(jobs)
	for _, p := range prompts {
		p.Version = f.latest(p.Kind) + 1
		f.prompts = append(f.prompts, p)
	}
	f.audit(a)
	return nil
}

func (f *fakeAISettings) LatestPrompt(_ context.Context, kind string) (*model.AIPrompt, error) {
	v := f.latest(kind)
	for _, p := range f.prompts {
		if p.Kind == kind && p.Version == v {
			return &p, nil
		}
	}
	return nil, nil
}

func (f *fakeAISettings) AddFirstPrompt(_ context.Context, kind, text string) error {
	if f.latest(kind) == 0 {
		f.prompts = append(f.prompts, model.AIPrompt{Kind: kind, Version: 1, Text: text})
	}
	return nil
}

func (f *fakeAISettings) ImportOnce(_ context.Context, c *model.AIConnection, jobs repository.AIJobs) (bool, error) {
	if len(f.conns) > 0 {
		return false, nil
	}
	f.conns = append(f.conns, *c)
	f.apply(jobs)
	return true, nil
}

type fixedLiteracy struct{}

func (fixedLiteracy) Settings(context.Context) (*LiteracySettings, error) {
	return &LiteracySettings{RequireLiteracyTest: true, GateActive: true}, nil
}

type aiFixture struct {
	repo  *fakeAISettings
	svc   *AISettingsService
	box   *utils.SecretBox
	admin *model.User
	// testErr is what the connection test returns.
	testErr error
}

func newAIFixture(t *testing.T) *aiFixture {
	t.Helper()
	box, err := utils.NewSecretBox(bytes.Repeat([]byte{3}, 32))
	if err != nil {
		t.Fatal(err)
	}
	f := &aiFixture{repo: newFakeAISettings(), box: box, admin: &model.User{ID: uuid.New(), Role: model.RoleAdmin}}
	tester := func(context.Context, llm.Target) (time.Duration, error) { return 42 * time.Millisecond, f.testErr }
	f.svc = NewAISettingsService(f.repo, box, []string{"vllm.internal"}, tester, fixedLiteracy{})
	return f
}

func (f *aiFixture) add(t *testing.T, name, typ, key string) *ConnectionView {
	t.Helper()
	k := key
	c, err := f.svc.CreateConnection(context.Background(), f.admin, ConnectionInput{Type: typ, Name: name, APIKey: &k,
		BaseURL: map[bool]string{true: "http://vllm.internal:8000/v1"}[typ == llm.TypeCompatible]})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMaskKey(t *testing.T) {
	cases := []struct{ name, key, want string }{
		{"long key", "sk-or-v1-abcdefa91f", "sk-…a91f"},
		{"short key", "abcdef", "…ef"},
		{"tiny key", "ab", "…"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := MaskKey(c.key); got != c.want {
				t.Fatalf("MaskKey = %q, want %q", got, c.want)
			}
		})
	}
}

// PRD p.31: base URL prefilled per type, required for OpenAI-compatible,
// https:// except the hosts the server allows (D-027 Q-4).
func TestCheckBaseURL(t *testing.T) {
	hosts := []string{"vllm.internal", "localhost"}
	cases := []struct {
		name, typ, raw string
		want           string
		wantErr        string
	}{
		{"blank uses the type's default", llm.TypeOpenRouter, "", "https://openrouter.ai/api/v1", ""},
		{"compatible needs one", llm.TypeCompatible, " ", "", MsgConnBase},
		{"trailing slash trimmed", llm.TypeOpenAI, "https://proxy.example.com/v1/", "https://proxy.example.com/v1", ""},
		{"http refused", llm.TypeCompatible, "http://example.com/v1", "", MsgConnHTTPS},
		{"http on an allowed host", llm.TypeCompatible, "http://vllm.internal:8000/v1", "http://vllm.internal:8000/v1", ""},
		{"allowed host matched ignoring case", llm.TypeCompatible, "http://LocalHost:11434/v1", "http://LocalHost:11434/v1", ""},
		{"no scheme", llm.TypeOpenAI, "api.openai.com/v1", "", MsgConnBaseURL},
		{"other scheme", llm.TypeOpenAI, "ftp://x.example.com", "", MsgConnBaseURL},
		{"credentials in the URL", llm.TypeOpenAI, "https://u:p@x.example.com", "", MsgConnBaseURL},
		{"past 500 characters", llm.TypeOpenAI, "https://x.example.com/" + strings.Repeat("a", 500), "", MsgConnBaseURL},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := CheckBaseURL(c.typ, c.raw, hosts)
			if c.wantErr != "" {
				if !isValue(err, c.wantErr) {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("CheckBaseURL = %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

// The add modal's rules (PRD p.31) and what is stored: the key sealed,
// only its mask shown, one audit row naming the fields.
func TestConnectionCreate(t *testing.T) {
	cases := []struct {
		name    string
		in      ConnectionInput
		wantErr string
		check   func(t *testing.T, f *aiFixture, c *ConnectionView)
	}{
		{name: "name required", in: ConnectionInput{Type: llm.TypeOpenAI, Name: "  ", APIKey: strp("sk-1234567890ab")}, wantErr: MsgConnName},
		{name: "name too long", in: ConnectionInput{Type: llm.TypeOpenAI, Name: strings.Repeat("n", 61), APIKey: strp("k")}, wantErr: MsgConnNameLen},
		{name: "name taken ignoring case", in: ConnectionInput{Type: llm.TypeOpenAI, Name: "existing", APIKey: strp("k")}, wantErr: MsgConnNameTaken},
		{name: "key required", in: ConnectionInput{Type: llm.TypeClaude, Name: "Claude"}, wantErr: MsgConnKey},
		{name: "compatible base URL required", in: ConnectionInput{Type: llm.TypeCompatible, Name: "vLLM"}, wantErr: MsgConnBase},
		{name: "compatible without a key", in: ConnectionInput{Type: llm.TypeCompatible, Name: "vLLM", BaseURL: "http://vllm.internal/v1"},
			check: func(t *testing.T, f *aiFixture, c *ConnectionView) {
				if c.APIKeyEnc != nil || c.KeyMask != nil || c.Status != model.ConnNotTested {
					t.Fatalf("stored %+v", c.AIConnection)
				}
			}},
		{name: "key sealed, mask shown, audited", in: ConnectionInput{Type: llm.TypeOpenRouter, Name: " OpenRouter ", APIKey: strp("sk-or-v1-secretkey9f2d")},
			check: func(t *testing.T, f *aiFixture, c *ConnectionView) {
				if c.Name != "OpenRouter" || *c.KeyMask != "sk-…9f2d" || c.BaseURL != "https://openrouter.ai/api/v1" {
					t.Fatalf("stored %+v", c.AIConnection)
				}
				if strings.Contains(string(c.APIKeyEnc), "secretkey") {
					t.Fatal("key stored in plain text")
				}
				if key, err := f.box.Open(c.APIKeyEnc); err != nil || key != "sk-or-v1-secretkey9f2d" {
					t.Fatalf("sealed key opens to %q, %v", key, err)
				}
				a := f.repo.audits[len(f.repo.audits)-1]
				if *a.Subject != "OpenRouter" || !reflect.DeepEqual(a.Fields, []string{"type", "name", "base_url", "api_key"}) {
					t.Fatalf("audit %+v", a)
				}
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			f.add(t, "Existing", llm.TypeOpenAI, "sk-existing-1234")
			got, err := f.svc.CreateConnection(context.Background(), f.admin, c.in)
			if c.wantErr != "" {
				if !isValue(err, c.wantErr) {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			c.check(t, f, got)
		})
	}
}

// Edit: a blank key keeps the stored one; a new type, key or address is
// Not tested again, a new name alone is not.
func TestConnectionEdit(t *testing.T) {
	cases := []struct {
		name       string
		in         ConnectionInput
		wantErr    string
		wantStatus string
		wantFields []string
		wantKey    string
	}{
		{name: "rename only keeps the status", in: ConnectionInput{Type: llm.TypeOpenAI, Name: "Renamed"},
			wantStatus: model.ConnConnected, wantFields: []string{"name"}, wantKey: "sk-original-1234"},
		{name: "blank key kept, new address untested", in: ConnectionInput{Type: llm.TypeOpenAI, Name: "Main", APIKey: strp(" "), BaseURL: "https://proxy.example.com/v1"},
			wantStatus: model.ConnNotTested, wantFields: []string{"base_url"}, wantKey: "sk-original-1234"},
		{name: "new key untested", in: ConnectionInput{Type: llm.TypeOpenAI, Name: "Main", APIKey: strp("sk-replaced-5678")},
			wantStatus: model.ConnNotTested, wantFields: []string{"api_key"}, wantKey: "sk-replaced-5678"},
		{name: "another type untested", in: ConnectionInput{Type: llm.TypeOpenRouter, Name: "Main"},
			wantStatus: model.ConnNotTested, wantFields: []string{"type", "base_url"}, wantKey: "sk-original-1234"},
		{name: "name taken by another", in: ConnectionInput{Type: llm.TypeOpenAI, Name: "OTHER"}, wantErr: MsgConnNameTaken},
		{name: "http address refused", in: ConnectionInput{Type: llm.TypeOpenAI, Name: "Main", BaseURL: "http://example.com"}, wantErr: MsgConnHTTPS},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			main := f.add(t, "Main", llm.TypeOpenAI, "sk-original-1234")
			f.add(t, "Other", llm.TypeOpenAI, "sk-other-12345")
			f.repo.conns[0].Status = model.ConnConnected
			f.repo.audits = nil
			got, err := f.svc.UpdateConnection(context.Background(), f.admin, main.ID, c.in)
			if c.wantErr != "" {
				if !isValue(err, c.wantErr) {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			key, _ := f.box.Open(got.APIKeyEnc)
			if got.Status != c.wantStatus || key != c.wantKey || !reflect.DeepEqual(f.repo.audits[0].Fields, c.wantFields) {
				t.Fatalf("status %q key %q audit %v", got.Status, key, f.repo.audits)
			}
		})
	}
	t.Run("switching to a type that needs a key", func(t *testing.T) {
		f := newAIFixture(t)
		vllm, err := f.svc.CreateConnection(context.Background(), f.admin, ConnectionInput{Type: llm.TypeCompatible, Name: "vLLM", BaseURL: "http://vllm.internal/v1"})
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.svc.UpdateConnection(context.Background(), f.admin, vllm.ID, ConnectionInput{Type: llm.TypeOpenAI, Name: "vLLM"})
		if !isValue(err, MsgConnKey) {
			t.Fatalf("err = %v, want %q", err, MsgConnKey)
		}
	})
}

func TestJoinAnd(t *testing.T) {
	cases := []struct {
		name  string
		names []string
		want  string
	}{
		{"one", []string{"Chat model"}, "Chat model"},
		{"two", []string{"Chat model", "Essay grader"}, "Chat model and Essay grader"},
		{"three", []string{"Chat model", "ICAP classifier", "Essay grader"}, "Chat model, ICAP classifier and Essay grader"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := joinAnd(c.names); got != c.want {
				t.Fatalf("joinAnd = %q, want %q", got, c.want)
			}
		})
	}
}

// P-3: a connection a job uses cannot be removed; the refusal names the
// jobs.
func TestConnectionRemove(t *testing.T) {
	cases := []struct {
		name     string
		useAs    []string // jobs pointed at the connection first
		wantUsed []string
	}{
		{"unused is removed", nil, nil},
		{"used by the chat model", []string{JobChat}, []string{JobChat}},
		{"used by two jobs", []string{JobChat, JobEssay}, []string{JobChat, JobEssay}},
		{"used by all three", []string{JobChat, JobICAP, JobEssay}, []string{JobChat, JobICAP, JobEssay}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			conn := f.add(t, "Main", llm.TypeOpenAI, "sk-original-1234")
			for _, job := range c.useAs {
				id := conn.ID
				switch job {
				case JobChat:
					f.repo.settings.ChatConnectionID = &id
				case JobICAP:
					f.repo.settings.ICAPConnectionID = &id
				case JobEssay:
					f.repo.settings.EssayConnectionID = &id
				}
			}
			err := f.svc.DeleteConnection(context.Background(), f.admin, conn.ID)
			if c.wantUsed == nil {
				if err != nil || len(f.repo.conns) != 0 {
					t.Fatalf("err %v, %d left", err, len(f.repo.conns))
				}
				return
			}
			var inUse *ConnectionInUseError
			if !errors.As(err, &inUse) || !reflect.DeepEqual(inUse.UsedBy, c.wantUsed) || len(f.repo.conns) != 1 {
				t.Fatalf("err = %v", err)
			}
			want := "Main is used by the " + joinAnd(c.wantUsed) + ". Choose another connection for that job and save first."
			if inUse.Error() != want {
				t.Fatalf("message %q, want %q", inUse.Error(), want)
			}
		})
	}
	t.Run("unknown connection", func(t *testing.T) {
		f := newAIFixture(t)
		if err := f.svc.DeleteConnection(context.Background(), f.admin, uuid.New()); !isValue(err, MsgNoConnection) {
			t.Fatalf("err = %v", err)
		}
	})
}

// PRD p.31: Test shows "Responded in … ms" or why it failed, and sets the
// status.
func TestConnectionTest(t *testing.T) {
	cases := []struct {
		name       string
		testErr    error
		breakKey   bool
		wantStatus string
		wantMsg    string
	}{
		{"responds", nil, false, model.ConnConnected, "Responded in 42 ms"},
		{"key refused", &litellm.Error{Type: litellm.ErrorTypeAuth, StatusCode: 401}, false, model.ConnUnreachable, "The provider refused the key."},
		{"host unreachable", errors.New("dial tcp: no such host"), false, model.ConnUnreachable, "Could not reach api.openai.com."},
		{"key unreadable", nil, true, model.ConnUnreachable, "The stored key cannot be read. Enter the key again."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			f.testErr = c.testErr
			conn := f.add(t, "Main", llm.TypeOpenAI, "sk-original-1234")
			if c.breakKey {
				f.repo.conns[0].APIKeyEnc = []byte{9, 9, 9}
			}
			got, err := f.svc.TestConnection(context.Background(), f.admin, conn.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != c.wantStatus || got.StatusMessage == nil || *got.StatusMessage != c.wantMsg || got.TestedAt == nil {
				t.Fatalf("status %q message %v", got.Status, got.StatusMessage)
			}
		})
	}
}

// One Save checks every section (P-4, P-5), versions a changed prompt and
// writes one audit row with the changed fields; nothing changed writes
// nothing (PRD p.31).
func TestSettingsSave(t *testing.T) {
	type state struct {
		f    *aiFixture
		conn uuid.UUID
	}
	chat := func(s state) *ChatInput {
		id := s.conn
		return &ChatInput{ConnectionID: &id, Model: strp("m1"), Temperature: 1, MaxTokens: 1024, Multimodal: true}
	}
	cases := []struct {
		name       string
		in         func(s state) SettingsInput
		wantErr    string
		wantFields []string
		requeue    func() (int, error) // what queueing the Failed chats again answers; nil is none
		check      func(t *testing.T, s state, v *SettingsView)
	}{
		{name: "a failed re-queue does not undo the save", in: func(s state) SettingsInput {
			return SettingsInput{ICAP: &PromptInput{Prompt: "new icap"}}
		}, wantFields: []string{"icap.prompt"}, requeue: func() (int, error) { return 0, errDB }},
		{name: "failed chats are queued again", in: func(s state) SettingsInput {
			return SettingsInput{ICAP: &PromptInput{Prompt: "new icap"}}
		}, wantFields: []string{"icap.prompt"}, requeue: func() (int, error) { return 2, nil }},
		{name: "temperature above 1", in: func(s state) SettingsInput { c := chat(s); c.Temperature = 1.1; return SettingsInput{Chat: c} }, wantErr: MsgTemperature},
		{name: "temperature below 0", in: func(s state) SettingsInput { c := chat(s); c.Temperature = -0.1; return SettingsInput{Chat: c} }, wantErr: MsgTemperature},
		{name: "max tokens below 256", in: func(s state) SettingsInput { c := chat(s); c.MaxTokens = 255; return SettingsInput{Chat: c} }, wantErr: MsgMaxTokens},
		{name: "max tokens above 8192", in: func(s state) SettingsInput { c := chat(s); c.MaxTokens = 8193; return SettingsInput{Chat: c} }, wantErr: MsgMaxTokens},
		{name: "model without a connection", in: func(s state) SettingsInput { c := chat(s); c.ConnectionID = nil; return SettingsInput{Chat: c} }, wantErr: MsgChooseConn},
		{name: "connection without a model", in: func(s state) SettingsInput { c := chat(s); c.Model = strp(" "); return SettingsInput{Chat: c} }, wantErr: MsgModelID},
		{name: "model ID too long", in: func(s state) SettingsInput {
			c := chat(s)
			c.Model = strp(strings.Repeat("m", 201))
			return SettingsInput{Chat: c}
		}, wantErr: MsgModelIDLen},
		{name: "connection gone", in: func(s state) SettingsInput {
			c := chat(s)
			id := uuid.New()
			c.ConnectionID = &id
			return SettingsInput{Chat: c}
		}, wantErr: MsgConnGone},
		{name: "empty prompt", in: func(s state) SettingsInput { return SettingsInput{ICAP: &PromptInput{Prompt: "  "}} }, wantErr: MsgPromptEmpty},
		{name: "prompt too long", in: func(s state) SettingsInput {
			return SettingsInput{Essay: &PromptInput{Prompt: strings.Repeat("p", 20_001)}}
		}, wantErr: MsgPromptLen},
		{name: "nothing changed writes nothing", in: func(s state) SettingsInput {
			return SettingsInput{ICAP: &PromptInput{Prompt: "saved icap"}}
		}, wantFields: nil},
		{name: "chat model set", in: func(s state) SettingsInput { c := chat(s); c.Temperature = 0.4; return SettingsInput{Chat: c} },
			wantFields: []string{"chat.connection", "chat.model", "chat.temperature"},
			check: func(t *testing.T, s state, v *SettingsView) {
				if *v.Chat.Model != "m1" || v.Chat.Temperature != 0.4 || *v.Chat.ConnectionID != s.conn {
					t.Fatalf("chat %+v", v.Chat)
				}
			}},
		{name: "changed prompt is the next version", in: func(s state) SettingsInput {
			id := s.conn
			return SettingsInput{ICAP: &PromptInput{ConnectionID: &id, Model: strp("m2"), Prompt: "new icap"}}
		}, wantFields: []string{"icap.connection", "icap.model", "icap.prompt"},
			check: func(t *testing.T, s state, v *SettingsView) {
				if v.ICAP.Version != 3 || v.ICAP.Prompt != "new icap" || v.ICAP.DefaultPrompt != DefaultICAPPrompt {
					t.Fatalf("icap %+v", v.ICAP)
				}
			}},
		{name: "first save of the default essay prompt is version 1", in: func(s state) SettingsInput {
			return SettingsInput{Essay: &PromptInput{Prompt: DefaultEssayPrompt}}
		}, wantFields: []string{"essay.prompt"},
			check: func(t *testing.T, s state, v *SettingsView) {
				if v.Essay.Version != 1 || v.Essay.Prompt != DefaultEssayPrompt {
					t.Fatalf("essay %+v", v.Essay)
				}
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			conn := f.add(t, "Main", llm.TypeOpenAI, "sk-original-1234")
			// Tested: only such a connection can be chosen (flow 9).
			f.repo.conns[0].Status = model.ConnConnected
			f.repo.prompts = []model.AIPrompt{{Kind: model.PromptICAP, Version: 1, Text: "old icap"}, {Kind: model.PromptICAP, Version: 2, Text: "saved icap"}}
			f.repo.audits = nil
			s := state{f: f, conn: conn.ID}
			requeued := 0
			f.svc.OnICAPChange(func(context.Context) (int, error) {
				requeued++
				if c.requeue == nil {
					return 0, nil
				}
				return c.requeue()
			})
			v, err := f.svc.Save(context.Background(), f.admin, c.in(s))
			if c.wantErr != "" {
				if !isValue(err, c.wantErr) {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				if len(f.repo.audits) != 0 {
					t.Fatal("refused save was audited")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			if len(f.repo.audits) > 0 {
				got = f.repo.audits[0].Fields
				if *f.repo.audits[0].Actor != f.admin.ID || f.repo.audits[0].Area != model.AuditSettings {
					t.Fatalf("audit %+v", f.repo.audits[0])
				}
			}
			if !reflect.DeepEqual(got, c.wantFields) {
				t.Fatalf("audited %v, want %v", got, c.wantFields)
			}
			// D-028 Q-3: a changed ICAP connection, model or prompt queues
			// the Failed classifications again; nothing else does.
			wantRequeue := 0
			for _, f := range c.wantFields {
				if strings.HasPrefix(f, "icap.") {
					wantRequeue = 1
				}
			}
			if requeued != wantRequeue {
				t.Errorf("failed classifications re-queued %d times, want %d", requeued, wantRequeue)
			}
			if c.check != nil {
				c.check(t, s, v)
			}
		})
	}
}

// The tutor reads the Chat model on every reply; none set is a ConfigError
// (the chat answers 502).
func TestChatTarget(t *testing.T) {
	cases := []struct {
		name    string
		set     bool
		wantErr string
	}{
		{"nothing set", false, MsgNoChatModel},
		{"set", true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			conn := f.add(t, "Main", llm.TypeOpenRouter, "sk-or-v1-secretkey9f2d")
			if c.set {
				id := conn.ID
				f.repo.settings.ChatConnectionID, f.repo.settings.ChatModel = &id, strp("vendor/model:free")
				f.repo.settings.ChatTemperature, f.repo.settings.ChatMaxTokens = 0.3, 2048
			}
			got, err := f.svc.ChatTarget(context.Background())
			if c.wantErr != "" {
				var ce *llm.ConfigError
				if !errors.As(err, &ce) || ce.Msg != c.wantErr {
					t.Fatalf("err = %v", err)
				}
				return
			}
			want := llm.Target{Type: llm.TypeOpenRouter, APIKey: "sk-or-v1-secretkey9f2d", BaseURL: "https://openrouter.ai/api/v1",
				Model: "vendor/model:free", Temperature: got.Temperature, MaxTokens: 2048}
			if err != nil || !reflect.DeepEqual(got, want) || *got.Temperature != 0.3 {
				t.Fatalf("target %+v, %v", got, err)
			}
		})
	}
}

// D-027 Q-2: the .env.be provider is imported once, with the Chat model's
// limits brought into range, and the prompts start at version 1.
func TestAISettingsStart(t *testing.T) {
	temp := 1.7
	env := llm.Target{Type: llm.TypeOpenRouter, APIKey: "sk-or-v1-envkey00001234", Model: "vendor/free", Temperature: &temp, MaxTokens: 100}
	cases := []struct {
		name      string
		envOK     bool
		existing  bool
		wantConns int
		wantChat  bool
	}{
		{"imports into an empty table", true, false, 1, true},
		{"never twice", true, true, 1, false},
		{"nothing usable in .env.be", false, false, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			if c.existing {
				f.add(t, "Main", llm.TypeOpenAI, "sk-original-1234")
			}
			f.svc.Start(context.Background(), env, c.envOK, true)
			f.svc.Start(context.Background(), env, c.envOK, true)
			if len(f.repo.conns) != c.wantConns || (f.repo.settings.ChatConnectionID != nil) != c.wantChat {
				t.Fatalf("conns %d chat %v", len(f.repo.conns), f.repo.settings.ChatConnectionID)
			}
			if f.repo.latest(model.PromptICAP) != 1 || f.repo.latest(model.PromptEssay) != 1 {
				t.Fatalf("prompts %+v", f.repo.prompts)
			}
			if !c.wantChat {
				return
			}
			s, conn := f.repo.settings, f.repo.conns[0]
			if conn.Name != "OpenRouter (from .env.be)" || *conn.KeyMask != "sk-…1234" || s.ChatTemperature != 1 || s.ChatMaxTokens != 256 ||
				!s.ChatMultimodal || *s.ICAPModel != "vendor/free" || *s.EssayConnectionID != conn.ID {
				t.Fatalf("imported %+v / %+v", conn, s)
			}
			if key, _ := f.box.Open(conn.APIKeyEnc); key != env.APIKey {
				t.Fatal("imported key does not open")
			}
		})
	}
}
