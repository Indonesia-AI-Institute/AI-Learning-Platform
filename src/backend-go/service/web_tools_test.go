package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/agent"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/web"
)

// fakeWeb answers the tools: a search returns results named after the
// query, a fetch a page, and either fails when asked to.
type fakeWeb struct {
	searches, fetches []string
	results           int
}

func (f *fakeWeb) Search(_ context.Context, _ web.SearchConfig, q string) ([]web.Result, error) {
	f.searches = append(f.searches, q)
	if q == "fail" {
		return nil, errors.New("Tavily answered 401: bad key")
	}
	if q == "nothing" {
		return nil, nil
	}
	n := f.results
	if n == 0 {
		n = 2
	}
	var out []web.Result
	for i := range n {
		out = append(out, web.Result{Title: fmt.Sprintf("%s %d", q, i), URL: fmt.Sprintf("https://%s.org/%d", q, i), Snippet: "s"})
	}
	return out, nil
}

func (f *fakeWeb) Fetch(_ context.Context, _ web.FetchConfig, raw string, _ *web.Robots) (*web.Page, error) {
	f.fetches = append(f.fetches, raw)
	if strings.Contains(raw, "10.0.0.1") {
		return nil, &web.BlockedError{Msg: web.MsgBlockedPrivate}
	}
	if strings.Contains(raw, "down.org") {
		return nil, errors.New("The page answered 503.")
	}
	return &web.Page{URL: raw, Title: "Page " + raw, Text: "page text"}, nil
}

// toolAgent answers each round from its script; a round past the script
// answers "done".
type toolAgent struct {
	script []roundReply
	rounds int
	tools  [][]string
	convos [][]llm.Message
}

type roundReply struct {
	calls []llm.ToolCall
	text  string
	err   error
}

func (a *toolAgent) GenerateTools(_ context.Context, msgs []llm.Message, tools []llm.Tool) (*llm.Response, error) {
	var names []string
	for _, t := range tools {
		names = append(names, t.Name)
	}
	a.tools, a.convos = append(a.tools, names), append(a.convos, msgs)
	r := roundReply{text: "done"}
	if a.rounds < len(a.script) {
		r = a.script[a.rounds]
	}
	a.rounds++
	if r.err != nil {
		return nil, r.err
	}
	resp := &llm.Response{ToolCalls: r.calls, Usage: &llm.Usage{PromptTokens: 10, CompletionTokens: 1}}
	if r.text != "" {
		resp.Content = &r.text
	}
	return resp, nil
}

func search(id, q string) llm.ToolCall {
	return llm.ToolCall{ID: id, Name: ToolWebSearch, Arguments: fmt.Sprintf(`{"query":%q}`, q)}
}

func fetch(id, u string) llm.ToolCall {
	return llm.ToolCall{ID: id, Name: ToolWebFetch, Arguments: fmt.Sprintf(`{"url":%q}`, u)}
}

func calls(cs ...llm.ToolCall) roundReply { return roundReply{calls: cs} }

func bothTools() *WebTools {
	return &WebTools{Search: &web.SearchConfig{Provider: "tavily", Results: 5}, Fetch: &web.FetchConfig{Mode: "direct"}}
}

