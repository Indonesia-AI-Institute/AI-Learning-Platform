package service

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
)

const (
	connByID   = `FROM "ai_connections" WHERE id = $1`
	settingsID = `FROM "school_settings" WHERE id = 1`
	promptOf   = `FROM "ai_prompts" WHERE kind = $1`
)

// settingsRows is a school whose three jobs use one tested connection and
// whose web tools are on, all with keys the test key opens (or, unreadable,
// keys sealed with another one).
func settingsRows(t *testing.T, unreadable bool) []step {
	t.Helper()
	sealed, err := newRig(t, dbtest.NewWorld().DB).box.Seal("sk-stored-key-0001")
	if err != nil {
		t.Fatal(err)
	}
	if unreadable {
		sealed[len(sealed)-1] ^= 1
	}
	return []step{
		q(settingsID, row{"id": 1, "chat_connection_id": idConn, "chat_model": "m", "chat_temperature": 0.5, "chat_max_tokens": 1024,
			"icap_connection_id": idConn, "icap_model": "m", "essay_connection_id": idConn, "essay_model": "m",
			"web_search_enabled": true, "web_search_provider": model.SearchTavily, "web_search_key_enc": sealed, "web_search_key_mask": "sk-…0001",
			"web_search_results": 5, "web_search_engine_id": "cx",
			"web_fetch_enabled": true, "web_fetch_mode": model.FetchReader, "web_fetch_reader": model.ReaderJina, "web_fetch_key_enc": sealed,
			"web_fetch_key_mask": "sk-…0001", "web_fetch_timeout": 15, "web_fetch_max_mb": 2}),
		q(connByID, row{"id": idConn, "name": "Main", "type": llm.TypeOpenAI, "base_url": "https://api.openai.com/v1",
			"api_key_enc": sealed, "status": model.ConnConnected}),
		q(`SELECT * FROM "ai_connections" ORDER BY`, row{"id": idConn, "name": "Main"}),
		q(promptOf, row{"kind": model.PromptICAP, "version": 1, "text": "P"}),
	}
}

var openAI = ConnectionInput{Type: llm.TypeOpenAI, Name: "Main"}

// jobSettings has one section of each kind, the prompts as they are.
var jobSettings = SettingsInput{
	Chat: &ChatInput{ConnectionID: &idConn, Model: ptr("m2"), Temperature: 0.2, MaxTokens: 2048},
	ICAP: &PromptInput{ConnectionID: &idConn, Model: ptr("m2"), Prompt: "P"},
}

// The settings pages, the connections and what the jobs read: a failed
// statement reaches the caller.
func TestSettingsDatabaseFailures(t *testing.T) {
	stored := settingsRows(t, false)
	job := func(kind string) func(r *rig) error {
		return func(r *rig) error {
			target, prompt, version, err := r.settings.JobTarget(bg, kind)
			if err == nil && (target.Model != "m" || target.APIKey != "sk-stored-key-0001" || prompt != "P" || version != 1) {
				t.Errorf("target %+v, prompt %q v%d", target, prompt, version)
			}
			return err
		}
	}
	sweep(t, []dbCase{
		{"connections", stored, func(r *rig) error {
			got, err := r.settings.Connections(bg)
			if err == nil && (len(got) != 1 || len(got[0].UsedBy) != 3) {
				t.Errorf("connections %+v", got)
			}
			return err
		}, nil},
		{"add a connection", nil, func(r *rig) error {
			return only(r.settings.CreateConnection(bg, admin, ConnectionInput{Type: llm.TypeOpenAI, Name: "New", APIKey: ptr("sk-new-key-00001")}))
		}, nil},
		{"edit a connection in use", stored, func(r *rig) error {
			return only(r.settings.UpdateConnection(bg, admin, idConn, ConnectionInput{Type: llm.TypeOpenAI, Name: "Main", BaseURL: "https://proxy.example/v1"}))
		}, nil},
		{"remove a connection", []step{q(settingsID, row{"id": 1}), stored[1]},
			func(r *rig) error { return r.settings.DeleteConnection(bg, admin, idConn) }, nil},
		{"test a connection", stored, func(r *rig) error { return only(r.settings.TestConnection(bg, admin, idConn)) }, nil},
		{"read", stored, func(r *rig) error { return only(r.settings.Get(bg)) }, nil},
		{"save", stored, func(r *rig) error { return only(r.settings.Save(bg, admin, jobSettings)) }, nil},
		{"chat target", stored, func(r *rig) error {
			target, err := r.settings.ChatTarget(bg)
			if err == nil && (target.MaxTokens != 1024 || *target.Temperature != 0.5) {
				t.Errorf("target %+v", target)
			}
			return err
		}, nil},
		{"ICAP target", stored, job(model.PromptICAP), nil},
		{"essay target", stored, job(model.PromptEssay), nil},
		{"web tools", stored, func(r *rig) error {
			w, err := r.settings.WebTools(bg)
			if err == nil && (w.Search.EngineID != "cx" || w.Search.Key == "" || w.Fetch.Key == "") {
				t.Errorf("tools %+v", w)
			}
			return err
		}, nil},
		{"web switches", stored, func(r *rig) error {
			search, fetch, err := r.settings.WebAvailable(bg)
			if err == nil && (!search || !fetch) {
				t.Errorf("available %v, %v", search, fetch)
			}
			return err
		}, nil},
		// An invalid draft is answered without a search or a fetch.
		{"test search", stored, func(r *rig) error {
			return only(r.settings.TestSearch(bg, WebSearchInput{Enabled: true, Provider: model.SearchTavily, Results: 99}, "x"))
		}, nil},
		{"test fetch", stored, func(r *rig) error {
			return only(r.settings.TestFetch(bg, WebFetchInput{Enabled: true, Timeout: 99}, "https://x.id"))
		}, nil},
	})
}

