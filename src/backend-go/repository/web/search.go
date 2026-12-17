package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// SearchTimeout is each search call's limit.
const SearchTimeout = 10 * time.Second

// SearchConfig is Admin Settings' Web search section, key unsealed (P-6).
type SearchConfig struct {
	Provider string
	Key      string
	EngineID string // Google
	URL      string // SearXNG instance
	Results  int
	Safe     bool
	Blocked  []string
}

// Result is one search result.
type Result struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

// Search asks the provider for query and returns at most cfg.Results
// results, with the blocked domains removed before anyone sees them.
func (c *Client) Search(ctx context.Context, cfg SearchConfig, query string) ([]Result, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("The search query is empty.")
	}
	ctx, cancel := context.WithTimeout(ctx, SearchTimeout)
	defer cancel()
	// Ask for a few more when some may be removed (the providers cap at 10
	// or 20).
	want := cfg.Results
	if len(cfg.Blocked) > 0 {
		want = min(cfg.Results+5, 10)
	}
	req, err := c.searchRequest(ctx, cfg, query, want)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
			return nil, errors.New(label(cfg.Provider) + " did not answer in time.")
		}
		return nil, errors.New(label(cfg.Provider) + " could not be reached.")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, serviceErr(cfg.Provider, resp.StatusCode, raw)
	}
	all, err := parseResults(cfg.Provider, raw)
	if err != nil {
		return nil, err
	}
	out := make([]Result, 0, cfg.Results)
	for _, r := range all {
		u, err := url.Parse(r.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			continue
		}
		if len(cfg.Blocked) > 0 && MatchDomain(u.Hostname(), cfg.Blocked) {
			continue
		}
		r.Title, r.Snippet = collapse(r.Title), Cut(collapse(r.Snippet), 500)
		if r.Title == "" {
			r.Title = u.Hostname()
		}
		out = append(out, r)
		if len(out) == cfg.Results {
			break
		}
	}
	return out, nil
}

// searchRequest is each provider's own request, safe search in its own
// parameter. Tavily has none: its results are not filtered.
func (c *Client) searchRequest(ctx context.Context, cfg SearchConfig, q string, n int) (*http.Request, error) {
	get := func(base string, v url.Values) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, base+"?"+v.Encode(), nil)
	}
	switch cfg.Provider {
	case "tavily":
		body, _ := json.Marshal(map[string]any{"query": q, "max_results": n, "search_depth": "basic"})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoints.Tavily, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+cfg.Key)
		return req, nil
	case "brave":
		safe := "off"
		if cfg.Safe {
			safe = "strict"
		}
		req, err := get(c.Endpoints.Brave, url.Values{"q": {q}, "count": {strconv.Itoa(n)}, "safesearch": {safe}})
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-Subscription-Token", cfg.Key)
		return req, nil
	case "serpapi":
		return get(c.Endpoints.SerpAPI, url.Values{"engine": {"google"}, "q": {q}, "num": {strconv.Itoa(n)},
			"safe": {safeWord(cfg.Safe)}, "api_key": {cfg.Key}})
	case "google":
		return get(c.Endpoints.Google, url.Values{"key": {cfg.Key}, "cx": {cfg.EngineID}, "q": {q},
			"num": {strconv.Itoa(n)}, "safe": {safeWord(cfg.Safe)}})
	case "searxng":
		safe := "0"
		if cfg.Safe {
			safe = "2"
		}
		req, err := get(strings.TrimRight(cfg.URL, "/")+"/search", url.Values{"q": {q}, "format": {"json"}, "safesearch": {safe}})
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		return req, nil
	}
	return nil, errors.New("Unknown search provider.")
}

func safeWord(on bool) string {
	if on {
		return "active"
	}
	return "off"
}

// parseResults reads each provider's answer into title, URL and snippet.
func parseResults(provider string, raw []byte) ([]Result, error) {
	type item struct {
		Title       string `json:"title"`
		URL         string `json:"url"`
		Link        string `json:"link"`
		Content     string `json:"content"`
		Description string `json:"description"`
		Snippet     string `json:"snippet"`
	}
	var out struct {
		Results []item `json:"results"`
		Web     struct {
			Results []item `json:"results"`
		} `json:"web"`
		Organic []item `json:"organic_results"`
		Items   []item `json:"items"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		if provider == "searxng" {
			return nil, errors.New("SearXNG did not answer in JSON. Turn on the json format in its settings.yml.")
		}
		return nil, errors.New(label(provider) + " returned an answer that could not be read.")
	}
	if out.Error != "" && provider == "serpapi" && !strings.HasPrefix(out.Error, "Google hasn't returned any results") {
		return nil, errors.New("SerpAPI: " + Cut(out.Error, 200))
	}
	var items []item
	switch provider {
	case "brave":
		items = out.Web.Results
	case "serpapi":
		items = out.Organic
	case "google":
		items = out.Items
	default:
		items = out.Results
	}
	res := make([]Result, 0, len(items))
	for _, it := range items {
		r := Result{Title: it.Title, URL: it.URL}
		if r.URL == "" {
			r.URL = it.Link
		}
		for _, s := range []string{it.Content, it.Description, it.Snippet} {
			if s != "" {
				r.Snippet = s
				break
			}
		}
		// Brave marks the query's words with <strong>.
		if provider == "brave" {
			_, r.Snippet = HTMLText(r.Snippet)
			_, r.Title = HTMLText(r.Title)
		}
		res = append(res, r)
	}
	return res, nil
}
