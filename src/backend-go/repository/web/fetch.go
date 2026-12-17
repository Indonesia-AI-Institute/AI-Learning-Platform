package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
)

// UserAgent is how the tutor's fetches name themselves, also to robots.txt.
const UserAgent = "AILearningPlatformBot"

// FetchConfig is Admin Settings' Web fetch section, key unsealed (P-7).
type FetchConfig struct {
	Mode     string // model.FetchDirect or model.FetchReader
	Reader   string // model.ReaderJina or model.ReaderFirecrwl
	Key      string
	Timeout  time.Duration
	MaxBytes int64
	Robots   bool
	Allowed  []string
}

// Page is a fetched page's text, cut for the tutor.
type Page struct {
	URL   string
	Title string
	Text  string
	// Bytes is how much of the body was read.
	Bytes int
}

// Endpoints are the reader services' addresses; tests point them at an
// httptest server.
type Endpoints struct {
	Jina, Firecrawl                string
	Tavily, Brave, SerpAPI, Google string
}

// DefaultEndpoints are the services' public APIs.
var DefaultEndpoints = Endpoints{
	Jina:      "https://r.jina.ai/",
	Firecrawl: "https://api.firecrawl.dev/v1/scrape",
	Tavily:    "https://api.tavily.com/search",
	Brave:     "https://api.search.brave.com/res/v1/web/search",
	SerpAPI:   "https://serpapi.com/search.json",
	Google:    "https://www.googleapis.com/customsearch/v1",
}

// Client runs searches and fetches. One is shared by the API.
type Client struct {
	Endpoints Endpoints
	// HTTP reaches the search providers and reader services, whose
	// addresses are the admin's (like an AI connection's base URL).
	HTTP     *http.Client
	Resolver Resolver
	// Public decides a fetched page's addresses; nil is the real rule.
	Public func(netip.Addr) bool
}

func NewClient() *Client {
	return &Client{Endpoints: DefaultEndpoints, HTTP: &http.Client{Timeout: 30 * time.Second}, Resolver: net.DefaultResolver}
}

func (c *Client) guard(allowed []string) *guard {
	public := c.Public
	if public == nil {
		public = publicAddr
	}
	return &guard{resolver: c.Resolver, public: public, allowed: allowed}
}

// Robots caches robots.txt per host for one tutor reply.
type Robots struct {
	mu    sync.Mutex
	rules map[string]*robotsRules
}

func NewRobots() *Robots { return &Robots{rules: map[string]*robotsRules{}} }

// CheckFetchURL reads the URL the admin or the tutor gave: http(s), a host,
// and inside the allowed domains.
func CheckFetchURL(raw string, allowed []string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, &BlockedError{Msg: MsgFullURL}
	}
	if err := (&guard{allowed: allowed}).checkURL(u); err != nil {
		return nil, err
	}
	u.Fragment = ""
	return u, nil
}

// Fetch gets one page as text. A direct fetch goes through the guard and,
// when on, robots.txt; a reader service gets the URL only after the same
// address check, since it would fetch what we refuse.
func (c *Client) Fetch(ctx context.Context, cfg FetchConfig, raw string, robots *Robots) (*Page, error) {
	u, err := CheckFetchURL(raw, cfg.Allowed)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	g := c.guard(cfg.Allowed)
	if cfg.Mode == "reader" {
		if err := g.checkHost(ctx, u.Hostname()); err != nil {
			return nil, err
		}
		return c.read(ctx, cfg, u)
	}
	hc := g.client(cfg.Timeout)
	defer hc.CloseIdleConnections()
	if cfg.Robots {
		if robots == nil {
			robots = NewRobots()
		}
		ok, err := robots.allowed(ctx, hc, u, cfg.MaxBytes)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, &BlockedError{Msg: MsgRobots}
		}
	}
	return direct(ctx, hc, u, cfg.MaxBytes)
}

// checkHost resolves host and refuses it like a direct fetch's dial would.
func (g *guard) checkHost(ctx context.Context, host string) error {
	if ip, err := netip.ParseAddr(host); err == nil {
		if !g.public(ip) {
			return &BlockedError{Msg: MsgBlockedPrivate}
		}
		return nil
	}
	ips, err := g.resolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("could not find %s", host)
	}
	for _, ip := range ips {
		if !g.public(ip) {
			return &BlockedError{Msg: MsgBlockedPrivate}
		}
	}
	return nil
}