func TestSettingsRefusals(t *testing.T) {
	stored, unreadable := settingsRows(t, false), settingsRows(t, true)
	noConn := append([]step{q(connByID)}, stored...)
	empty := []step{q(settingsID, row{"id": 1})}
	config := func(part string) func(error) bool {
		return func(err error) bool {
			var ce *llm.ConfigError
			return errors.As(err, &ce) && strings.Contains(ce.Msg, part)
		}
	}
	failed := func(err error) bool { _, isValue := IsValueError(err); return err != nil && !isValue }
	job := func(r *rig) error { _, _, _, err := r.settings.JobTarget(bg, model.PromptICAP); return err }
	chat := func(r *rig) error { return only(r.settings.ChatTarget(bg)) }
	essay := func(in PromptInput) func(r *rig) error {
		return func(r *rig) error { return only(r.settings.Save(bg, admin, SettingsInput{Essay: &in})) }
	}
	refuse(t, []refusal{
		{"edit a missing connection", noConn, func(r *rig) error { return only(r.settings.UpdateConnection(bg, admin, idConn, openAI)) }, valueIs(MsgNoConnection)},
		{"edit without a name", stored, func(r *rig) error {
			return only(r.settings.UpdateConnection(bg, admin, idConn, ConnectionInput{Type: llm.TypeOpenAI}))
		}, valueIs(MsgConnName)},
		{"edit into an http address", stored, func(r *rig) error {
			return only(r.settings.UpdateConnection(bg, admin, idConn, ConnectionInput{Type: llm.TypeOpenAI, Name: "Main", BaseURL: "http://x.id"}))
		}, valueIs(MsgConnHTTPS)},
		{"edit a type that needs a key", []step{q(connByID, row{"id": idConn, "name": "Main", "type": llm.TypeCompatible})},
			func(r *rig) error { return only(r.settings.UpdateConnection(bg, admin, idConn, openAI)) }, valueIs(MsgConnKey)},
		{"edit one in use whose key cannot be read", unreadable, func(r *rig) error {
			return only(r.settings.UpdateConnection(bg, admin, idConn, ConnectionInput{Type: llm.TypeOpenAI, Name: "Main", BaseURL: "https://proxy.example/v1"}))
		}, failed},
		{"remove a missing connection", noConn, func(r *rig) error { return r.settings.DeleteConnection(bg, admin, idConn) }, valueIs(MsgNoConnection)},
		{"test a missing connection", noConn, func(r *rig) error { return only(r.settings.TestConnection(bg, admin, idConn)) }, valueIs(MsgNoConnection)},

		{"a job without its model", empty, job, config("No model is set for the icap job")},
		{"a job whose connection is gone", noConn, job, config("no longer exists")},
		{"a job whose key cannot be read", unreadable, job, failed},
		{"a chat whose connection is gone", noConn, chat, config(MsgNoChatModel)},
		{"a chat whose key cannot be read", unreadable, chat, config("The key of connection Main cannot be read")},

		{"save a grader without a model", stored, essay(PromptInput{ConnectionID: &idConn, Prompt: "P"}), valueIs(MsgModelID)},
		{"save a grader without a prompt", stored, essay(PromptInput{ConnectionID: &idConn, Model: ptr("m"), Prompt: " "}), valueIs(MsgPromptEmpty)},
		{"save a model name that is too long", stored, essay(PromptInput{ConnectionID: &idConn, Model: ptr(strings.Repeat("m", 201)), Prompt: "P"}), valueIs(MsgModelIDLen)},
	})
}

