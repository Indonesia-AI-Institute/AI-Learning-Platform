package service

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/web"
)

// Web search and fetch in Admin Settings (PRD P-6, P-7; WP-5b, D-035).
// They are saved with the AI providers tab, by the same Save changes. The
// hints are the design's.
const (
	MsgWebResults   = "Results per search must be between 1 and 10."
	MsgWebTimeout   = "Timeout must be between 1 and 30 seconds."
	MsgWebMaxMB     = "Max page size must be between 1 and 5 MB."
	MsgWebURL       = "Enter the instance URL."
	MsgWebURLFull   = "Enter a full address, such as https://search.example.com."
	MsgWebEngineID  = "Enter the search engine ID."
	MsgWebReaderKey = "Enter the service API key."
	MsgWebDomain    = "Enter one domain per line, such as example.com."
	MsgWebDomains   = "Enter at most 200 domains."
	// The Test buttons' own messages.
	MsgWebSearchOff = "Turn on web search first."
	MsgWebFetchOff  = "Turn on web fetch first."
	MsgWebURLFirst  = "Enter the instance URL first."
)

const (
	MaxWebDomains  = 200
	MaxEngineIDLen = 200
	// TestQuery is what Test search looks for when the admin gives none.
	TestQuery = "photosynthesis"
)

func init() {
	for _, m := range []string{MsgWebResults, MsgWebTimeout, MsgWebMaxMB, MsgWebURL, MsgWebURLFull, MsgWebEngineID,
		MsgWebReaderKey, MsgWebDomain, MsgWebDomains} {
		aiInputMsgs[m] = true
	}
}

// WebSearchView and WebFetchView are the tab as the screen shows it: the
// keys only as masks.
type WebSearchView struct {
	Enabled  bool
	Provider string
	KeyMask  *string
	EngineID *string
	URL      *string
	Results  int
	Safe     bool
	Blocked  []string
}

type WebFetchView struct {
	Enabled bool
	Mode    string
	Reader  string
	KeyMask *string
	Timeout int
	MaxMB   int
	Robots  bool
	Allowed []string
}

type WebView struct {
	Search WebSearchView
	Fetch  WebFetchView
}

func webView(st *model.SchoolSettings) WebView {
	return WebView{
		Search: WebSearchView{Enabled: st.WebSearchEnabled, Provider: st.WebSearchProvider, KeyMask: st.WebSearchKeyMask,
			EngineID: st.WebSearchEngineID, URL: st.WebSearchURL, Results: st.WebSearchResults, Safe: st.WebSearchSafe,
			Blocked: orEmpty(st.WebSearchBlocked)},
		Fetch: WebFetchView{Enabled: st.WebFetchEnabled, Mode: st.WebFetchMode, Reader: st.WebFetchReader, KeyMask: st.WebFetchKeyMask,
			Timeout: st.WebFetchTimeout, MaxMB: st.WebFetchMaxMB, Robots: st.WebFetchRobots, Allowed: orEmpty(st.WebFetchAllowed)},
	}
}

func orEmpty(a []string) []string {
	if a == nil {
		return []string{}
	}
	return a
}

// WebSearchInput and WebFetchInput are the tab's draft. A nil or blank key
// keeps the stored one, unless the provider (or reader service) changed:
// a key belongs to its service.
type WebSearchInput struct {
	Enabled  bool
	Provider string
	APIKey   *string
	EngineID string
	URL      string
	Results  int
	Safe     bool
	Blocked  []string
}

type WebFetchInput struct {
	Enabled bool
	Mode    string
	Reader  string
	APIKey  *string
	Timeout int
	MaxMB   int
	Robots  bool
	Allowed []string
}

type WebInput struct {
	Search *WebSearchInput
	Fetch  *WebFetchInput
}

// cleanDomains reads a domain list: blank lines dropped, duplicates once.
func cleanDomains(lines []string) ([]string, error) {
	out := []string{}
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		d := web.CleanDomain(l)
		if d == "" {
			return nil, valueErr(MsgWebDomain)
		}
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	if len(out) > MaxWebDomains {
		return nil, valueErr(MsgWebDomains)
	}
	return out, nil
}