// fetchErr unwraps the guard's refusal from the url.Error a redirect or
// dial wraps it in.
func fetchErr(err error) error {
	if b, ok := IsBlocked(err); ok {
		return b
	}
	if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
		return errors.New("The page did not answer in time.")
	}
	return err
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// textTypes are what a page fetch reads.
var textTypes = map[string]bool{"text/html": true, "application/xhtml+xml": true, "text/plain": true}

func direct(ctx context.Context, hc *http.Client, u *url.URL, max int64) (*Page, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "text/html, text/plain;q=0.9")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fetchErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("The page answered %d.", resp.StatusCode)
	}
	ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if ct == "" {
		ct = "text/html"
	}
	if !textTypes[ct] {
		return nil, fmt.Errorf("Not a web page (%s).", ct)
	}
	// The body is cut at the max page size, not refused.
	body, err := io.ReadAll(io.LimitReader(resp.Body, max))
	if err != nil {
		return nil, fetchErr(err)
	}
	p := &Page{URL: resp.Request.URL.String(), Bytes: len(body)}
	if ct == "text/plain" {
		p.Text = tidy(string(body))
	} else {
		p.Title, p.Text = HTMLText(string(body))
	}
	p.Text = Cut(p.Text, MaxTutorChars)
	if p.Title == "" {
		p.Title = resp.Request.URL.Hostname()
	}
	return p, nil
}

// read fetches through the reader service (Jina Reader or Firecrawl),
// which returns the page as text.
func (c *Client) read(ctx context.Context, cfg FetchConfig, u *url.URL) (*Page, error) {
	var req *http.Request
	var err error
	switch cfg.Reader {
	case "firecrawl":
		body, _ := json.Marshal(map[string]any{"url": u.String(), "formats": []string{"markdown"}, "onlyMainContent": true})
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoints.Firecrawl, bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
		}
	default:
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, c.Endpoints.Jina+u.String(), nil)
		if err == nil {
			req.Header.Set("Accept", "application/json")
			req.Header.Set("X-Return-Format", "text")
		}
	}
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Key)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fetchErr(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, cfg.MaxBytes+64*1024))
	if err != nil {
		return nil, fetchErr(err)
	}
	if resp.StatusCode >= 300 {
		return nil, serviceErr(cfg.Reader, resp.StatusCode, raw)
	}
	p := &Page{URL: u.String(), Bytes: len(raw)}
	if cfg.Reader == "firecrawl" {
		var out struct {
			Data struct {
				Markdown string `json:"markdown"`
				Metadata struct {
					Title string `json:"title"`
				} `json:"metadata"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, errors.New("Firecrawl returned an answer that could not be read.")
		}
		p.Title, p.Text = out.Data.Metadata.Title, out.Data.Markdown
	} else {
		var out struct {
			Data struct {
				Title   string `json:"title"`
				Content string `json:"content"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, errors.New("Jina Reader returned an answer that could not be read.")
		}
		p.Title, p.Text = out.Data.Title, out.Data.Content
	}
	p.Text = Cut(tidy(p.Text), MaxTutorChars)
	if p.Title == "" {
		p.Title = u.Hostname()
	}
	return p, nil
}

// serviceErr is a provider's refusal as the admin reads it: the status and
// the start of its message, never the request (which holds the key).
func serviceErr(name string, status int, body []byte) error {
	msg := providerMessage(body)
	msg = Cut(collapse(msg), 200)
	if msg == "" {
		return fmt.Errorf("%s answered %d.", label(name), status)
	}
	return fmt.Errorf("%s answered %d: %s", label(name), status, msg)
}

// providerMessage finds the message in a provider's error body: a string
// at detail, error or message, or one level inside them (Tavily's
// {"detail":{"error":…}}, Google's {"error":{"message":…}}); else the body.
func providerMessage(body []byte) string {
	var obj map[string]any
	if json.Unmarshal(body, &obj) != nil {
		return string(body)
	}
	keys := []string{"detail", "error", "message"}
	for _, k := range keys {
		switch v := obj[k].(type) {
		case string:
			return v
		case map[string]any:
			for _, k2 := range keys {
				if m, ok := v[k2].(string); ok {
					return m
				}
			}
		}
	}
	return string(body)
}

func label(name string) string {
	switch name {
	case "tavily":
		return "Tavily"
	case "brave":
		return "Brave Search"
	case "serpapi":
		return "SerpAPI"
	case "google":
		return "Google Programmable Search"
	case "searxng":
		return "SearXNG"
	case "firecrawl":
		return "Firecrawl"
	}
	return "Jina Reader"
}