// A new key is sealed before it is stored; without a random source it is
// not stored at all.
func TestSealingNeedsRandom(t *testing.T) {
	stored := settingsRows(t, false)
	withoutRandom(t)
	key := ptr("sk-new-key-00001")
	search := WebSearchInput{Enabled: true, Provider: model.SearchTavily, Results: 5, APIKey: key}
	fetch := WebFetchInput{Enabled: true, Mode: model.FetchReader, Reader: model.ReaderJina, Timeout: 5, MaxMB: 1, APIKey: key}
	withKey := openAI
	withKey.APIKey = key
	failed := func(err error) bool { return errors.Is(err, errReset) }
	refuse(t, []refusal{
		{"add a connection", nil, func(r *rig) error { return only(r.settings.CreateConnection(bg, admin, withKey)) }, failed},
		{"edit a connection", stored, func(r *rig) error { return only(r.settings.UpdateConnection(bg, admin, idConn, withKey)) }, failed},
		{"test search", stored, func(r *rig) error { return only(r.settings.TestSearch(bg, search, "x")) }, failed},
		{"test fetch", stored, func(r *rig) error { return only(r.settings.TestFetch(bg, fetch, "https://x.id")) }, failed},
		{"save search", stored, func(r *rig) error {
			return only(r.settings.Save(bg, admin, SettingsInput{Web: &WebInput{Search: &search}}))
		}, failed},
	})
	t.Run("import from .env.be", func(t *testing.T) {
		w := dbtest.NewWorld()
		newRig(t, w.DB).settings.Start(bg, llm.Target{Type: llm.TypeOpenAI, APIKey: *key, Model: "m"}, true, false)
		if n := w.Sent(`INSERT INTO "ai_connections"`); n != 0 {
			t.Fatalf("stored %d connections", n)
		}
	})
}

// A setting that cannot be read turns the feature off; the start never
// fails on one.
func TestSettingsFallbacks(t *testing.T) {
	down := q(settingsID).Fails(errDB)
	for _, c := range []struct {
		name  string
		steps []step
		check func(r *rig) bool
	}{
		{"images are off while Settings cannot be read", []step{down}, func(r *rig) bool { return !r.settings.ChatMultimodal(bg) }},
		{"images as set", []step{q(settingsID, row{"id": 1, "chat_multimodal": true})}, func(r *rig) bool { return r.settings.ChatMultimodal(bg) }},
		{"web tools are off when their keys cannot be read", settingsRows(t, true), func(r *rig) bool {
			w, err := r.settings.WebTools(bg)
			return err == nil && w.Search == nil && w.Fetch == nil
		}},
		{"start goes on after failures", []step{x(`INSERT INTO ai_prompts`, 0).Fails(errDB), x(`INSERT INTO "ai_connections"`, 0).Fails(errDB)}, func(r *rig) bool {
			r.settings.Start(bg, llm.Target{Type: llm.TypeOpenAI, APIKey: "sk-env-key-00001", Model: "m"}, true, false)
			return true
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if !c.check(newRig(t, dbtest.NewWorld(c.steps...).DB)) {
				t.Fatal("not as expected")
			}
		})
	}
}