// checkInstanceURL is a SearXNG address: https://, or http:// for a host
// the server lists in LLM_INTERNAL_HOSTS (a SearXNG next to the API).
func checkInstanceURL(raw string, internalHosts []string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return "", valueErr(MsgWebURL)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil ||
		u.RawQuery != "" || utf8.RuneCountInString(raw) > 500 {
		return "", valueErr(MsgWebURLFull)
	}
	if u.Scheme == "http" && !slices.Contains(internalHosts, strings.ToLower(u.Hostname())) {
		return "", valueErr(MsgConnHTTPS)
	}
	return raw, nil
}

func blankKey(k *string) string {
	if k == nil {
		return ""
	}
	return strings.TrimSpace(*k)
}

// draftSearch checks a search draft against the stored row and returns
// the columns to store and the key to use (unsealed).
func (s *AISettingsService) draftSearch(st *model.SchoolSettings, in *WebSearchInput) (repository.WebSearch, string, error) {
	out := repository.WebSearch{Enabled: in.Enabled, Provider: in.Provider, Results: in.Results, Safe: in.Safe,
		KeyEnc: st.WebSearchKeyEnc, KeyMask: st.WebSearchKeyMask}
	if in.Results < 1 || in.Results > 10 {
		return out, "", valueErr(MsgWebResults)
	}
	blocked, err := cleanDomains(in.Blocked)
	if err != nil {
		return out, "", err
	}
	out.Blocked = blocked
	if id := strings.TrimSpace(in.EngineID); id != "" {
		if utf8.RuneCountInString(id) > MaxEngineIDLen {
			return out, "", valueErr(MsgWebEngineID)
		}
		out.EngineID = &id
	}
	if raw := strings.TrimSpace(in.URL); raw != "" || (in.Enabled && in.Provider == model.SearchSearXNG) {
		u, err := checkInstanceURL(raw, s.internalHosts)
		if err != nil {
			return out, "", err
		}
		out.URL = &u
	}
	key := blankKey(in.APIKey)
	switch {
	case key != "":
		sealed, err := s.box.Seal(key)
		if err != nil {
			return out, "", err
		}
		mask := MaskKey(key)
		out.KeyEnc, out.KeyMask = sealed, &mask
	case in.Provider != st.WebSearchProvider || in.Provider == model.SearchSearXNG:
		out.KeyEnc, out.KeyMask = nil, nil
	case st.WebSearchKeyEnc != nil:
		if key, err = s.box.Open(st.WebSearchKeyEnc); err != nil {
			return out, "", valueErr(MsgConnKey)
		}
	}
	if in.Enabled && in.Provider != model.SearchSearXNG && out.KeyEnc == nil {
		return out, "", valueErr(MsgConnKey)
	}
	if in.Enabled && in.Provider == model.SearchGoogle && out.EngineID == nil {
		return out, "", valueErr(MsgWebEngineID)
	}
	return out, key, nil
}

func (s *AISettingsService) draftFetch(st *model.SchoolSettings, in *WebFetchInput) (repository.WebFetch, string, error) {
	out := repository.WebFetch{Enabled: in.Enabled, Mode: in.Mode, Reader: in.Reader, Timeout: in.Timeout, MaxMB: in.MaxMB,
		Robots: in.Robots, KeyEnc: st.WebFetchKeyEnc, KeyMask: st.WebFetchKeyMask}
	if in.Timeout < 1 || in.Timeout > 30 {
		return out, "", valueErr(MsgWebTimeout)
	}
	if in.MaxMB < 1 || in.MaxMB > 5 {
		return out, "", valueErr(MsgWebMaxMB)
	}
	allowed, err := cleanDomains(in.Allowed)
	if err != nil {
		return out, "", err
	}
	out.Allowed = allowed
	key := blankKey(in.APIKey)
	switch {
	case key != "":
		sealed, err := s.box.Seal(key)
		if err != nil {
			return out, "", err
		}
		mask := MaskKey(key)
		out.KeyEnc, out.KeyMask = sealed, &mask
	case in.Reader != st.WebFetchReader:
		out.KeyEnc, out.KeyMask = nil, nil
	case st.WebFetchKeyEnc != nil:
		if key, err = s.box.Open(st.WebFetchKeyEnc); err != nil {
			return out, "", valueErr(MsgWebReaderKey)
		}
	}
	if in.Enabled && in.Mode == model.FetchReader && out.KeyEnc == nil {
		return out, "", valueErr(MsgWebReaderKey)
	}
	return out, key, nil
}

