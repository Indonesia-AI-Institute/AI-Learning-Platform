package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPublicAddr(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"93.184.216.34", true},
		{"2606:4700::1111", true},
		{"127.0.0.1", false},
		{"::1", false},
		{"10.1.2.3", false},
		{"172.16.0.1", false},
		{"192.168.1.1", false},
		{"169.254.169.254", false}, // cloud metadata
		{"fe80::1", false},
		{"fd00::1", false}, // unique local
		{"0.0.0.0", false},
		{"::", false},
		{"100.64.0.1", false}, // carrier NAT
		{"224.0.0.1", false},
		{"::ffff:10.0.0.1", false}, // IPv4 inside IPv6
		{"::ffff:93.184.216.34", true},
	}
	for _, c := range cases {
		t.Run(c.ip, func(t *testing.T) {
			if got := publicAddr(netip.MustParseAddr(c.ip)); got != c.want {
				t.Fatalf("publicAddr(%s) = %v, want %v", c.ip, got, c.want)
			}
		})
	}
}

func TestDomains(t *testing.T) {
	match := []struct {
		name, host string
		domains    []string
		want       bool
	}{
		{"same", "example.com", []string{"example.com"}, true},
		{"subdomain", "en.wikipedia.org", []string{"wikipedia.org"}, true},
		{"case and dot", "EN.Wikipedia.org.", []string{"wikipedia.org"}, true},
		{"lookalike", "notwikipedia.org", []string{"wikipedia.org"}, false},
		{"none", "example.com", nil, false},
	}
	for _, c := range match {
		t.Run("match "+c.name, func(t *testing.T) {
			if got := MatchDomain(c.host, c.domains); got != c.want {
				t.Fatalf("got %v", got)
			}
		})
	}
	clean := []struct{ in, want string }{
		{" Example.COM ", "example.com"},
		{"sub.example.co.id", "sub.example.co.id"},
		{"xn--bcher-kva.example", "xn--bcher-kva.example"},
		{"https://example.com", ""},
		{"example.com/path", ""},
		{"example.com:8080", ""},
		{"localhost", ""},
		{"-bad.com", ""},
		{"ex ample.com", ""},
		{"", ""},
	}
	for _, c := range clean {
		t.Run("clean "+c.in, func(t *testing.T) {
			if got := CleanDomain(c.in); got != c.want {
				t.Fatalf("CleanDomain(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestHTMLText(t *testing.T) {
	cases := []struct {
		name, doc, title, text string
	}{
		{"paragraphs", "<html><head><title> Newton's laws </title><style>p{}</style></head><body><p>First   law.</p><p>Second <b>law</b>.</p></body></html>",
			"Newton's laws", "First law.\nSecond law."},
		{"scripts and nav dropped", "<body><nav>Menu</nav><script>alert(1)</script><h1>Title</h1><div>Body &amp; more</div><footer>c</footer></body>",
			"", "Title\nBody & more"},
		{"self-closing svg keeps text", "<p>a<svg/>b</p><p>c</p>", "", "ab\nc"},
		{"list", "<ul><li>one</li><li>two</li></ul>", "", "one\ntwo"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			title, text := HTMLText(c.doc)
			if title != c.title || text != c.text {
				t.Fatalf("got (%q, %q), want (%q, %q)", title, text, c.title, c.text)
			}
		})
	}
}

func TestCut(t *testing.T) {
	cases := []struct {
		name, in string
		n        int
		want     string
	}{
		{"short", "abc", 5, "abc"},
		{"exact", "abcde", 5, "abcde"},
		{"cut runes", "héllo wörld", 5, "héllo\n[… cut]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Cut(c.in, c.n); got != c.want {
				t.Fatalf("got %q", got)
			}
		})
	}
}

func TestRobots(t *testing.T) {
	const txt = `
User-agent: *
Disallow: /private
Allow: /private/open
Disallow: /*.pdf$

User-agent: OtherBot
Disallow: /
`
	const mine = `
User-agent: *
Disallow: /

User-agent: AILearningPlatformBot
Disallow: /admin
`
	cases := []struct {
		name, robots, path string
		want               bool
	}{
		{"open path", txt, "/page", true},
		{"disallowed", txt, "/private/x", false},
		{"allow wins longer", txt, "/private/open/x", true},
		{"wildcard end", txt, "/a/b.pdf", false},
		{"wildcard not end", txt, "/a/b.pdf?x=1", true},
		{"our group over star", mine, "/page", true},
		{"our group disallow", mine, "/admin/x", false},
		{"empty file", "", "/anything", true},
		{"empty disallow allows", "User-agent: *\nDisallow:\n", "/x", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseRobots(strings.NewReader(c.robots)).permits(c.path); got != c.want {
				t.Fatalf("permits(%s) = %v", c.path, got)
			}
		})
	}
}

// fakeResolver answers the .test hosts tests use.
type fakeResolver map[string]string

func (f fakeResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	ip, ok := f[host]
	if !ok {
		return nil, errors.New("no such host")
	}
	return []netip.Addr{netip.MustParseAddr(ip)}, nil
}

// testClient fetches from httptest servers: 127.0.0.1 counts as public,
// 10.0.0.0/8 stays private.
func testClient(srv *httptest.Server) *Client {
	c := NewClient()
	c.Resolver = fakeResolver{"public.test": "127.0.0.1", "private.test": "10.0.0.5", "meta.test": "169.254.169.254"}
	c.Public = func(ip netip.Addr) bool { return ip.String() == "127.0.0.1" }
	if srv != nil {
		c.HTTP = srv.Client()
	}
	return c
}

func portOf(srv *httptest.Server) string {
	u, _ := url.Parse(srv.URL)
	return u.Port()
}

func TestFetchDirect(t *testing.T) {
	var hops atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "User-agent: *\nDisallow: /secret\n")
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != UserAgent {
			http.Error(w, "ua", 400)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<title>Gravity</title><p>Things fall.</p>")
	})
	mux.HandleFunc("/text", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, "plain words")
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, strings.Repeat("a", 5000))
	})
	mux.HandleFunc("/image", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	mux.HandleFunc("/secret", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "x") })
	mux.HandleFunc("/missing", func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) })
	mux.HandleFunc("/slow", func(w http.ResponseWriter, _ *http.Request) { time.Sleep(500 * time.Millisecond) })
	mux.HandleFunc("/to-private", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://private.test:"+r.Host[strings.LastIndex(r.Host, ":")+1:]+"/page", http.StatusFound)
	})
	mux.HandleFunc("/to-page", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/page", http.StatusFound)
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) {
		hops.Add(1)
		http.Redirect(w, r, "/loop", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	port := portOf(srv)
	base := "http://public.test:" + port

	cfg := FetchConfig{Mode: "direct", Timeout: 2 * time.Second, MaxBytes: 2 << 20, Robots: true}
	cases := []struct {
		name    string
		url     string
		cfg     func(FetchConfig) FetchConfig
		title   string
		text    string
		bytes   int
		errText string
	}{
		{name: "html page through pinned DNS", url: base + "/page", title: "Gravity", text: "Things fall."},
		{name: "plain text", url: base + "/text", title: "public.test", text: "plain words"},
		{name: "redirect followed", url: base + "/to-page", title: "Gravity", text: "Things fall."},
		{name: "size cut", url: base + "/big", cfg: func(c FetchConfig) FetchConfig { c.MaxBytes = 100; return c }, bytes: 100},
		{name: "not a page", url: base + "/image", errText: "Not a web page (image/png)."},
		{name: "status", url: base + "/missing", errText: "The page answered 404."},
		{name: "robots refuses", url: base + "/secret", errText: MsgRobots},
		{name: "robots off", url: base + "/secret", cfg: func(c FetchConfig) FetchConfig { c.Robots = false; return c }, text: "x"},
		{name: "timeout", url: base + "/slow", cfg: func(c FetchConfig) FetchConfig { c.Timeout = 100 * time.Millisecond; return c }, errText: "The page did not answer in time."},
		{name: "loopback literal", url: "http://127.0.0.2:" + port + "/page", errText: MsgBlockedPrivate},
		{name: "private host", url: "http://private.test:" + port + "/page", errText: MsgBlockedPrivate},
		{name: "cloud metadata", url: "http://meta.test/latest", errText: MsgBlockedPrivate},
		{name: "redirect to private", url: base + "/to-private", errText: MsgBlockedPrivate},
		{name: "too many redirects", url: base + "/loop", errText: MsgTooManyHops},
		{name: "scheme", url: "file:///etc/passwd", errText: MsgFullURL},
		{name: "no host", url: "https:///x", errText: MsgFullURL},
		{name: "allowed domains refuse", url: base + "/page", cfg: func(c FetchConfig) FetchConfig { c.Allowed = []string{"wikipedia.org"}; return c }, errText: MsgNotAllowed},
		{name: "allowed domains admit", url: base + "/page", cfg: func(c FetchConfig) FetchConfig { c.Allowed = []string{"public.test"}; return c }, title: "Gravity", text: "Things fall."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			conf := cfg
			if c.cfg != nil {
				conf = c.cfg(cfg)
			}
			p, err := testClient(nil).Fetch(context.Background(), conf, c.url, NewRobots())
			if c.errText != "" {
				if err == nil || err.Error() != c.errText {
					t.Fatalf("err = %v, want %q", err, c.errText)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.title != "" && p.Title != c.title {
				t.Fatalf("title %q", p.Title)
			}
			if c.text != "" && p.Text != c.text {
				t.Fatalf("text %q", p.Text)
			}
			if c.bytes != 0 && p.Bytes != c.bytes {
				t.Fatalf("bytes %d", p.Bytes)
			}
		})
	}
	if n := hops.Load(); n != MaxRedirects+1 {
		t.Fatalf("loop followed %d hops, want %d", n, MaxRedirects+1)
	}
}

func TestFetchReader(t *testing.T) {
	var got struct {
		path, auth, body string
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got.path, got.auth, got.body = r.URL.Path, r.Header.Get("Authorization"), string(b)
		switch {
		case strings.HasPrefix(r.URL.Path, "/jina/"):
			fmt.Fprint(w, `{"data":{"title":"Jina title","content":"Jina text"}}`)
		case r.URL.Path == "/fire":
			fmt.Fprint(w, `{"success":true,"data":{"markdown":"Fire text","metadata":{"title":"Fire title"}}}`)
		default:
			w.WriteHeader(401)
			fmt.Fprint(w, `{"error":"Invalid API key"}`)
		}
	}))
	defer srv.Close()
	cases := []struct {
		name, reader, url, wantTitle, wantText, wantPath, wantBody, errText string
		jina                                                                string
	}{
		{name: "jina", reader: "jina", url: "https://public.test/a", jina: srv.URL + "/jina/",
			wantTitle: "Jina title", wantText: "Jina text", wantPath: "/jina/https://public.test/a"},
		{name: "firecrawl", reader: "firecrawl", url: "https://public.test/a", wantTitle: "Fire title", wantText: "Fire text",
			wantPath: "/fire", wantBody: `"url":"https://public.test/a"`},
		{name: "service error", reader: "jina", url: "https://public.test/a", jina: srv.URL + "/bad/",
			errText: "Jina Reader answered 401: Invalid API key"},
		{name: "private refused before the service", reader: "jina", url: "https://private.test/a", jina: srv.URL + "/jina/",
			errText: MsgBlockedPrivate},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got.path = ""
			cl := testClient(srv)
			cl.Endpoints.Jina, cl.Endpoints.Firecrawl = c.jina, srv.URL+"/fire"
			p, err := cl.Fetch(context.Background(), FetchConfig{Mode: "reader", Reader: c.reader, Key: "rk",
				Timeout: 2 * time.Second, MaxBytes: 1 << 20}, c.url, nil)
			if c.errText != "" {
				if err == nil || err.Error() != c.errText {
					t.Fatalf("err = %v", err)
				}
				if c.errText == MsgBlockedPrivate && got.path != "" {
					t.Fatal("the reader service was called for a private address")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.Title != c.wantTitle || p.Text != c.wantText || got.path != c.wantPath || got.auth != "Bearer rk" ||
				!strings.Contains(got.body, c.wantBody) {
				t.Fatalf("page %+v, request %+v", p, got)
			}
		})
	}
}

