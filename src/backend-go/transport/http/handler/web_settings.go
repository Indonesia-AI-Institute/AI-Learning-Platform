package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// The Web search and fetch tab (PRD P-6, P-7; D-035): its part of Save
// changes, and the two Test buttons, which use the draft on screen.

var (
	searchProviders = []string{model.SearchTavily, model.SearchBrave, model.SearchSerpAPI, model.SearchGoogle, model.SearchSearXNG}
	fetchModes      = []string{model.FetchDirect, model.FetchReader}
	readerServices  = []string{model.ReaderJina, model.ReaderFirecrwl}
)

// strList reads a list of strings (a domain list). The service checks
// each line and the count; this only caps the request.
func strList(errs *utils.Errors, obj map[string]any, loc []any, name string) []string {
	items, ok := errs.List(obj, loc, name, required, 1000)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for i, it := range items {
		s, isStr := it.(string)
		if !isStr || len(s) > 300 {
			errs.Add("string_type", append(append([]any{}, loc...), name, i), "Input should be a valid string", it, nil)
			continue
		}
		out = append(out, s)
	}
	if len(items) > 1000 {
		errs.ListTooLong(append(append([]any{}, loc...), name), items, 1000)
	}
	return out
}

func parseWebSearch(errs *utils.Errors, sec map[string]any, loc []any) *service.WebSearchInput {
	on, _ := errs.Bool(sec, loc, "enabled", required)
	prov, _ := errs.Enum(sec, loc, "provider", required, searchProviders...)
	key, _ := errs.Str(sec, loc, "api_key", utils.StrRule{Field: optionalNil, MaxLen: 4096})
	engine, _ := errs.Str(sec, loc, "engine_id", utils.StrRule{Field: optionalNil, MaxLen: 1000})
	u, _ := errs.Str(sec, loc, "url", utils.StrRule{Field: optionalNil, MaxLen: 2000})
	n := intAt(errs, sec, loc, "results")
	safe, _ := errs.Bool(sec, loc, "safe_search", required)
	blocked := strList(errs, sec, loc, "blocked_domains")
	if on == nil || prov == nil || n == nil || safe == nil || blocked == nil {
		return nil
	}
	in := &service.WebSearchInput{Enabled: *on, Provider: *prov, APIKey: key, Results: *n, Safe: *safe, Blocked: blocked}
	if engine != nil {
		in.EngineID = *engine
	}
	if u != nil {
		in.URL = *u
	}
	return in
}

func parseWebFetch(errs *utils.Errors, sec map[string]any, loc []any) *service.WebFetchInput {
	on, _ := errs.Bool(sec, loc, "enabled", required)
	mode, _ := errs.Enum(sec, loc, "mode", required, fetchModes...)
	reader, _ := errs.Enum(sec, loc, "reader", required, readerServices...)
	key, _ := errs.Str(sec, loc, "api_key", utils.StrRule{Field: optionalNil, MaxLen: 4096})
	timeout := intAt(errs, sec, loc, "timeout")
	maxMB := intAt(errs, sec, loc, "max_page_mb")
	robots, _ := errs.Bool(sec, loc, "respect_robots", required)
	allowed := strList(errs, sec, loc, "allowed_domains")
	if on == nil || mode == nil || reader == nil || timeout == nil || maxMB == nil || robots == nil || allowed == nil {
		return nil
	}
	return &service.WebFetchInput{Enabled: *on, Mode: *mode, Reader: *reader, APIKey: key, Timeout: *timeout,
		MaxMB: *maxMB, Robots: *robots, Allowed: allowed}
}

// parseWeb reads the body's "web" section: search, fetch or both.
func parseWeb(errs *utils.Errors, obj map[string]any) *service.WebInput {
	sec, loc := section(errs, obj, "web")
	if sec == nil {
		return nil
	}
	in := &service.WebInput{}
	if s, l := section(errs, sec, "search"); s != nil {
		in.Search = parseWebSearch(errs, s, append(loc, l[1:]...))
	}
	if s, l := section(errs, sec, "fetch"); s != nil {
		in.Fetch = parseWebFetch(errs, s, append(loc, l[1:]...))
	}
	return in
}

func webResponse(v service.WebView) model.WebSettingsResponse {
	s, f := v.Search, v.Fetch
	return model.WebSettingsResponse{
		Search: model.WebSearchSettingsResponse{Enabled: s.Enabled, Provider: s.Provider, KeyMask: s.KeyMask, EngineID: s.EngineID,
			URL: s.URL, Results: s.Results, SafeSearch: s.Safe, BlockedDomains: s.Blocked},
		Fetch: model.WebFetchSettingsResponse{Enabled: f.Enabled, Mode: f.Mode, Reader: f.Reader, KeyMask: f.KeyMask, Timeout: f.Timeout,
			MaxPageMB: f.MaxMB, RespectRobots: f.Robots, AllowedDomains: f.Allowed},
	}
}

func webTestResponse(r *service.WebTestResult) model.WebTestResponse {
	return model.WebTestResponse{OK: r.OK, Message: r.Message, Count: r.Count, Bytes: r.Bytes, Ms: r.Ms}
}

// TestSearch is POST /admin/settings/web/test-search: {search, query?}.
func (h *AISettingsHandler) TestSearch(c echo.Context) error {
	var errs utils.Errors
	obj, ok := errs.BodyObject(middleware.Body(c))
	var in *service.WebSearchInput
	var query *string
	if ok {
		if sec, loc := section(&errs, obj, "search"); sec != nil {
			in = parseWebSearch(&errs, sec, loc)
		} else {
			errs.Add("missing", []any{"body", "search"}, "Field required", obj, nil)
		}
		query, _ = errs.Str(obj, body, "query", utils.StrRule{Field: optionalNil, MaxLen: 200})
	}
	if err := errs.Err(); err != nil {
		return err
	}
	q := ""
	if query != nil {
		q = *query
	}
	r, err := h.svc.TestSearch(c.Request().Context(), *in, q)
	if err != nil {
		return aiSettingsError(err)
	}
	return c.JSON(http.StatusOK, webTestResponse(r))
}

// TestFetch is POST /admin/settings/web/test-fetch: {fetch, url}.
func (h *AISettingsHandler) TestFetch(c echo.Context) error {
	var errs utils.Errors
	obj, ok := errs.BodyObject(middleware.Body(c))
	var in *service.WebFetchInput
	var u *string
	if ok {
		if sec, loc := section(&errs, obj, "fetch"); sec != nil {
			in = parseWebFetch(&errs, sec, loc)
		} else {
			errs.Add("missing", []any{"body", "fetch"}, "Field required", obj, nil)
		}
		u, _ = errs.Str(obj, body, "url", utils.StrRule{Field: required, MaxLen: 2000})
	}
	if err := errs.Err(); err != nil {
		return err
	}
	r, err := h.svc.TestFetch(c.Request().Context(), *in, *u)
	if err != nil {
		return aiSettingsError(err)
	}
	return c.JSON(http.StatusOK, webTestResponse(r))
}
