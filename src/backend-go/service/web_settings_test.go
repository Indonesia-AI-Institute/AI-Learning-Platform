package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/web"
)

func searchDraft(mod func(*WebSearchInput)) *WebSearchInput {
	in := &WebSearchInput{Enabled: true, Provider: model.SearchTavily, APIKey: strp("tvly-abcdefgh1234"), Results: 5, Safe: true}
	if mod != nil {
		mod(in)
	}
	return in
}

func fetchDraft(mod func(*WebFetchInput)) *WebFetchInput {
	in := &WebFetchInput{Enabled: true, Mode: model.FetchDirect, Reader: model.ReaderJina, Timeout: 15, MaxMB: 2, Robots: true}
	if mod != nil {
		mod(in)
	}
	return in
}

// PRD P-6, P-7 (D-035): the tab's save rules, with the design's hints.
func TestWebSettingsSave(t *testing.T) {
	cases := []struct {
		name  string
		in    WebInput
		check func(error) bool
	}{
		{"search saved", WebInput{Search: searchDraft(nil)}, noErr},
		{"results below 1", WebInput{Search: searchDraft(func(i *WebSearchInput) { i.Results = 0 })}, valueIs(MsgWebResults)},
		{"results above 10", WebInput{Search: searchDraft(func(i *WebSearchInput) { i.Results = 11 })}, valueIs(MsgWebResults)},
		{"key required while on", WebInput{Search: searchDraft(func(i *WebSearchInput) { i.APIKey = nil })}, valueIs(MsgConnKey)},
		{"no key needed while off", WebInput{Search: searchDraft(func(i *WebSearchInput) { i.APIKey, i.Enabled = nil, false })}, noErr},
		{"searxng needs no key", WebInput{Search: searchDraft(func(i *WebSearchInput) {
			i.Provider, i.APIKey, i.URL = model.SearchSearXNG, nil, "https://search.example.org/"
		})}, noErr},
		{"searxng needs its URL", WebInput{Search: searchDraft(func(i *WebSearchInput) { i.Provider, i.URL = model.SearchSearXNG, "" })}, valueIs(MsgWebURL)},
		{"searxng URL not a URL", WebInput{Search: searchDraft(func(i *WebSearchInput) { i.Provider, i.URL = model.SearchSearXNG, "search" })}, valueIs(MsgWebURLFull)},
		{"searxng over http refused", WebInput{Search: searchDraft(func(i *WebSearchInput) {
			i.Provider, i.URL = model.SearchSearXNG, "http://search.example.org"
		})}, valueIs(MsgConnHTTPS)},
		{"searxng over http on an internal host", WebInput{Search: searchDraft(func(i *WebSearchInput) {
			i.Provider, i.URL = model.SearchSearXNG, "http://vllm.internal:8080"
		})}, noErr},
		{"google needs its engine ID", WebInput{Search: searchDraft(func(i *WebSearchInput) { i.Provider = model.SearchGoogle })}, valueIs(MsgWebEngineID)},
		{"google with engine ID", WebInput{Search: searchDraft(func(i *WebSearchInput) { i.Provider, i.EngineID = model.SearchGoogle, "cx-1" })}, noErr},
		{"blocked domain with a scheme", WebInput{Search: searchDraft(func(i *WebSearchInput) { i.Blocked = []string{"https://spam.com"} })}, valueIs(MsgWebDomain)},
		{"too many domains", WebInput{Search: searchDraft(func(i *WebSearchInput) {
			for n := range 201 {
				i.Blocked = append(i.Blocked, fmt.Sprintf("d%d.com", n))
			}
		})}, valueIs(MsgWebDomains)},
		{"fetch saved", WebInput{Fetch: fetchDraft(nil)}, noErr},
		{"timeout 0", WebInput{Fetch: fetchDraft(func(i *WebFetchInput) { i.Timeout = 0 })}, valueIs(MsgWebTimeout)},
		{"timeout 31", WebInput{Fetch: fetchDraft(func(i *WebFetchInput) { i.Timeout = 31 })}, valueIs(MsgWebTimeout)},
		{"max page 6 MB", WebInput{Fetch: fetchDraft(func(i *WebFetchInput) { i.MaxMB = 6 })}, valueIs(MsgWebMaxMB)},
		{"reader needs its key", WebInput{Fetch: fetchDraft(func(i *WebFetchInput) { i.Mode = model.FetchReader })}, valueIs(MsgWebReaderKey)},
		{"reader with key", WebInput{Fetch: fetchDraft(func(i *WebFetchInput) { i.Mode, i.APIKey = model.FetchReader, strp("jina_abcdefgh1234") })}, noErr},
		{"allowed domain with a path", WebInput{Fetch: fetchDraft(func(i *WebFetchInput) { i.Allowed = []string{"wikipedia.org/wiki"} })}, valueIs(MsgWebDomain)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			in := c.in
			_, err := f.svc.Save(context.Background(), f.admin, SettingsInput{Web: &in})
			if !c.check(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// Keys are sealed, shown as masks, kept when blank, dropped when the
// service they belong to changes; the audit names fields, never values.
func TestWebSettingsKeys(t *testing.T) {
	type step struct {
		in        WebInput
		mask      *string
		key       string // the stored key, unsealed; "" for none
		audit     []string
		blocked   []string
		wantError string
	}
	cases := []struct {
		name  string
		steps []step
	}{
		{"first save seals the key and lists the fields", []step{{
			in:      WebInput{Search: searchDraft(func(i *WebSearchInput) { i.Blocked = []string{" Spam.com ", "", "spam.com", "ads.net"} })},
			mask:    strp("tvl…1234"),
			key:     "tvly-abcdefgh1234",
			blocked: []string{"spam.com", "ads.net"},
			audit:   []string{"web.search.enabled", "web.search.key", "web.search.blocked_domains"},
		}}},
		{"blank key keeps it, nothing changed writes nothing", []step{
			{in: WebInput{Search: searchDraft(nil)}, mask: strp("tvl…1234"), key: "tvly-abcdefgh1234",
				audit: []string{"web.search.enabled", "web.search.key"}},
			{in: WebInput{Search: searchDraft(func(i *WebSearchInput) { i.APIKey = strp("  ") })}, mask: strp("tvl…1234"), key: "tvly-abcdefgh1234"},
		}},
		{"a new key replaces it", []step{
			{in: WebInput{Search: searchDraft(nil)}, mask: strp("tvl…1234"), key: "tvly-abcdefgh1234",
				audit: []string{"web.search.enabled", "web.search.key"}},
			{in: WebInput{Search: searchDraft(func(i *WebSearchInput) { i.APIKey = strp("tvly-zzzzzzzz9999") })},
				mask: strp("tvl…9999"), key: "tvly-zzzzzzzz9999", audit: []string{"web.search.key"}},
		}},
		{"another provider needs its own key", []step{
			{in: WebInput{Search: searchDraft(nil)}, mask: strp("tvl…1234"), key: "tvly-abcdefgh1234",
				audit: []string{"web.search.enabled", "web.search.key"}},
			{in: WebInput{Search: searchDraft(func(i *WebSearchInput) { i.Provider, i.APIKey = model.SearchBrave, nil })},
				mask: strp("tvl…1234"), key: "tvly-abcdefgh1234", wantError: MsgConnKey},
			{in: WebInput{Search: searchDraft(func(i *WebSearchInput) { i.Provider, i.APIKey, i.Enabled = model.SearchBrave, nil, false })},
				key: "", audit: []string{"web.search.enabled", "web.search.provider", "web.search.key"}},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			for i, s := range c.steps {
				before := len(f.repo.audits)
				in := s.in
				v, err := f.svc.Save(context.Background(), f.admin, SettingsInput{Web: &in})
				if s.wantError != "" {
					if !valueIs(s.wantError)(err) {
						t.Fatalf("step %d: err = %v", i, err)
					}
				} else if err != nil {
					t.Fatalf("step %d: %v", i, err)
				}
				st := f.repo.settings
				if !sameStr(st.WebSearchKeyMask, s.mask) {
					t.Fatalf("step %d: mask %v", i, st.WebSearchKeyMask)
				}
				got := ""
				if st.WebSearchKeyEnc != nil {
					if bytesContain(st.WebSearchKeyEnc, s.key) {
						t.Fatalf("step %d: the key is stored in the clear", i)
					}
					got, _ = f.box.Open(st.WebSearchKeyEnc)
				}
				if got != s.key {
					t.Fatalf("step %d: key %q", i, got)
				}
				var audit []string
				if len(f.repo.audits) > before {
					audit = f.repo.audits[len(f.repo.audits)-1].Fields
					for _, fl := range audit {
						if strings.Contains(fl, "tvly") {
							t.Fatalf("step %d: audit holds a value", i)
						}
					}
				}
				if !reflect.DeepEqual(audit, s.audit) {
					t.Fatalf("step %d: audit %v, want %v", i, audit, s.audit)
				}
				if s.blocked != nil && !reflect.DeepEqual([]string(st.WebSearchBlocked), s.blocked) {
					t.Fatalf("step %d: blocked %v", i, st.WebSearchBlocked)
				}
				if err == nil && v.Web.Search.KeyMask != nil && strings.Contains(*v.Web.Search.KeyMask, "abcdefgh") {
					t.Fatalf("step %d: the view shows the key", i)
				}
			}
		})
	}
}

func bytesContain(b []byte, s string) bool { return s != "" && strings.Contains(string(b), s) }

// Test search and Test fetch use the draft on screen, with the design's
// messages.
func TestWebTests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/searx/search":
			fmt.Fprint(w, `{"results":[{"title":"A","url":"https://a.org/1"},{"title":"B","url":"https://b.org/2"}]}`)
		case "/tavily":
			if r.Header.Get("Authorization") != "Bearer tvly-stored-key-1" {
				w.WriteHeader(401)
				fmt.Fprint(w, `{"detail":{"error":"Unauthorized: missing or invalid API key."}}`)
				return
			}
			fmt.Fprint(w, `{"results":[{"title":"T","url":"https://t.org"}]}`)
		case "/down":
			w.WriteHeader(503)
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<title>P</title><p>"+strings.Repeat("x", 3000)+"</p>")
		}
	}))
	defer srv.Close()
	port := srv.URL[strings.LastIndex(srv.URL, ":")+1:]

	setup := func(t *testing.T) *aiFixture {
		f := newAIFixture(t)
		cl := web.NewClient()
		cl.HTTP = srv.Client()
		cl.Endpoints.Tavily = srv.URL + "/tavily"
		cl.Resolver = fakeLookup{"site.test": "127.0.0.1", "intranet.test": "10.1.1.1"}
		cl.Public = func(ip netip.Addr) bool { return ip.String() == "127.0.0.1" }
		f.svc.SetWebClient(cl)
		f.svc.internalHosts = append(f.svc.internalHosts, "127.0.0.1")
		sealed, _ := f.box.Seal("tvly-stored-key-1")
		f.repo.settings.WebSearchKeyEnc, f.repo.settings.WebSearchKeyMask = sealed, strp("tvl…ey-1")
		return f
	}
	search := []struct {
		name, want string
		ok         bool
		in         *WebSearchInput
	}{
		{"off", MsgWebSearchOff, false, searchDraft(func(i *WebSearchInput) { i.Enabled = false })},
		{"searxng without URL", MsgWebURLFirst, false, searchDraft(func(i *WebSearchInput) { i.Provider, i.URL = model.SearchSearXNG, " " })},
		{"searxng results", "2 results in", true, searchDraft(func(i *WebSearchInput) { i.Provider, i.URL = model.SearchSearXNG, srv.URL+"/searx" })},
		{"blank key uses the stored one", "1 result in", true, searchDraft(func(i *WebSearchInput) { i.APIKey = nil })},
		{"a wrong draft key", "Tavily answered 401: Unauthorized: missing or invalid API key.", false, searchDraft(func(i *WebSearchInput) { i.APIKey = strp("bad-key-000000") })},
		{"an invalid draft", MsgWebResults, false, searchDraft(func(i *WebSearchInput) { i.Results = 20 })},
	}
	for _, c := range search {
		t.Run("search "+c.name, func(t *testing.T) {
			r, err := setup(t).svc.TestSearch(context.Background(), *c.in, "")
			if err != nil || r.OK != c.ok || !strings.HasPrefix(r.Message, c.want) {
				t.Fatalf("got %+v, %v", r, err)
			}
		})
	}
	fetch := []struct {
		name, url, want string
		ok              bool
		in              *WebFetchInput
	}{
		{"off", "https://site.test/", MsgWebFetchOff, false, fetchDraft(func(i *WebFetchInput) { i.Enabled = false })},
		{"fetched", "http://site.test:" + port + "/page", "Fetched 3 KB in", true, fetchDraft(func(i *WebFetchInput) { i.Robots = false })},
		{"private", "http://intranet.test/", web.MsgBlockedPrivate, false, fetchDraft(nil)},
		{"not allowed", "http://site.test:" + port + "/page", web.MsgNotAllowed, false, fetchDraft(func(i *WebFetchInput) { i.Allowed = []string{"wikipedia.org"} })},
		{"not a URL", "wikipedia", web.MsgFullURL, false, fetchDraft(nil)},
		{"a page that is down", "http://site.test:" + port + "/down", "The page answered 503", false, fetchDraft(func(i *WebFetchInput) { i.Robots = false })},
	}
	for _, c := range fetch {
		t.Run("fetch "+c.name, func(t *testing.T) {
			r, err := setup(t).svc.TestFetch(context.Background(), *c.in, c.url)
			if err != nil || r.OK != c.ok || !strings.HasPrefix(r.Message, c.want) {
				t.Fatalf("got %+v, %v", r, err)
			}
		})
	}
}

