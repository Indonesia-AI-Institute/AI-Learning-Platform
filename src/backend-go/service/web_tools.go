package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/agent"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/web"
)

// The tutor's web tools (PRD P-6, P-7, AGENT-FIELDS; WP-5b, D-035). A tool
// reaches the tutor only when Admin Settings has it on and the task's
// tutor agent has its switch on, both read on every message.

const (
	ToolWebSearch = "web_search"
	ToolWebFetch  = "web_fetch"
	// MaxToolRounds and MaxToolCalls bound one reply's tool use.
	MaxToolRounds = 3
	MaxToolCalls  = 5
	// MaxSources is how many sources a reply keeps, and MaxSearchSources
	// how many of one search's results are among them (D-036): the tutor
	// reads every result, but only the top ones are listed.
	MaxSources       = 8
	MaxSearchSources = 3
)

// webSwitch is a tutor agent's two switches.
type webSwitch struct{ search, fetch bool }

// WebRunner runs the tools (web.Client in use, a fake in tests).
type WebRunner interface {
	Search(ctx context.Context, cfg web.SearchConfig, query string) ([]web.Result, error)
	Fetch(ctx context.Context, cfg web.FetchConfig, raw string, robots *web.Robots) (*web.Page, error)
}

// SetWebTools gives the tutor its web tools: settings reads Admin
// Settings on every message (AISettingsService.WebTools), runner runs them.
func (c *ConversationService) SetWebTools(settings func(context.Context) (*WebTools, error), runner WebRunner) {
	c.webSettings, c.webRunner = settings, runner
}

// toolsFor is what this reply may use: both switches must be on.
func (c *ConversationService) toolsFor(ctx context.Context, sw webSwitch) *WebTools {
	if c.webSettings == nil || c.webRunner == nil || (!sw.search && !sw.fetch) {
		return nil
	}
	w, err := c.webSettings(ctx)
	if err != nil {
		log.Error().Err(err).Msg("web_tools.settings_failed")
		return nil
	}
	out := &WebTools{}
	if sw.search {
		out.Search = w.Search
	}
	if sw.fetch {
		out.Fetch = w.Fetch
	}
	if out.Search == nil && out.Fetch == nil {
		return nil
	}
	return out
}

func toolDefs(w *WebTools) []llm.Tool {
	var out []llm.Tool
	if w.Search != nil {
		out = append(out, llm.Tool{Name: ToolWebSearch,
			Description: "Search the web for current or specific information the student's question needs. Returns titles, links and snippets.",
			Parameters: map[string]any{"type": "object", "required": []string{"query"},
				"properties": map[string]any{"query": map[string]any{"type": "string", "description": "What to search for, in a few words."}}}})
	}
	if w.Fetch != nil {
		out = append(out, llm.Tool{Name: ToolWebFetch,
			Description: "Read one web page as text, such as a link the student pasted or a search result worth reading in full.",
			Parameters: map[string]any{"type": "object", "required": []string{"url"},
				"properties": map[string]any{"url": map[string]any{"type": "string", "description": "The page's full http(s) URL."}}}})
	}
	return out
}

// toolOutcome is what the tool rounds leave for the reply: either the
// model's answer, already written, or the messages to stream the answer
// from (the context plus what the tools returned).
type toolOutcome struct {
	answer  *llm.Response
	msgs    []llm.Message
	sources model.Sources
	usage   llm.Usage
}

// toolLog is what one reply's tools returned, for the final request and
// the sources.
type toolLog struct {
	fetched []model.Source
	found   []model.Source
	notes   []string
}

// useTools runs the tool rounds: the tutor is asked with the tools, at
// most MaxToolRounds times and MaxToolCalls calls in all. An answer
// without a tool call is the reply. Otherwise the reply is asked for
// without tools, with what the tools returned as a system message after
// the context, so no provider has to accept tool turns without tools.
// When the provider refuses tools, the reply is made without them.
func (c *ConversationService) useTools(ctx context.Context, ag agent.ToolUser, msgs []llm.Message, w *WebTools) toolOutcome {
	defs := toolDefs(w)
	convo := append([]llm.Message(nil), msgs...)
	var tl toolLog
	var usage llm.Usage
	calls := 0
	robots := web.NewRobots()
	for round := 0; round < MaxToolRounds && calls < MaxToolCalls; round++ {
		rctx, cancel := context.WithTimeout(ctx, c.timeout)
		resp, err := ag.GenerateTools(rctx, convo, defs)
		cancel()
		if err != nil {
			if _, banned := llm.IsBanned(err); banned || ctx.Err() != nil {
				return toolOutcome{msgs: msgs}
			}
			var api *llm.APIError
			if round == 0 && errors.As(err, &api) && api.Status >= 400 && api.Status < 500 {
				log.Warn().Err(err).Msg("web_tools.unsupported")
			} else {
				log.Warn().Err(err).Int("round", round).Msg("web_tools.round_failed")
			}
			break
		}
		if resp.Usage != nil {
			usage.PromptTokens += resp.Usage.PromptTokens
			usage.CompletionTokens += resp.Usage.CompletionTokens
		}
		if len(resp.ToolCalls) == 0 {
			if resp.Content != nil && strings.TrimSpace(*resp.Content) != "" {
				return toolOutcome{answer: resp, sources: tl.sources(), usage: usage}
			}
			break
		}
		assistant := llm.Message{Role: "assistant", ToolCalls: resp.ToolCalls}
		if resp.Content != nil {
			assistant.Content = *resp.Content
		}
		convo = append(convo, assistant)
		for _, call := range resp.ToolCalls {
			result := "Error: this reply has used all its web tool calls. Answer with what you have."
			if calls < MaxToolCalls {
				calls++
				result = c.runTool(ctx, w, call, robots, &tl)
			}
			convo = append(convo, llm.Message{Role: "tool", ToolCallID: call.ID, Content: result})
		}
	}
	out := toolOutcome{msgs: msgs, sources: tl.sources(), usage: usage}
	if len(tl.notes) > 0 {
		out.msgs = append(append([]llm.Message(nil), msgs...), llm.Message{Role: "system", Content: webNote(tl.notes)})
	}
	return out
}