func sameList(a, b []string) bool { return slices.Equal(orEmpty(a), orEmpty(b)) }

// saveWeb checks the tab's draft and records which fields changed (names
// only, PRD p.31; a new key is "web.search.key", never its value).
func (s *AISettingsService) saveWeb(st *model.SchoolSettings, in *WebInput, jobs *repository.AIJobs, changed func(string, bool)) error {
	if in == nil {
		return nil
	}
	if in.Search != nil {
		ws, _, err := s.draftSearch(st, in.Search)
		if err != nil {
			return err
		}
		changed("web.search.enabled", ws.Enabled == st.WebSearchEnabled)
		changed("web.search.provider", ws.Provider == st.WebSearchProvider)
		changed("web.search.key", sameStr(ws.KeyMask, st.WebSearchKeyMask) && (blankKey(in.Search.APIKey) == ""))
		changed("web.search.engine_id", sameStr(ws.EngineID, st.WebSearchEngineID))
		changed("web.search.url", sameStr(ws.URL, st.WebSearchURL))
		changed("web.search.results", ws.Results == st.WebSearchResults)
		changed("web.search.safe_search", ws.Safe == st.WebSearchSafe)
		changed("web.search.blocked_domains", sameList(ws.Blocked, st.WebSearchBlocked))
		jobs.WebSearch = &ws
	}
	if in.Fetch != nil {
		wf, _, err := s.draftFetch(st, in.Fetch)
		if err != nil {
			return err
		}
		changed("web.fetch.enabled", wf.Enabled == st.WebFetchEnabled)
		changed("web.fetch.mode", wf.Mode == st.WebFetchMode)
		changed("web.fetch.reader", wf.Reader == st.WebFetchReader)
		changed("web.fetch.key", sameStr(wf.KeyMask, st.WebFetchKeyMask) && blankKey(in.Fetch.APIKey) == "")
		changed("web.fetch.timeout", wf.Timeout == st.WebFetchTimeout)
		changed("web.fetch.max_page_mb", wf.MaxMB == st.WebFetchMaxMB)
		changed("web.fetch.respect_robots", wf.Robots == st.WebFetchRobots)
		changed("web.fetch.allowed_domains", sameList(wf.Allowed, st.WebFetchAllowed))
		jobs.WebFetch = &wf
	}
	return nil
}

// WebTestResult is a Test search or Test fetch line under its button.
type WebTestResult struct {
	OK      bool
	Message string
	Count   int
	Bytes   int
	Ms      int64
}

// TestSearch runs the draft on screen (a blank key is the stored one), so
// the admin can test before saving.
func (s *AISettingsService) TestSearch(ctx context.Context, in WebSearchInput, query string) (*WebTestResult, error) {
	if !in.Enabled {
		return &WebTestResult{Message: MsgWebSearchOff}, nil
	}
	if in.Provider == model.SearchSearXNG && strings.TrimSpace(in.URL) == "" {
		return &WebTestResult{Message: MsgWebURLFirst}, nil
	}
	st, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, err
	}
	ws, key, err := s.draftSearch(st, &in)
	if err != nil {
		if ve, ok := IsValueError(err); ok {
			return &WebTestResult{Message: ve.Msg}, nil
		}
		return nil, err
	}
	if strings.TrimSpace(query) == "" {
		query = TestQuery
	}
	started := s.now()
	res, err := s.web.Search(ctx, searchConfig(ws, key), query)
	ms := s.now().Sub(started).Milliseconds()
	if err != nil {
		log.Warn().Err(err).Str("provider", ws.Provider).Msg("web_search.test_failed")
		return &WebTestResult{Message: err.Error(), Ms: ms}, nil
	}
	return &WebTestResult{OK: true, Count: len(res), Ms: ms, Message: fmt.Sprintf("%s in %d ms.", plural(int64(len(res)), "result", "results"), ms)}, nil
}