// The tool loop (PRD P-6, P-7, D-035): at most 3 rounds and 5 calls; a
// failing tool returns its error to the model; an answer without a tool
// call is the reply; sources are the pages fetched, then each search's
// top results.
func TestToolLoop(t *testing.T) {
	many := make([]llm.ToolCall, 6)
	for i := range many {
		many[i] = search(fmt.Sprint("c", i), fmt.Sprint("q", i))
	}
	cases := []struct {
		name       string
		tools      *WebTools
		script     []roundReply
		wantRounds int
		answer     string // the round's answer, "" when the reply is streamed
		searches   []string
		fetches    []string
		sources    []string
		note       []string // fragments of the system message for the final request
		toolMsgs   []string // fragments of the tool results the model read
		results    int      // results per search, 2 when 0
	}{
		{name: "no tool needed", tools: bothTools(), script: []roundReply{{text: "Gravity pulls."}},
			wantRounds: 1, answer: "Gravity pulls."},
		{name: "one search then the answer", tools: bothTools(),
			script:     []roundReply{calls(search("a", "newton")), {text: "Newton said so."}},
			wantRounds: 2, answer: "Newton said so.", searches: []string{"newton"},
			sources: []string{"https://newton.org/0", "https://newton.org/1"}},
		{name: "only a search's top 3 are sources, the model reads all 5 (D-036)", tools: bothTools(), results: 5,
			script:     []roundReply{calls(search("a", "ramp")), {text: "ok"}},
			wantRounds: 2, answer: "ok", searches: []string{"ramp"},
			sources:  []string{"https://ramp.org/0", "https://ramp.org/1", "https://ramp.org/2"},
			toolMsgs: []string{"https://ramp.org/4"}},
		{name: "search then fetch, fetched page first", tools: bothTools(),
			script:     []roundReply{calls(search("a", "newton")), calls(fetch("b", "https://newton.org/1")), {text: "ok"}},
			wantRounds: 3, answer: "ok", searches: []string{"newton"}, fetches: []string{"https://newton.org/1"},
			sources: []string{"https://newton.org/1", "https://newton.org/0"}},
		{name: "a failing tool goes back to the model", tools: bothTools(),
			script:     []roundReply{calls(search("a", "fail"), fetch("b", "http://10.0.0.1/")), {text: "I could not look it up."}},
			wantRounds: 2, answer: "I could not look it up.", searches: []string{"fail"}, fetches: []string{"http://10.0.0.1/"},
			toolMsgs: []string{"Error: Tavily answered 401: bad key", "Error: " + web.MsgBlockedPrivate}},
		{name: "round limit, then the reply without tools", tools: bothTools(),
			script:     []roundReply{calls(search("a", "x")), calls(search("b", "y")), calls(search("c", "z"))},
			wantRounds: MaxToolRounds, searches: []string{"x", "y", "z"},
			sources: []string{"https://x.org/0", "https://x.org/1", "https://y.org/0", "https://y.org/1", "https://z.org/0", "https://z.org/1"},
			note:    []string{"You used web tools", `Search "x":`, `Search "z":`}},
		{name: "call limit", tools: bothTools(), script: []roundReply{calls(many...)},
			wantRounds: 1, searches: []string{"q0", "q1", "q2", "q3", "q4"},
			sources: []string{"https://q0.org/0", "https://q0.org/1", "https://q1.org/0", "https://q1.org/1",
				"https://q2.org/0", "https://q2.org/1", "https://q3.org/0", "https://q3.org/1"},
			note: []string{`Search "q4":`}},
		{name: "provider refuses tools", tools: bothTools(),
			script:     []roundReply{{err: &llm.APIError{Provider: "x", Status: 400, Body: "tools not supported"}}},
			wantRounds: 1},
		{name: "search only offers only search", tools: &WebTools{Search: &web.SearchConfig{}},
			script: []roundReply{calls(fetch("a", "https://a.org"))}, wantRounds: 2, answer: "done",
			toolMsgs: []string{"Error: no such tool."}},
		{name: "bad arguments", tools: bothTools(),
			script:     []roundReply{calls(llm.ToolCall{ID: "a", Name: ToolWebSearch, Arguments: `{"query":`}), {text: "ok"}},
			wantRounds: 2, answer: "ok", toolMsgs: []string{"not valid JSON"}},
		{name: "a search without results and a page that is down", tools: bothTools(),
			script:     []roundReply{calls(search("a", "nothing"), fetch("b", "https://down.org/")), {text: "ok"}},
			wantRounds: 2, answer: "ok", searches: []string{"nothing"}, fetches: []string{"https://down.org/"},
			toolMsgs: []string{"No results.", "Error: The page answered 503."}},
		{name: "text before a tool call is kept", tools: bothTools(),
			script:     []roundReply{{text: "Let me check.", calls: []llm.ToolCall{search("a", "x")}}, {text: "ok"}},
			wantRounds: 2, answer: "ok", searches: []string{"x"}, sources: []string{"https://x.org/0", "https://x.org/1"}},
		{name: "an empty answer is asked again without tools", tools: bothTools(), script: []roundReply{{}}, wantRounds: 1},
		{name: "a banned model ends the tools", tools: bothTools(),
			script:     []roundReply{calls(search("a", "x")), {err: &llm.BannedError{}}},
			wantRounds: 2, searches: []string{"x"}},
		{name: "a round that fails later keeps what was found", tools: bothTools(),
			script:     []roundReply{calls(search("a", "x")), {err: errors.New("connection reset")}},
			wantRounds: 2, searches: []string{"x"}, sources: []string{"https://x.org/0", "https://x.org/1"}, note: []string{`Search "x":`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fw := &fakeWeb{results: c.results}
			conv := &ConversationService{timeout: time.Second, webRunner: fw}
			ag := &toolAgent{script: c.script}
			ctxMsgs := []llm.Message{{Role: "user", Content: "Why do things fall?"}}
			out := conv.useTools(context.Background(), ag, ctxMsgs, c.tools)

			if ag.rounds != c.wantRounds {
				t.Fatalf("rounds = %d, want %d", ag.rounds, c.wantRounds)
			}
			gotAnswer := ""
			if out.answer != nil {
				gotAnswer = *out.answer.Content
			}
			if gotAnswer != c.answer {
				t.Fatalf("answer = %q", gotAnswer)
			}
			if !reflect.DeepEqual(fw.searches, c.searches) || !reflect.DeepEqual(fw.fetches, c.fetches) {
				t.Fatalf("searches %v fetches %v", fw.searches, fw.fetches)
			}
			var urls []string
			for _, s := range out.sources {
				urls = append(urls, s.URL)
			}
			if !reflect.DeepEqual(urls, c.sources) {
				t.Fatalf("sources %v", urls)
			}
			if c.tools.Fetch == nil && len(ag.tools) > 0 && !reflect.DeepEqual(ag.tools[0], []string{ToolWebSearch}) {
				t.Fatalf("offered %v", ag.tools[0])
			}
			if c.answer == "" {
				final := out.msgs
				if len(c.note) == 0 {
					if !reflect.DeepEqual(final, ctxMsgs) {
						t.Fatalf("final request changed: %+v", final)
					}
				} else {
					last := final[len(final)-1]
					for _, f := range c.note {
						if last.Role != "system" || !strings.Contains(last.Content, f) {
							t.Fatalf("note lacks %q: %+v", f, last)
						}
					}
				}
			}
			if len(c.toolMsgs) > 0 {
				var seen strings.Builder
				for _, convo := range ag.convos {
					for _, m := range convo {
						if m.Role == "tool" {
							seen.WriteString(m.Content + "\n")
						}
					}
				}
				for _, f := range c.toolMsgs {
					if !strings.Contains(seen.String(), f) {
						t.Fatalf("tool results lack %q:\n%s", f, seen.String())
					}
				}
			}
		})
	}
}

