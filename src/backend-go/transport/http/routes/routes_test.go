package routes

import (
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/handler"
	mw "github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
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

// testRouter is every handler routes.json names, with nil services: the
// route table is registered and matched here, never served, so the
// services are never touched.
func testRouter() *Router {
	return &Router{
		Health:     handler.NewHealthHandler(nil),
		Auth:       handler.NewAuthHandler(nil, &utils.Config{}),
		Class:      handler.NewClassHandler(nil),
		Enrollment: handler.NewEnrollmentHandler(nil, nil),
		Task:       handler.NewTaskHandler(nil),
		Chat:       handler.NewChatHandler(nil, nil),
		Analytics:  handler.NewAnalyticsHandler(nil, nil),
		Setup:      handler.NewSetupHandler(nil),
		Admin:      handler.NewAdminHandler(nil),
		Agent:      handler.NewAgentHandler(nil),
		Catalog:    handler.NewCatalogHandler(nil, nil),
		TaskImage:  handler.NewTaskImageHandler(nil),
		Literacy:   handler.NewLiteracyHandler(nil, nil),
	}
}

// matched registers the real route table and reports which route the
// router picked for a GET, and what it bound :user_id to.
func matched(t *testing.T, target string) (path, userID string) {
	t.Helper()
	return matchedMethod(t, http.MethodGet, target)
}

// matchedMethod is matched for any method. Middleware added with Use runs
// after the router has matched, so c.Path() is the registered path;
// short-circuiting there keeps authentication (and the nil services
// behind it) out of the way, and the body middleware with it, so a POST
// needs no body.
func matchedMethod(t *testing.T, method, target string) (path, userID string) {
	t.Helper()
	e := echo.New()
	e.Use(func(echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			path, userID = c.Path(), c.Param("user_id")
			return c.NoContent(http.StatusOK)
		}
	})
	if _, err := SetupRoutes(e, testRouter(), mw.NewAuth(nil)); err != nil {
		t.Fatalf("setup routes: %v", err)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s: router answered %d before matching a route", method, target, rec.Code)
	}
	return path, userID
}

// /admin/users/summary and /admin/users/:user_id overlap. Which one wins
// is the router's business, not ours, so assert it rather than trusting
// that the static path happens to be registered first: a user detail
// request for the id "summary" would quietly serve the wrong body, and a
// summary served by the detail handler would 422.
func TestSummaryIsNotShadowedByUserDetail(t *testing.T) {
	const prefix = "/api/v1/admin/users/"
	if path, id := matched(t, prefix+"summary"); path != prefix+"summary" || id != "" {
		t.Errorf("GET %ssummary matched %q with user_id=%q", prefix, path, id)
	}
	// And the detail route is still reachable for a real id.
	want := prefix + ":user_id"
	id := "1f5b2a0c-8f7d-4c1e-9a3b-2d6e7c8a9b01"
	if path, got := matched(t, prefix+id); path != want || got != id {
		t.Errorf("GET %s%s matched %q with user_id=%q, want %q", prefix, id, path, got, want)
	}
}

// The import routes sit under the same /admin/users/ prefix as the user
// detail route. Echo prefers a static segment over a parameterised one
// whichever was registered first, but that is the router's business and
// not ours, so it is asserted here: an import posted to a router that
// matched /admin/users/:user_id would 422 on "import" as a uuid, and the
// two-step wizard would break on its first call.
func TestImportIsNotShadowedByUserDetail(t *testing.T) {
	const prefix = "/api/v1/admin/users/"
	for _, target := range []string{prefix + "import", prefix + "import/validate"} {
		if path, id := matchedMethod(t, http.MethodPost, target); path != target || id != "" {
			t.Errorf("POST %s matched %q with user_id=%q", target, path, id)
		}
	}
}

// The catalog routes nest parameters (a class's chat is
// /chats/:student_id/:task_id) and /enrollments/join sits beside
// /enrollments/:enrollment_id. Each request must reach its own route.
func TestCatalogRoutesMatchThemselves(t *testing.T) {
	const id = "1f5b2a0c-8f7d-4c1e-9a3b-2d6e7c8a9b01"
	cases := []struct{ method, target, want string }{
		{http.MethodPost, "/api/v1/enrollments/join", "/api/v1/enrollments/join"},
		{http.MethodGet, "/api/v1/admin/classes/" + id + "/tasks", "/api/v1/admin/classes/:class_id/tasks"},
		{http.MethodPost, "/api/v1/admin/classes/" + id + "/materials", "/api/v1/admin/classes/:class_id/materials"},
		{http.MethodPost, "/api/v1/tasks/class/" + id, "/api/v1/tasks/class/:class_id"},
		{http.MethodGet, "/api/v1/tasks/class/" + id, "/api/v1/tasks/class/:class_id"},
		{http.MethodGet, "/api/v1/admin/materials/" + id + "/download", "/api/v1/admin/materials/:material_id/download"},
		{http.MethodGet, "/api/v1/admin/classes/" + id + "/chats/" + id + "/" + id,
			"/api/v1/admin/classes/:class_id/chats/:student_id/:task_id"},
		{http.MethodDelete, "/api/v1/admin/classes/" + id + "/students/" + id,
			"/api/v1/admin/classes/:class_id/students/:student_id"},
	}
	for _, c := range cases {
		if path, _ := matchedMethod(t, c.method, c.target); path != c.want {
			t.Errorf("%s %s matched %q, want %q", c.method, c.target, path, c.want)
		}
	}
}

// PRD C-4 and S-2, decision D-007: a student joins a class only with its
// invitation code. No route may enroll by class ID, which would let anyone
// who learns a class's UUID skip the code.
func TestJoiningNeedsAnInvitationCode(t *testing.T) {
	rf, err := loadRoutes()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rf.Routes {
		if r.Method == http.MethodPost && strings.HasPrefix(r.Path, "/enrollments") && r.Path != "/enrollments/join" {
			t.Errorf("POST %s enrolls without a code", r.Path)
		}
	}
}
