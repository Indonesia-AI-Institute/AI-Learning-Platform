package routes

import (
	"sort"
	"strings"
	"testing"

	mw "github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
)

// Every access rule and body flag must name a real route: a typo would
// silently fall back to the default.
func TestAccessTableNamesRealRoutes(t *testing.T) {
	rf, err := loadRoutes()
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, r := range rf.Routes {
		key := r.Method + " " + r.Path
		if known[key] {
			t.Errorf("duplicate route %s", key)
		}
		known[key] = true
	}
	for key := range access {
		if !known[key] {
			t.Errorf("access rule for unknown route %q", key)
		}
	}
	for key := range withBody {
		if !known[key] {
			t.Errorf("body flag for unknown route %q", key)
		}
	}
}

// The only routes reachable without a token are health checks, the three
// auth endpoints that create or end one, and first-run setup (guarded by
// its setup code, and closed once an admin exists).
func TestPublicRoutes(t *testing.T) {
	var public []string
	for key, level := range access {
		if level == mw.Public {
			public = append(public, key)
		}
	}
	sort.Strings(public)
	want := []string{"GET /health", "GET /health/live", "GET /health/ready", "GET /setup/status",
		"POST /auth/login", "POST /auth/logout", "POST /auth/register", "POST /setup/admin", "POST /setup/verify"}
	if len(public) != len(want) {
		t.Fatalf("public routes: %v", public)
	}
	for i := range want {
		if public[i] != want[i] {
			t.Fatalf("public routes: %v", public)
		}
	}
}

// Account management is admin-only: every /admin route says so explicitly.
func TestAdminRoutesRequireAdmin(t *testing.T) {
	rf, err := loadRoutes()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range rf.Routes {
		key := r.Method + " " + r.Path
		if strings.HasPrefix(r.Path, "/admin/") {
			n++
			if access[key] != mw.Admin {
				t.Errorf("%s is not admin-only", key)
			}
		} else if access[key] == mw.Admin {
			t.Errorf("%s is admin-only outside /admin", key)
		}
	}
	if n == 0 {
		t.Fatal("no /admin routes found")
	}
}

// A user who must change their password can only see who they are and
// change it.
func TestPasswordChangeRoutes(t *testing.T) {
	var got []string
	for key := range passwordChange {
		got = append(got, key)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != "GET /auth/me,POST /auth/change-password" {
		t.Fatalf("password-change routes: %v", got)
	}
}