func TestToolSources(t *testing.T) {
	src := func(kind, u string) model.Source { return model.Source{Kind: kind, URL: u} }
	cases := []struct {
		name string
		tl   toolLog
		want []string
	}{
		{"fetched first, duplicates once", toolLog{
			fetched: []model.Source{src("fetch", "https://a.org/x/")},
			found:   []model.Source{src("search", "https://a.org/x"), src("search", "https://A.org/y#top"), src("search", "https://a.org/y")},
		}, []string{"https://a.org/x/", "https://A.org/y#top"}},
		{"at most 8", toolLog{found: func() []model.Source {
			var out []model.Source
			for i := range 12 {
				out = append(out, src("search", fmt.Sprintf("https://a.org/%d", i)))
			}
			return out
		}()}, []string{"https://a.org/0", "https://a.org/1", "https://a.org/2", "https://a.org/3", "https://a.org/4",
			"https://a.org/5", "https://a.org/6", "https://a.org/7"}},
		{"an address that cannot be parsed is its own key", toolLog{
			found: []model.Source{src("search", "http://[bad"), src("search", "http://[bad"), src("search", "http://[bad/")},
		}, []string{"http://[bad", "http://[bad/"}},
		{"none", toolLog{}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, s := range c.tl.sources() {
				got = append(got, s.URL)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v", got)
			}
		})
	}
}