func TestSearch(t *testing.T) {
	var last *http.Request
	var lastBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		last, lastBody = r, string(b)
		switch r.URL.Path {
		case "/tavily":
			fmt.Fprint(w, `{"results":[{"title":"T1","url":"https://a.org/1","content":"c1"},{"title":"T2","url":"https://ads.bad.com/x","content":"c2"},{"title":"T3","url":"https://b.org/3","content":"c3"}]}`)
		case "/brave":
			fmt.Fprint(w, `{"web":{"results":[{"title":"<strong>Brave</strong> one","url":"https://a.org/b","description":"the <strong>law</strong>"}]}}`)
		case "/serp":
			fmt.Fprint(w, `{"organic_results":[{"title":"S","link":"https://a.org/s","snippet":"s"}]}`)
		case "/google":
			fmt.Fprint(w, `{"items":[{"title":"G","link":"https://a.org/g","snippet":"g"},{"title":"bad","link":"javascript:alert(1)"}]}`)
		case "/searx/search":
			fmt.Fprint(w, `{"results":[{"title":"X","url":"https://a.org/x","content":"x"}]}`)
		case "/html/search":
			fmt.Fprint(w, `<html>not json</html>`)
		default:
			w.WriteHeader(403)
			fmt.Fprint(w, `{"error":{"code":403,"message":"Forbidden key"}}`)
		}
	}))
	defer srv.Close()
	cl := testClient(srv)
	cl.Endpoints = Endpoints{Tavily: srv.URL + "/tavily", Brave: srv.URL + "/brave", SerpAPI: srv.URL + "/serp", Google: srv.URL + "/google"}

	cases := []struct {
		name    string
		cfg     SearchConfig
		want    []string // result URLs
		snippet string
		check   func(t *testing.T, r *http.Request, body string)
		errText string
	}{
		{name: "tavily with blocked domain", cfg: SearchConfig{Provider: "tavily", Key: "tk", Results: 2, Blocked: []string{"bad.com"}},
			want: []string{"https://a.org/1", "https://b.org/3"},
			check: func(t *testing.T, r *http.Request, body string) {
				var b map[string]any
				json.Unmarshal([]byte(body), &b)
				if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer tk" || b["query"] != "newton" || b["max_results"] != float64(7) {
					t.Fatalf("request %s %v %s", r.Method, r.Header, body)
				}
			}},
		{name: "brave safe search strict", cfg: SearchConfig{Provider: "brave", Key: "bk", Results: 5, Safe: true},
			want: []string{"https://a.org/b"}, snippet: "the law",
			check: func(t *testing.T, r *http.Request, _ string) {
				q := r.URL.Query()
				if r.Header.Get("X-Subscription-Token") != "bk" || q.Get("safesearch") != "strict" || q.Get("count") != "5" || q.Get("q") != "newton" {
					t.Fatalf("request %v %v", r.Header, q)
				}
			}},
		{name: "serpapi safe off", cfg: SearchConfig{Provider: "serpapi", Key: "sk", Results: 3},
			want: []string{"https://a.org/s"},
			check: func(t *testing.T, r *http.Request, _ string) {
				q := r.URL.Query()
				if q.Get("api_key") != "sk" || q.Get("safe") != "off" || q.Get("num") != "3" || q.Get("engine") != "google" {
					t.Fatalf("query %v", q)
				}
			}},
		{name: "google drops a non-web link", cfg: SearchConfig{Provider: "google", Key: "gk", EngineID: "cx1", Results: 5, Safe: true},
			want: []string{"https://a.org/g"},
			check: func(t *testing.T, r *http.Request, _ string) {
				q := r.URL.Query()
				if q.Get("key") != "gk" || q.Get("cx") != "cx1" || q.Get("safe") != "active" {
					t.Fatalf("query %v", q)
				}
			}},
		{name: "searxng", cfg: SearchConfig{Provider: "searxng", URL: srv.URL + "/searx/", Results: 5, Safe: true},
			want: []string{"https://a.org/x"},
			check: func(t *testing.T, r *http.Request, _ string) {
				q := r.URL.Query()
				if r.URL.Path != "/searx/search" || q.Get("format") != "json" || q.Get("safesearch") != "2" {
					t.Fatalf("request %s %v", r.URL.Path, q)
				}
			}},
		{name: "searxng without json", cfg: SearchConfig{Provider: "searxng", URL: srv.URL + "/html", Results: 5},
			errText: "SearXNG did not answer in JSON. Turn on the json format in its settings.yml."},
		{name: "provider error", cfg: SearchConfig{Provider: "searxng", URL: srv.URL + "/nope", Results: 5},
			errText: "SearXNG answered 403: Forbidden key"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := cl.Search(context.Background(), c.cfg, " newton ")
			if c.errText != "" {
				if err == nil || err.Error() != c.errText {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var urls []string
			for _, r := range res {
				urls = append(urls, r.URL)
			}
			if strings.Join(urls, " ") != strings.Join(c.want, " ") {
				t.Fatalf("urls %v", urls)
			}
			if c.snippet != "" && res[0].Snippet != c.snippet {
				t.Fatalf("snippet %q", res[0].Snippet)
			}
			c.check(t, last, lastBody)
		})
	}
}

func TestCheckFetchURL(t *testing.T) {
	cases := []struct {
		raw     string
		allowed []string
		want    string
		err     string
	}{
		{raw: " https://example.com/a#top ", want: "https://example.com/a"},
		{raw: "http://example.com", want: "http://example.com"},
		{raw: "example.com", err: MsgFullURL},
		{raw: "ftp://example.com", err: MsgFullURL},
		{raw: "https://evil.com", allowed: []string{"example.com"}, err: MsgNotAllowed},
	}
	for _, c := range cases {
		t.Run(c.raw, func(t *testing.T) {
			u, err := CheckFetchURL(c.raw, c.allowed)
			if c.err != "" {
				if err == nil || err.Error() != c.err {
					t.Fatalf("err %v", err)
				}
				return
			}
			if err != nil || u.String() != c.want {
				t.Fatalf("got %v %v", u, err)
			}
		})
	}
}