// webNote is what the tools returned, for the final request.
func webNote(notes []string) string {
	return "You used web tools for the student's last message. This is what they returned. " +
		"Use it where it helps, and say when you rely on a page.\n\n" + strings.Join(notes, "\n\n")
}

// runTool runs one call and returns its result as text; a failure is its
// message, which the tutor reads and the reply goes on.
func (c *ConversationService) runTool(ctx context.Context, w *WebTools, call llm.ToolCall, robots *web.Robots, tl *toolLog) string {
	// The tool's name only: its query or URL comes from the student's text.
	log.Info().Str("tool", call.Name).Msg("web_tools.call")
	var args struct {
		Query string `json:"query"`
		URL   string `json:"url"`
	}
	if err := json.Unmarshal([]byte(call.Arguments), &args); err != nil {
		return "Error: the arguments are not valid JSON."
	}
	switch {
	case call.Name == ToolWebSearch && w.Search != nil:
		res, err := c.webRunner.Search(ctx, *w.Search, args.Query)
		if err != nil {
			log.Warn().Err(err).Msg("web_search.failed")
			tl.notes = append(tl.notes, fmt.Sprintf("Search %q failed: %s", args.Query, err))
			return "Error: " + err.Error()
		}
		if len(res) == 0 {
			tl.notes = append(tl.notes, fmt.Sprintf("Search %q found nothing.", args.Query))
			return "No results."
		}
		var b strings.Builder
		for i, r := range res {
			fmt.Fprintf(&b, "%d. %s\n%s\n%s\n\n", i+1, r.Title, r.URL, r.Snippet)
			if i < MaxSearchSources {
				tl.found = append(tl.found, model.Source{Kind: model.SourceSearch, Title: r.Title, URL: r.URL})
			}
		}
		text := strings.TrimSpace(b.String())
		tl.notes = append(tl.notes, fmt.Sprintf("Search %q:\n%s", args.Query, text))
		return text
	case call.Name == ToolWebFetch && w.Fetch != nil:
		page, err := c.webRunner.Fetch(ctx, *w.Fetch, args.URL, robots)
		if err != nil {
			if _, blocked := web.IsBlocked(err); !blocked {
				log.Warn().Err(err).Msg("web_fetch.failed")
			}
			tl.notes = append(tl.notes, fmt.Sprintf("Reading %s failed: %s", args.URL, err))
			return "Error: " + err.Error()
		}
		tl.fetched = append(tl.fetched, model.Source{Kind: model.SourceFetch, Title: page.Title, URL: page.URL})
		text := fmt.Sprintf("Title: %s\nURL: %s\n\n%s", page.Title, page.URL, page.Text)
		tl.notes = append(tl.notes, "Page "+text)
		return text
	}
	return "Error: no such tool."
}

// sources are the pages fetched, then the top MaxSearchSources results of
// each search, once each by URL, at most MaxSources. Whether the reply
// used a result is not tracked.
func (tl *toolLog) sources() model.Sources {
	var out model.Sources
	seen := map[string]bool{}
	for _, s := range append(append([]model.Source(nil), tl.fetched...), tl.found...) {
		key := sourceKey(s.URL)
		if seen[key] || len(out) == MaxSources {
			continue
		}
		seen[key] = true
		out = append(out, s)
	}
	return out
}

// sourceKey compares URLs without their fragment and trailing slash.
func sourceKey(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Fragment = ""
	u.Host = strings.ToLower(u.Host)
	return strings.TrimSuffix(u.String(), "/")
}

// textStream plays an answer already written (a tool round's) as a
// stream: start, the text, done.
type textStream struct {
	resp *llm.Response
	step int
}

func (s *textStream) Recv() (llm.Event, error) {
	s.step++
	switch s.step {
	case 1:
		return llm.Event{Type: "start", Model: s.resp.Model, Provider: s.resp.Provider}, nil
	case 2:
		return llm.Event{Type: "token", Content: *s.resp.Content}, nil
	case 3:
		return llm.Event{Type: "done", FinishReason: s.resp.FinishReason}, nil
	}
	return llm.Event{}, io.EOF
}

func (s *textStream) Close() error { return nil }