type fakeLookup map[string]string

func (f fakeLookup) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if ip, ok := f[host]; ok {
		return []netip.Addr{netip.MustParseAddr(ip)}, nil
	}
	return nil, fmt.Errorf("no such host %s", host)
}

// The tutor gets a tool only while Settings has it on, read on every
// reply.
func TestWebToolsFromSettings(t *testing.T) {
	cases := []struct {
		name              string
		search, fetch     bool
		wantSearch, wantF bool
	}{
		{"both off", false, false, false, false},
		{"search only", true, false, true, false},
		{"fetch only", false, true, false, true},
		{"both", true, true, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			sealed, _ := f.box.Seal("tvly-stored-key-1")
			f.repo.settings.WebSearchKeyEnc = sealed
			f.repo.settings.WebSearchEnabled, f.repo.settings.WebFetchEnabled = c.search, c.fetch
			w, err := f.svc.WebTools(context.Background())
			if err != nil || (w.Search != nil) != c.wantSearch || (w.Fetch != nil) != c.wantF {
				t.Fatalf("got %+v, %v", w, err)
			}
			if w.Search != nil && w.Search.Key != "tvly-stored-key-1" {
				t.Fatalf("key %q", w.Search.Key)
			}
			if w.Fetch != nil && (w.Fetch.MaxBytes != 2<<20 || w.Fetch.Timeout.Seconds() != 15) {
				t.Fatalf("fetch %+v", w.Fetch)
			}
		})
	}
}
