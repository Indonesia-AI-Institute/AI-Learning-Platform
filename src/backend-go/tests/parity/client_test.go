//go:build parity

package parity

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

type user struct{ id, token, email string }

// req describes one call. body is marshalled to JSON; raw is sent as is.
type req struct {
	as     *user
	cookie bool
	body   any
	raw    *string
	ctype  string
	hdr    map[string]string
}

// result is what is compared between the two backends, after
// normalization.
type result struct {
	Name    string            `json:"name"`
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    any               `json:"body"`
}

type run struct {
	t       *testing.T
	backend string // "py" or "go"
	base    string
	tag     string
	http    *http.Client
	results []result
	// data is the raw decoded body of the last call.
	data any
	// uuids numbers ids in order of first appearance.
	uuids map[string]string
	// student is the scenario's student, for the cross-backend checks.
	student *user
	// approve, on the Go run, has an admin approve a pending account.
	approve func(id string)
}

func newRun(t *testing.T, backend, base, tag string) *run {
	return &run{t: t, backend: backend, base: base, tag: tag, uuids: map[string]string{},
		http: &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}}
}

var comparedHeaders = []string{"Content-Type", "Location", "Set-Cookie", "Access-Control-Allow-Origin",
	"Access-Control-Allow-Credentials", "Access-Control-Allow-Methods", "Access-Control-Allow-Headers",
	"Access-Control-Max-Age", "Vary"}

func (r *run) call(name, method, path string, q req) int {
	r.t.Helper()
	var body io.Reader
	switch {
	case q.raw != nil:
		body = strings.NewReader(*q.raw)
	case q.body != nil:
		b, _ := json.Marshal(q.body)
		body = bytes.NewReader(b)
	}
	hreq, err := http.NewRequest(method, r.base+path, body)
	if err != nil {
		r.t.Fatal(err)
	}
	if q.body != nil || q.ctype != "" {
		ct := q.ctype
		if ct == "" {
			ct = "application/json"
		}
		hreq.Header.Set("Content-Type", ct)
	}
	if q.as != nil {
		if q.cookie {
			hreq.Header.Set("Cookie", "access_token="+q.as.token)
		} else {
			hreq.Header.Set("Authorization", "Bearer "+q.as.token)
		}
	}
	for k, v := range q.hdr {
		hreq.Header.Set(k, v)
	}
	resp, err := r.http.Do(hreq)
	if err != nil {
		r.t.Fatalf("%s: %v", name, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	res := result{Name: name, Status: resp.StatusCode, Headers: map[string]string{}}
	for _, h := range comparedHeaders {
		if vs := resp.Header.Values(h); len(vs) > 0 {
			v := strings.Join(vs, " | ")
			switch h {
			case "Set-Cookie":
				v = normCookie(v)
			case "Location":
				v = strings.Replace(v, r.base, "<base>", 1)
			}
			res.Headers[h] = r.normString(v)
		}
	}
	r.data = nil
	if len(raw) > 0 && strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(raw, &r.data); err != nil {
			r.t.Fatalf("%s: invalid JSON %q", name, raw)
		}
		// Numbers are compared as written ("1.0" is not "1").
		var numbered any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		dec.Decode(&numbered)
		res.Body = r.norm(numbered, "")
	} else {
		res.Body = r.normString(string(raw))
	}
	r.results = append(r.results, res)
	return resp.StatusCode
}

// get reads a field of the last JSON body.
func (r *run) get(path ...any) string {
	var v any = r.data
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[k]
		case int:
			l, _ := v.([]any)
			if k >= len(l) {
				r.t.Fatalf("no element %d in %v", k, r.data)
			}
			v = l[k]
		}
	}
	s, _ := v.(string)
	return s
}

var (
	uuidRe = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	jwtRe  = regexp.MustCompile(`eyJ[\w-]+\.[\w-]+\.[\w-]+`)
	tsRe   = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)?`)
)

// volatile fields depend on timing, not on the backend.
var volatile = map[string]bool{"total_duration_seconds": true, "session_duration_seconds": true}

func (r *run) normString(s string) string {
	s = strings.ReplaceAll(s, r.tag, "<tag>")
	s = jwtRe.ReplaceAllString(s, "<jwt>")
	s = uuidRe.ReplaceAllStringFunc(s, func(u string) string {
		if n, ok := r.uuids[u]; ok {
			return n
		}
		n := "<id" + itoa(len(r.uuids)+1) + ">"
		r.uuids[u] = n
		return n
	})
	return tsRe.ReplaceAllStringFunc(s, func(ts string) string {
		// The fraction is left out when microseconds are 0, which is
		// chance, so only the zone suffix is kept.
		switch {
		case strings.HasSuffix(ts, "Z"):
			return "<ts Z>"
		case strings.HasSuffix(ts, "+00:00"):
			return "<ts +00:00>"
		case len(ts) == 19 || strings.Contains(ts[19:], "."):
			return "<ts naive>"
		}
		return "<ts " + ts[len(ts)-6:] + ">"
	})
}

func (r *run) norm(v any, key string) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys) // ids are numbered in a stable order
		for _, k := range keys {
			out[k] = r.norm(x[k], k)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = r.norm(x[i], key)
		}
		return out
	case string:
		return r.normString(x)
	case json.Number:
		if volatile[key] {
			return "<n>"
		}
		return x.String()
	}
	return v
}

// normCookie sorts a Set-Cookie header's attributes and lowercases their
// names, which differ only in order and case between Starlette and Go.
func normCookie(v string) string {
	var out []string
	for _, c := range strings.Split(v, " | ") {
		parts := strings.Split(c, "; ")
		attrs := parts[1:]
		for i, a := range attrs {
			k, val, ok := strings.Cut(a, "=")
			k = strings.ToLower(k)
			switch k {
			case "samesite":
				val = strings.ToLower(val)
			case "expires":
				val = "<date>"
			}
			if ok {
				attrs[i] = k + "=" + val
			} else {
				attrs[i] = k
			}
		}
		sort.Strings(attrs)
		out = append(out, strings.Replace(parts[0], `=""`, "=", 1)+"; "+strings.Join(attrs, "; "))
	}
	return strings.Join(out, " | ")
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