// TestFetch fetches url with the draft, through the same guard as the
// tutor's fetches.
func (s *AISettingsService) TestFetch(ctx context.Context, in WebFetchInput, raw string) (*WebTestResult, error) {
	if !in.Enabled {
		return &WebTestResult{Message: MsgWebFetchOff}, nil
	}
	st, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, err
	}
	wf, key, err := s.draftFetch(st, &in)
	if err != nil {
		if ve, ok := IsValueError(err); ok {
			return &WebTestResult{Message: ve.Msg}, nil
		}
		return nil, err
	}
	started := s.now()
	page, err := s.web.Fetch(ctx, fetchConfig(wf, key), raw, nil)
	ms := s.now().Sub(started).Milliseconds()
	if err != nil {
		if _, blocked := web.IsBlocked(err); !blocked {
			log.Warn().Err(err).Msg("web_fetch.test_failed")
		}
		return &WebTestResult{Message: err.Error(), Ms: ms}, nil
	}
	return &WebTestResult{OK: true, Bytes: page.Bytes, Ms: ms, Message: fmt.Sprintf("Fetched %s in %d ms.", sizeText(page.Bytes), ms)}, nil
}

// sizeText is the design's "38 KB": whole kilobytes, at least 1.
func sizeText(n int) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", max(1, (n+512)/1024))
}

func searchConfig(ws repository.WebSearch, key string) web.SearchConfig {
	c := web.SearchConfig{Provider: ws.Provider, Key: key, Results: ws.Results, Safe: ws.Safe, Blocked: ws.Blocked}
	if ws.EngineID != nil {
		c.EngineID = *ws.EngineID
	}
	if ws.URL != nil {
		c.URL = *ws.URL
	}
	return c
}

func fetchConfig(wf repository.WebFetch, key string) web.FetchConfig {
	return web.FetchConfig{Mode: wf.Mode, Reader: wf.Reader, Key: key, Timeout: time.Duration(wf.Timeout) * time.Second,
		MaxBytes: int64(wf.MaxMB) << 20, Robots: wf.Robots, Allowed: wf.Allowed}
}

// WebTools is what the tutor may use on this reply: nil when Settings has
// the tool off, or its key cannot be read (logged).
type WebTools struct {
	Search *web.SearchConfig
	Fetch  *web.FetchConfig
}

// WebTools reads the web settings for one tutor reply (D-027 style: read
// on every message).
func (s *AISettingsService) WebTools(ctx context.Context) (*WebTools, error) {
	st, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, err
	}
	out := &WebTools{}
	if st.WebSearchEnabled {
		key := ""
		if st.WebSearchKeyEnc != nil {
			key, err = s.box.Open(st.WebSearchKeyEnc)
		}
		if err != nil {
			log.Error().Err(err).Msg("web_search.key_unreadable")
		} else {
			c := searchConfig(repository.WebSearch{Provider: st.WebSearchProvider, Results: st.WebSearchResults,
				Safe: st.WebSearchSafe, Blocked: st.WebSearchBlocked, EngineID: st.WebSearchEngineID, URL: st.WebSearchURL}, key)
			out.Search = &c
		}
	}
	if st.WebFetchEnabled {
		key := ""
		var kerr error
		if st.WebFetchKeyEnc != nil {
			key, kerr = s.box.Open(st.WebFetchKeyEnc)
		}
		if kerr != nil {
			log.Error().Err(kerr).Msg("web_fetch.key_unreadable")
		} else {
			c := fetchConfig(repository.WebFetch{Mode: st.WebFetchMode, Reader: st.WebFetchReader, Timeout: st.WebFetchTimeout,
				MaxMB: st.WebFetchMaxMB, Robots: st.WebFetchRobots, Allowed: st.WebFetchAllowed}, key)
			out.Fetch = &c
		}
	}
	return out, nil
}

// WebAvailable is whether Settings has each tool on, for the agent form's
// switches (a teacher cannot read Settings).
func (s *AISettingsService) WebAvailable(ctx context.Context) (search, fetch bool, err error) {
	st, err := s.repo.Settings(ctx)
	if err != nil {
		return false, false, err
	}
	return st.WebSearchEnabled, st.WebFetchEnabled, nil
}
