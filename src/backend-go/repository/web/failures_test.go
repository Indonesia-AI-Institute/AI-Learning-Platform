package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

// badURL is an address no request can be made for.
const badURL = "http://bad\x7f/"

// emptyResolver finds a host that has no address.
type emptyResolver struct{}

func (emptyResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return nil, nil
}

// cutShort promises more bytes than it sends, so reading the body fails.
func cutShort(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Length", "100")
	fmt.Fprint(w, "short")
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestDial(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	loopback := func(ip netip.Addr) bool { return ip.IsLoopback() }
	hosts := fakeResolver{"public.test": "127.0.0.1", "private.test": "10.0.0.5"}
	for _, c := range []struct {
		name     string
		resolver Resolver
		public   func(netip.Addr) bool
		addr     string
		want     string // "" connects
	}{
		{"a host", hosts, loopback, "public.test:" + portOf(srv), ""},
		{"an address", hosts, loopback, "127.0.0.1:" + portOf(srv), ""},
		{"no port", hosts, loopback, "public.test", "address public.test: missing port in address"},
		{"an unknown host", hosts, loopback, "nowhere.test:80", "could not find nowhere.test"},
		{"a host without an address", emptyResolver{}, loopback, "empty.test:80", "could not find empty.test"},
		{"a private host", hosts, loopback, "private.test:80", MsgBlockedPrivate},
		{"nothing listens", hosts, loopback, "public.test:1", "connection refused"},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := &guard{resolver: c.resolver, public: c.public}
			conn, err := g.dial(context.Background(), "tcp", c.addr)
			if conn != nil {
				conn.Close()
			}
			if (conn != nil) != (c.want == "") || !strings.HasSuffix(errText(err), c.want) {
				t.Fatalf("got %v, %v; want %q", conn, err, c.want)
			}
		})
	}
}

// A page that answers badly, and a robots.txt that does.
func TestFetchDirectFailures(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/cut", cutShort)
	mux.HandleFunc("/untyped", func(w http.ResponseWriter, _ *http.Request) {
		w.Header()["Content-Type"] = nil
		fmt.Fprint(w, "<p>words</p>")
	})
	srv := httptest.NewServer(mux) // no robots.txt: everything is allowed
	defer srv.Close()
	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://private.test/robots.txt", http.StatusFound)
	}))
	defer private.Close()
	base := "http://public.test:" + portOf(srv)
	for _, c := range []struct {
		name   string
		public func(netip.Addr) bool // nil is testClient's
		url    string
		robots *Robots
		text   string
		err    string
	}{
		{"a missing robots.txt allows", nil, base + "/untyped", nil, "words", ""},
		{"a page cut short", nil, base + "/cut", NewRobots(), "", "unexpected EOF"},
		{"robots.txt leads to a private address", nil, "http://public.test:" + portOf(private) + "/", NewRobots(), "", MsgBlockedPrivate},
		{"nothing answers, robots.txt neither", nil, "http://public.test:1", NewRobots(), "", "connection refused"},
		{"an IPv6 zone", nil, "http://[fe80::1%25en0]/?q=1", NewRobots(), "", MsgBlockedPrivate},
		{"the real rule refuses loopback", publicAddr, base + "/untyped", nil, "", MsgBlockedPrivate},
		{"not a URL", nil, badURL, nil, "", MsgFullURL},
	} {
		t.Run(c.name, func(t *testing.T) {
			cl := testClient(nil)
			if c.public != nil {
				cl.Public = nil // the default
			}
			p, err := cl.Fetch(context.Background(), FetchConfig{Mode: "direct", Timeout: 5 * time.Second, MaxBytes: 1 << 20, Robots: true}, c.url, c.robots)
			if (err == nil) != (c.err == "") || !strings.HasSuffix(errText(err), c.err) {
				t.Fatalf("err = %v, want %q", err, c.err)
			}
			if err == nil && (p.Text != c.text || p.Title != "public.test") {
				t.Fatalf("page %+v", p)
			}
		})
	}
}