// A tool reaches the tutor only when Settings has it on and the agent has
// its switch on (D-035).
func TestToolsFor(t *testing.T) {
	cases := []struct {
		name         string
		settings     *WebTools
		err          error
		sw           webSwitch
		search, fetc bool
	}{
		{"agent off", bothTools(), nil, webSwitch{}, false, false},
		{"settings off, agent on", &WebTools{}, nil, webSwitch{true, true}, false, false},
		{"search on both sides", bothTools(), nil, webSwitch{search: true}, true, false},
		{"fetch on both sides", bothTools(), nil, webSwitch{fetch: true}, false, true},
		{"search off in settings", &WebTools{Fetch: &web.FetchConfig{}}, nil, webSwitch{true, true}, false, true},
		{"settings cannot be read", nil, errDB, webSwitch{true, true}, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			conv := &ConversationService{}
			conv.SetWebTools(func(context.Context) (*WebTools, error) { return c.settings, c.err }, &fakeWeb{})
			got := conv.toolsFor(context.Background(), c.sw)
			if (got != nil && got.Search != nil) != c.search || (got != nil && got.Fetch != nil) != c.fetc {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

// toolProvider answers tool rounds from a script and streams the final
// reply, recording what each request held.
type toolProvider struct {
	rounds   []roundReply
	n        int
	streamed [][]llm.Message
	tokens   []string
}

func (p *toolProvider) Generate(_ context.Context, _ []llm.Message, params llm.Params) (*llm.Response, error) {
	if len(params.Tools) == 0 {
		return nil, errors.New("unexpected call without tools")
	}
	r := roundReply{text: "done"}
	if p.n < len(p.rounds) {
		r = p.rounds[p.n]
	}
	p.n++
	if r.err != nil {
		return nil, r.err
	}
	resp := &llm.Response{ToolCalls: r.calls, Model: "m", Provider: "p", Usage: &llm.Usage{PromptTokens: 7, CompletionTokens: 3}}
	if r.text != "" {
		resp.Content = &r.text
	}
	return resp, nil
}

func (p *toolProvider) OpenStream(_ context.Context, msgs []llm.Message, _ llm.Params) (llm.Stream, error) {
	p.streamed = append(p.streamed, msgs)
	return &scriptStream{tokens: p.tokens, closed: make(chan struct{})}, nil
}

// Through a real reply: the rounds' answer or the streamed reply reaches
// the student, and the sources are saved with it.
func TestReplyWithWebTools(t *testing.T) {
	cases := []struct {
		name     string
		rounds   []roundReply
		sw       webSwitch
		want     string
		streams  int
		sources  int
		noteSent bool
	}{
		{"answer in a round", []roundReply{calls(search("a", "newton")), {text: "From the web."}}, webSwitch{true, true},
			"From the web.", 0, 2, false},
		{"rounds used up, streamed with the note", []roundReply{calls(search("a", "x")), calls(search("b", "y")), calls(search("c", "z"))},
			webSwitch{search: true}, "streamed", 1, 6, true},
		{"agent switch off streams as before", nil, webSwitch{}, "streamed", 1, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			prov := &toolProvider{rounds: c.rounds, tokens: []string{"streamed"}}
			w := newChatWorld()
			reg := agent.NewRegistry(llm.NewServiceWithProvider(false, nil, prov))
			h := &memHistory{}
			conv := NewConversationService(w.sessionSvc, h, reg, nil, nil)
			conv.timeout = time.Second
			conv.SetWebTools(func(context.Context) (*WebTools, error) { return bothTools(), nil }, &fakeWeb{})
			chat := w.chats.add(w.student.ID, w.task("Forces", "").ID, false, nil)
			h.add(chat.ID, model.MessageRoleUser, model.MessageCompleted, "Why do things fall?")
			ag, _ := reg.Get(tutorAgent)

			s, err := conv.reply(context.Background(), chat, &tutorTurn{ag: ag, web: c.sw})
			if err != nil {
				t.Fatal(err)
			}
			got, err := run(s)
			if err != nil || got != c.want {
				t.Fatalf("got %q, %v", got, err)
			}
			if len(prov.streamed) != c.streams || len(s.Sources()) != c.sources {
				t.Fatalf("streams %d sources %d", len(prov.streamed), len(s.Sources()))
			}
			if c.noteSent {
				last := prov.streamed[0][len(prov.streamed[0])-1]
				if last.Role != "system" || !strings.Contains(last.Content, "You used web tools") {
					t.Fatalf("final request %+v", last)
				}
				if prov.streamed[0][0].Role != "system" || strings.Contains(prov.streamed[0][0].Content, "You used web tools") {
					t.Fatal("the tutor's own prompt must stay first (rule 4)")
				}
			}
			rows := h.list(chat.ID, func(r *model.ChatHistory) bool { return r.Role == model.MessageRoleAssistant })
			if len(rows) != 1 || rows[0].Status != model.MessageCompleted || rows[0].Content != c.want || len(rows[0].Sources) != c.sources {
				t.Fatalf("row %+v", rows)
			}
		})
	}
}