// Whose key a web draft uses: a new one, the stored one of the same
// provider, or none.
func TestWebDraftKeys(t *testing.T) {
	r := newRig(t, dbtest.NewWorld().DB)
	good, err := r.box.Seal("stored-key-0001")
	if err != nil {
		t.Fatal(err)
	}
	bad := append([]byte{}, good...)
	bad[len(bad)-1] ^= 1
	for _, c := range []struct {
		name    string
		stored  []byte
		search  *WebSearchInput
		fetch   *WebFetchInput
		wantKey string
		wantErr string
	}{
		{"the stored search key", good, searchDraft(func(i *WebSearchInput) { i.APIKey = nil }), nil, "stored-key-0001", ""},
		{"a stored search key that cannot be read", bad, searchDraft(func(i *WebSearchInput) { i.APIKey = nil }), nil, "", MsgConnKey},
		{"a search engine ID that is too long", good, searchDraft(func(i *WebSearchInput) { i.EngineID = strings.Repeat("x", MaxEngineIDLen+1) }), nil, "", MsgWebEngineID},
		{"the stored reader key", good, nil, fetchDraft(func(i *WebFetchInput) { i.Mode = model.FetchReader }), "stored-key-0001", ""},
		{"a stored reader key that cannot be read", bad, nil, fetchDraft(nil), "", MsgWebReaderKey},
		{"another reader starts without a key", good, nil, fetchDraft(func(i *WebFetchInput) { i.Reader = model.ReaderFirecrwl }), "", ""},
		{"another reader needs its own key", good, nil, fetchDraft(func(i *WebFetchInput) { i.Mode, i.Reader = model.FetchReader, model.ReaderFirecrwl }), "", MsgWebReaderKey},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := &model.SchoolSettings{WebSearchProvider: model.SearchTavily, WebSearchKeyEnc: c.stored, WebFetchReader: model.ReaderJina, WebFetchKeyEnc: c.stored}
			var key string
			var err error
			if c.search != nil {
				_, key, err = r.settings.draftSearch(st, c.search)
			} else {
				_, key, err = r.settings.draftFetch(st, c.fetch)
			}
			if c.wantErr != "" {
				if !isValue(err, c.wantErr) {
					t.Fatalf("got %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil || key != c.wantKey {
				t.Fatalf("key %q, %v; want %q", key, err, c.wantKey)
			}
		})
	}
}

// The size under Test fetch: whole kilobytes, then megabytes.
func TestSizeText(t *testing.T) {
	for _, c := range []struct {
		name string
		n    int
		want string
	}{
		{"a few bytes", 10, "1 KB"},
		{"kilobytes", 38_900, "38 KB"},
		{"megabytes", 3 << 19, "1.5 MB"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := sizeText(c.n); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

// One call of a background job to its provider.
func TestJobCaller(t *testing.T) {
	for _, c := range []struct {
		name, model string
		status      int
		body        string
		want        string
		wantErr     bool
	}{
		{"a reply", "m", 200, `{"id":"1","model":"m","choices":[{"message":{"role":"assistant","content":"Hi"},"finish_reason":"stop"}]}`, "Hi", false},
		{"an empty reply", "m", 200, `{"id":"1","model":"m","choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"a","type":"function","function":{"name":"f","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`, "", false},
		{"the provider refuses", "m", 400, `{"error":{"message":"bad request"}}`, "", true},
		{"no model", "", 200, ``, "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			}))
			defer srv.Close()
			got, err := NewJobCaller(llm.Options{})(bg, llm.Target{Type: llm.TypeCompatible, BaseURL: srv.URL, Model: c.model}, []llm.Message{{Role: "user", Content: "x"}})
			if got != c.want || (err != nil) != c.wantErr {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

// Without a model the item waits for one; any other failure to read the
// settings fails the job, which is retried.
func TestJobTargetsFailures(t *testing.T) {
	other := errors.New("settings cannot be read")
	pending := []step{
		q(chatByID, plus(plus(doneRow, "ai_status", model.ICAPPending), "ai_queued_at", clock)), q(taskByID, taskRow),
		q(`FROM "chat_histories"`, row{"id": idMessage, "role": model.MessageRoleUser, "content": "Why?", "created_at": clock}),
		q(`FROM "literacy_answers"`, row{"id": idAnswer, "attempt_id": idAttempt, "q_type": model.LiteracyEssay, "q_max_score": 10, "essay_text": "x", "grading_status": model.EssayPending}),
		q(attemptByID, submittedAttempt),
	}
	for _, c := range []struct {
		name string
		err  error
		want error
	}{
		{"no model", &llm.ConfigError{Msg: "none"}, nil},
		{"another failure", other, other},
	} {
		for kind, call := range map[string]func(db *repositories) error{
			"icap": func(db *repositories) error {
				return NewICAPService(db.icap, icapTargets(c.err), (&fakeModel{}).call).Classify(bg, idChat, false)
			},
			"essay": func(db *repositories) error {
				return NewEssayGradingService(db.essays, essayTargets(c.err), (&fakeModel{}).call).Grade(bg, idAnswer, false)
			},
		} {
			t.Run(kind+" "+c.name, func(t *testing.T) {
				if err := call(newRepositories(dbtest.NewWorld(pending...).DB)); !errors.Is(err, c.want) {
					t.Fatalf("got %v, want %v", err, c.want)
				}
			})
		}
	}
}
