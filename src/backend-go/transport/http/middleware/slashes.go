package middleware

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
)

// PathMatcher tells whether any route serves a path, whatever the method.
type PathMatcher struct{ patterns [][]string }

func NewPathMatcher(paths []string) *PathMatcher {
	m := &PathMatcher{}
	for _, p := range paths {
		m.patterns = append(m.patterns, strings.Split(p, "/"))
	}
	return m
}

func (m *PathMatcher) Match(path string) bool {
	segs := strings.Split(path, "/")
outer:
	for _, p := range m.patterns {
		if len(p) != len(segs) {
			continue
		}
		for i, s := range p {
			if strings.HasPrefix(s, ":") {
				if segs[i] == "" {
					continue outer
				}
			} else if s != segs[i] {
				continue outer
			}
		}
		return true
	}
	return false
}

// SlashRedirect is Starlette's redirect_slashes: a path no route serves,
// which some route would serve with its trailing slash added or removed,
// gets a 307 to that path. It returns "" when there is nothing to redirect.
func (m *PathMatcher) SlashRedirect(r *http.Request) string {
	path := r.URL.Path
	if path == "/" || m.Match(path) {
		return ""
	}
	alt := path + "/"
	if strings.HasSuffix(path, "/") {
		alt = strings.TrimSuffix(path, "/")
	}
	if !m.Match(alt) {
		return ""
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	u := *r.URL
	u.Scheme, u.Host, u.Path, u.RawPath = scheme, r.Host, alt, ""
	return u.String()
}

// Routing runs before Echo's router. It applies the trailing-slash
// redirect, and answers a non-preflight OPTIONS on a known path with 405,
// as Starlette does, where Echo would answer 204.
func Routing(m *PathMatcher) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			r := c.Request()
			if loc := m.SlashRedirect(r); loc != "" {
				return c.Redirect(http.StatusTemporaryRedirect, loc)
			}
			if r.Method == http.MethodOptions && m.Match(r.URL.Path) {
				return echo.ErrMethodNotAllowed
			}
			return next(c)
		}
	}
}