func TestFetchReaderFailures(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/cut/", cutShort)
	mux.HandleFunc("/html/", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>") })
	mux.HandleFunc("/untitled/", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"data":{"content":"words"}}`) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	for _, c := range []struct {
		name, reader, service, url string
		resolver                   Resolver
		want                       string // the error, or the title
		ok                         bool
	}{
		{"no title: the host", "jina", srv.URL + "/untitled/", "https://public.test/", nil, "public.test", true},
		{"a public address", "jina", srv.URL + "/untitled/", "https://127.0.0.1/", nil, "127.0.0.1", true},
		{"a private address", "jina", srv.URL + "/untitled/", "https://10.0.0.5/", nil, MsgBlockedPrivate, false},
		{"an unknown host", "jina", srv.URL + "/untitled/", "https://nowhere.test/", nil, "could not find nowhere.test", false},
		{"a host without an address", "jina", srv.URL + "/untitled/", "https://public.test/", emptyResolver{}, "could not find public.test", false},
		{"Jina at a bad address", "jina", badURL, "https://public.test/", nil, "invalid control character in URL", false},
		{"Firecrawl at a bad address", "firecrawl", badURL, "https://public.test/", nil, "invalid control character in URL", false},
		{"the service is down", "jina", "http://127.0.0.1:1/", "https://public.test/", nil, "connection refused", false},
		{"an answer cut short", "jina", srv.URL + "/cut/", "https://public.test/", nil, "unexpected EOF", false},
		{"Jina without JSON", "jina", srv.URL + "/html/", "https://public.test/", nil, "Jina Reader returned an answer that could not be read.", false},
		{"Firecrawl without JSON", "firecrawl", srv.URL + "/html/", "https://public.test/", nil, "Firecrawl returned an answer that could not be read.", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cl := testClient(srv)
			cl.Endpoints.Jina, cl.Endpoints.Firecrawl = c.service, c.service
			if c.resolver != nil {
				cl.Resolver = c.resolver
			}
			p, err := cl.Fetch(context.Background(), FetchConfig{Mode: "reader", Reader: c.reader, Timeout: 5 * time.Second, MaxBytes: 1 << 20}, c.url, nil)
			if c.ok {
				if err != nil || p.Title != c.want {
					t.Fatalf("got %+v, %v", p, err)
				}
				return
			}
			if !strings.Contains(errText(err), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestSearchFailures(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/cut", cutShort)
	mux.HandleFunc("/html", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>") })
	mux.HandleFunc("/quota", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"error":"You have run out of searches."}`)
	})
	mux.HandleFunc("/none", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"error":"Google hasn't returned any results for this query."}`)
	})
	mux.HandleFunc("/slow", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	mux.HandleFunc("/many", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"results":[{"url":"https://a.org/1"},{"title":"two","url":"https://b.org/2"},{"title":"three","url":"https://c.org/3"}]}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	soon := func() (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.Background(), 50*time.Millisecond)
	}
	for _, c := range []struct {
		name, provider, endpoint, query string
		ctx                             func() (context.Context, context.CancelFunc)
		want                            string // the error, or the titles
		ok                              bool
	}{
		{"no query", "tavily", "", "  ", nil, "The search query is empty.", false},
		{"an unknown provider", "bing", "", "q", nil, "Unknown search provider.", false},
		{"Tavily at a bad address", "tavily", badURL, "q", nil, "invalid control character in URL", false},
		{"Brave at a bad address", "brave", badURL, "q", nil, "invalid control character in URL", false},
		{"SerpAPI at a bad address", "serpapi", badURL, "q", nil, "invalid control character in URL", false},
		{"SearXNG at a bad address", "searxng", badURL, "q", nil, "invalid control character in URL", false},
		{"Google does not answer in time", "google", srv.URL + "/slow", "q", soon, "Google Programmable Search did not answer in time.", false},
		{"Brave is down", "brave", "http://127.0.0.1:1", "q", nil, "Brave Search could not be reached.", false},
		{"an answer cut short", "tavily", srv.URL + "/cut", "q", nil, "unexpected EOF", false},
		{"an answer that is not JSON", "tavily", srv.URL + "/html", "q", nil, "Tavily returned an answer that could not be read.", false},
		{"SerpAPI refuses inside an answer", "serpapi", srv.URL + "/quota", "q", nil, "SerpAPI: You have run out of searches.", false},
		{"SerpAPI found nothing", "serpapi", srv.URL + "/none", "q", nil, "", true},
		{"no more than asked for, untitled by its host", "tavily", srv.URL + "/many", "q", nil, "a.org, two", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			cl := testClient(srv)
			cl.Endpoints = Endpoints{Tavily: c.endpoint, Brave: c.endpoint, SerpAPI: c.endpoint, Google: c.endpoint}
			ctx, cancel := context.Background(), context.CancelFunc(func() {})
			if c.ctx != nil {
				ctx, cancel = c.ctx()
			}
			defer cancel()
			res, err := cl.Search(ctx, SearchConfig{Provider: c.provider, URL: c.endpoint, Results: 2}, c.query)
			if !c.ok {
				if !strings.Contains(errText(err), c.want) || err == nil {
					t.Fatalf("err = %v, want %q", err, c.want)
				}
				return
			}
			var titles []string
			for _, r := range res {
				titles = append(titles, r.Title)
			}
			if err != nil || strings.Join(titles, ", ") != c.want {
				t.Fatalf("got %q, %v; want %q", titles, err, c.want)
			}
		})
	}
}

// What the admin reads of a provider's refusal: its message, wherever the
// provider puts it.
func TestServiceErr(t *testing.T) {
	for _, c := range []struct{ name, provider, body, want string }{
		{"a message inside detail", "tavily", `{"detail":{"error":"Bad key"}}`, "Tavily answered 401: Bad key"},
		{"a plain message", "brave", `{"message":"Slow down"}`, "Brave Search answered 401: Slow down"},
		{"no message in it", "google", `{"error":{"code":1}}`, `Google Programmable Search answered 401: {"error":{"code":1}}`},
		{"not JSON", "serpapi", "nope\n nope", "SerpAPI answered 401: nope nope"},
		{"nothing", "firecrawl", "", "Firecrawl answered 401."},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := serviceErr(c.provider, 401, []byte(c.body)).Error(); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestRobotsLines(t *testing.T) {
	for _, c := range []struct {
		name, robots, path string
		want               bool
	}{
		{"comments and other lines are skipped", "# hello\nSitemap\nUser-agent: * # all\nDisallow: /a # no\n", "/a", false},
		{"two agents share a group", "User-agent: OtherBot\nUser-agent: AILearningPlatformBot\nDisallow: /a\n", "/a", false},
		{"a second star matches nothing", "User-agent: *\nDisallow: /a*b*c\n", "/a-b-d", true},
		{"the end is found after a longer run", "User-agent: *\nDisallow: /*.pdf$\n", "/a.pdf.pdf", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := parseRobots(strings.NewReader(c.robots)).permits(c.path); got != c.want {
				t.Fatalf("permits(%s) = %v", c.path, got)
			}
		})
	}
}

func TestCleanDomainLabels(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"an empty label", "a..com", ""},
		{"a letter that is not ASCII", "é.com", ""},
		{"a label too long", strings.Repeat("a", 64) + ".com", ""},
		{"digits and hyphens", "a-1.com", "a-1.com"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := CleanDomain(c.in); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestFetchErr(t *testing.T) {
	other := errors.New("other")
	for _, c := range []struct {
		name string
		in   error
		want string
	}{
		{"the guard's refusal, unwrapped", &url.Error{Op: "Get", URL: "x", Err: &BlockedError{Msg: MsgTooManyHops}}, MsgTooManyHops},
		{"a deadline", fmt.Errorf("x: %w", context.DeadlineExceeded), "The page did not answer in time."},
		{"anything else", other, "other"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := fetchErr(c.in).Error(); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}
