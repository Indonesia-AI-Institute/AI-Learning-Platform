package web

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// robotsRules are the Allow and Disallow lines of the group for our user
// agent, or of "*" when none names it.
type robotsRules struct{ allow, disallow []string }

// allowed reports whether robots.txt lets UserAgent fetch u. A robots.txt
// that is missing or cannot be read allows everything; one the guard
// refuses (a redirect to a private address) refuses the fetch.
func (r *Robots) allowed(ctx context.Context, hc *http.Client, u *url.URL, max int64) (bool, error) {
	key := u.Scheme + "://" + u.Host
	r.mu.Lock()
	rules, ok := r.rules[key]
	r.mu.Unlock()
	if !ok {
		var err error
		rules, err = loadRobots(ctx, hc, key, max)
		if err != nil {
			return false, err
		}
		r.mu.Lock()
		r.rules[key] = rules
		r.mu.Unlock()
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	return rules.permits(path), nil
}

func loadRobots(ctx context.Context, hc *http.Client, origin string, max int64) (*robotsRules, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/robots.txt", nil)
	if err != nil {
		return &robotsRules{}, nil
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := hc.Do(req)
	if err != nil {
		if b, ok := IsBlocked(err); ok {
			return nil, b
		}
		return &robotsRules{}, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &robotsRules{}, nil
	}
	return parseRobots(io.LimitReader(resp.Body, max)), nil
}

// parseRobots keeps the group that names UserAgent, else the "*" group.
func parseRobots(r io.Reader) *robotsRules {
	var mine, star robotsRules
	foundMine := false
	var agents []string
	inRules := false
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		switch k {
		case "user-agent":
			if inRules {
				agents, inRules = nil, false
			}
			agents = append(agents, strings.ToLower(v))
		case "allow", "disallow":
			inRules = true
			for _, a := range agents {
				var into *robotsRules
				switch {
				case a == strings.ToLower(UserAgent):
					into, foundMine = &mine, true
				case a == "*":
					into = &star
				default:
					continue
				}
				if v == "" {
					continue // "Disallow:" with nothing allows all
				}
				if k == "allow" {
					into.allow = append(into.allow, v)
				} else {
					into.disallow = append(into.disallow, v)
				}
			}
		}
	}
	if foundMine {
		return &mine
	}
	return &star
}

// permits applies the longest matching rule; Allow wins a tie.
func (r *robotsRules) permits(path string) bool {
	best, allow := -1, true
	for _, p := range r.disallow {
		if n := robotsMatch(p, path); n > best {
			best, allow = n, false
		}
	}
	for _, p := range r.allow {
		if n := robotsMatch(p, path); n >= best && n >= 0 {
			best, allow = n, true
		}
	}
	return allow
}

// robotsMatch returns the pattern's length when it matches path ("*" any
// run, "$" the end), else -1.
func robotsMatch(pattern, path string) int {
	anchored := strings.HasSuffix(pattern, "$")
	pat := strings.TrimSuffix(pattern, "$")
	parts := strings.Split(pat, "*")
	pos := 0
	for i, part := range parts {
		if i == 0 {
			if !strings.HasPrefix(path, part) {
				return -1
			}
			pos = len(part)
			continue
		}
		j := strings.Index(path[pos:], part)
		if j < 0 {
			return -1
		}
		pos += j + len(part)
	}
	if anchored && pos != len(path) {
		if len(parts) > 1 && strings.HasSuffix(path, parts[len(parts)-1]) {
			return len(pattern)
		}
		return -1
	}
	return len(pattern)
}
