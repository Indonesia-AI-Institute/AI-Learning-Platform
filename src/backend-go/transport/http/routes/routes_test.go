package routes

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/handler"
	mw "github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// routeKeys is every "METHOD /path" in routes.json, in file order.
func routeKeys(t *testing.T) []string {
	t.Helper()
	rf, err := loadRoutes()
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]string, len(rf.Routes))
	for i, r := range rf.Routes {
		keys[i] = r.Method + " " + r.Path
	}
	return keys
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Every access rule and flag must name a real route, once: a typo would
// silently fall back to the default.
func TestAccessTableNamesRealRoutes(t *testing.T) {
	keys := routeKeys(t)
	known := map[string]int{}
	for _, k := range keys {
		known[k]++
	}
	cases := []struct {
		name string
		keys []string
	}{
		{"access rules", sortedKeys(access)},
		{"body flags", sortedKeys(withBody)},
		{"password-change routes", sortedKeys(passwordChange)},
		{"literacy-test routes", sortedKeys(literacyTest)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, k := range c.keys {
				if known[k] == 0 {
					t.Errorf("%q names no route", k)
				}
			}
		})
	}
	t.Run("no duplicate routes", func(t *testing.T) {
		for k, n := range known {
			if n > 1 {
				t.Errorf("%s registered %d times", k, n)
			}
		}
	})
}

// The only routes reachable without a token are health checks, the three
// auth endpoints that create or end one, and first-run setup (guarded by
// its setup code, and closed once an admin exists).
func TestPublicRoutes(t *testing.T) {
	cases := []struct {
		route      string
		wantPublic bool
	}{
		{"GET /health", true},
		{"GET /health/live", true},
		{"GET /health/ready", true},
		{"GET /setup/status", true},
		{"POST /auth/login", true},
		{"POST /auth/logout", true},
		{"POST /auth/register", true},
		{"POST /setup/admin", true},
		{"POST /setup/verify", true},
		{"GET /auth/me", false},
		{"GET /classes/school", false},
		{"POST /classes/:class_id/copy", false},
		{"POST /enrollments/join", false},
	}
	wantPublic := 0
	for _, c := range cases {
		if c.wantPublic {
			wantPublic++
		}
		t.Run(c.route, func(t *testing.T) {
			if got := access[c.route] == mw.Public; got != c.wantPublic {
				t.Fatalf("public = %v, want %v", got, c.wantPublic)
			}
		})
	}
	t.Run("no other public route", func(t *testing.T) {
		var public []string
		for k, level := range access {
			if level == mw.Public {
				public = append(public, k)
			}
		}
		if len(public) != wantPublic {
			t.Fatalf("public routes: %v", public)
		}
	})
}

// Account management is admin-only: every /admin route says so explicitly,
// and nothing outside /admin is admin-only.
func TestAdminRoutesRequireAdmin(t *testing.T) {
	keys := routeKeys(t)
	admins := 0
	for _, k := range keys {
		path := k[strings.Index(k, " ")+1:]
		wantAdmin := strings.HasPrefix(path, "/admin/")
		if wantAdmin {
			admins++
		}
		t.Run(k, func(t *testing.T) {
			if got := access[k] == mw.Admin; got != wantAdmin {
				t.Fatalf("admin-only = %v, want %v", got, wantAdmin)
			}
		})
	}
	if admins == 0 {
		t.Fatal("no /admin routes found")
	}
}

// A user who must change their password can only see who they are and
// change it.
func TestPasswordChangeRoutes(t *testing.T) {
	cases := []struct {
		route string
		want  bool
	}{
		{"GET /auth/me", true},
		{"POST /auth/change-password", true},
		{"GET /classes/school", false},
		{"GET /teacher/dashboard", false},
	}
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			if passwordChange[c.route] != c.want {
				t.Fatalf("allowed = %v, want %v", passwordChange[c.route], c.want)
			}
		})
	}
	t.Run("no other route", func(t *testing.T) {
		if got := sortedKeys(passwordChange); strings.Join(got, ",") != "GET /auth/me,POST /auth/change-password" {
			t.Fatalf("password-change routes: %v", got)
		}
	})
}

// A student held at the literacy test can only see who they are, set their
// password and take the test (PRD p.21–22, G-2): no classes, joining,
// tasks, chats or Dashboard.
func TestLiteracyTestRoutes(t *testing.T) {
	cases := []struct {
		route string
		want  bool
	}{
		{"GET /auth/me", true},
		{"POST /auth/change-password", true},
		{"GET /literacy/test", true},
		{"POST /literacy/test/start", true},
		{"PUT /literacy/test/answers/:position", true},
		{"POST /literacy/test/submit", true},
		{"GET /literacy-images/:image_id", true},
		{"GET /student/dashboard", false},
		{"GET /enrollments/me", false},
		{"POST /enrollments/join", false},
		{"GET /classes/:class_id", false},
		{"POST /chat/sessions/task/:task_id", false},
		{"GET /tasks/:task_id", false},
	}
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			if literacyTest[c.route] != c.want {
				t.Fatalf("allowed = %v, want %v", literacyTest[c.route], c.want)
			}
		})
	}
	t.Run("no other route", func(t *testing.T) {
		if got := len(literacyTest); got != 7 {
			t.Fatalf("literacy-test routes: %v", sortedKeys(literacyTest))
		}
	})
	t.Run("the test routes are for students", func(t *testing.T) {
		for k := range literacyTest {
			if strings.HasPrefix(k[strings.Index(k, " ")+1:], "/literacy/test") && access[k] != mw.Student {
				t.Errorf("%s is not student-only", k)
			}
		}
	})
}

// testRouter is every handler routes.json names, with nil services: the
// route table is registered and matched here, never served, so the
// services are never touched.
func testRouter() *Router {
	return &Router{
		Health:     handler.NewHealthHandler(),
		Auth:       handler.NewAuthHandler(nil, &utils.Config{}),
		Class:      handler.NewClassHandler(nil),
		Enrollment: handler.NewEnrollmentHandler(nil, nil),
		Task:       handler.NewTaskHandler(nil),
		Chat:       handler.NewChatHandler(nil, nil, nil),
		Analytics:  handler.NewAnalyticsHandler(nil, nil),
		Setup:      handler.NewSetupHandler(nil),
		Admin:      handler.NewAdminHandler(nil, nil),
		Agent:      handler.NewAgentHandler(nil),
		Catalog:    handler.NewCatalogHandler(nil, nil, nil),
		TaskImage:  handler.NewTaskImageHandler(nil),
		Literacy:   handler.NewLiteracyHandler(nil, nil),
		Student:    handler.NewStudentHandler(nil, nil),
		Bank:       handler.NewLiteracyBankHandler(nil),
		AISettings: handler.NewAISettingsHandler(nil),
		ChatReview: handler.NewChatReviewHandler(nil),
	}
}

// matchedMethod registers the real route table and reports which route
// the router picked, and what it bound :user_id to. Middleware added with Use runs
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

// routeMatch is a request and the route (and :user_id) it must reach.
type routeMatch struct {
	method, target, want, wantUserID string
}

func checkMatches(t *testing.T, cases []routeMatch) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.method+" "+c.target, func(t *testing.T) {
			path, id := matchedMethod(t, c.method, c.target)
			if path != c.want || id != c.wantUserID {
				t.Fatalf("matched %q with user_id=%q, want %q with %q", path, id, c.want, c.wantUserID)
			}
		})
	}
}

const anID = "1f5b2a0c-8f7d-4c1e-9a3b-2d6e7c8a9b01"

// /admin/users/summary and /admin/users/:user_id overlap. Which one wins
// is the router's business, not ours, so assert it rather than trusting
// that the static path happens to be registered first: a user detail
// request for the id "summary" would quietly serve the wrong body, and a
// summary served by the detail handler would 422.
func TestSummaryIsNotShadowedByUserDetail(t *testing.T) {
	const prefix = "/api/v1/admin/users/"
	checkMatches(t, []routeMatch{
		{http.MethodGet, prefix + "summary", prefix + "summary", ""},
		// And the detail route is still reachable for a real id.
		{http.MethodGet, prefix + anID, prefix + ":user_id", anID},
	})
}

// The import routes sit under the same /admin/users/ prefix as the user
// detail route. Echo prefers a static segment over a parameterised one
// whichever was registered first, but that is the router's business and
// not ours, so it is asserted here: an import posted to a router that
// matched /admin/users/:user_id would 422 on "import" as a uuid, and the
// two-step wizard would break on its first call.
func TestImportIsNotShadowedByUserDetail(t *testing.T) {
	const prefix = "/api/v1/admin/users/"
	checkMatches(t, []routeMatch{
		{http.MethodPost, prefix + "import", prefix + "import", ""},
		{http.MethodPost, prefix + "import/validate", prefix + "import/validate", ""},
	})
}

// The catalog routes nest parameters (a class's students are
// /students/:student_id) and /enrollments/join sits beside
// /enrollments/:enrollment_id. Each request must reach its own route.
func TestCatalogRoutesMatchThemselves(t *testing.T) {
	const id = anID
	checkMatches(t, []routeMatch{
		{http.MethodPost, "/api/v1/enrollments/join", "/api/v1/enrollments/join", ""},
		{http.MethodGet, "/api/v1/admin/classes/" + id + "/tasks", "/api/v1/admin/classes/:class_id/tasks", ""},
		{http.MethodPost, "/api/v1/admin/classes/" + id + "/materials", "/api/v1/admin/classes/:class_id/materials", ""},
		{http.MethodPost, "/api/v1/tasks/class/" + id, "/api/v1/tasks/class/:class_id", ""},
		{http.MethodGet, "/api/v1/tasks/class/" + id, "/api/v1/tasks/class/:class_id", ""},
		{http.MethodGet, "/api/v1/admin/materials/" + id + "/download", "/api/v1/admin/materials/:material_id/download", ""},
		{http.MethodDelete, "/api/v1/classes/" + id + "/students/" + id,
			"/api/v1/classes/:class_id/students/:student_id", ""},
		{http.MethodGet, "/api/v1/classes/" + id + "/card", "/api/v1/classes/:class_id/card", ""},
		{http.MethodGet, "/api/v1/classes/" + id + "/chats", "/api/v1/classes/:class_id/chats", ""},
		{http.MethodGet, "/api/v1/materials/" + id + "/download", "/api/v1/materials/:material_id/download", ""},
		{http.MethodGet, "/api/v1/chats/" + id + "/review", "/api/v1/chats/:chat_id/review", ""},
		{http.MethodDelete, "/api/v1/admin/classes/" + id + "/students/" + id,
			"/api/v1/admin/classes/:class_id/students/:student_id", ""},
		// The teacher Classes page (D-018) beside GET /classes/:class_id.
		{http.MethodGet, "/api/v1/classes/school", "/api/v1/classes/school", ""},
		{http.MethodGet, "/api/v1/classes/" + id, "/api/v1/classes/:class_id", ""},
		{http.MethodPost, "/api/v1/classes/" + id + "/copy", "/api/v1/classes/:class_id/copy", ""},
		{http.MethodPost, "/api/v1/classes/" + id + "/invite-code", "/api/v1/classes/:class_id/invite-code", ""},
	})
}

// PRD C-4 and S-2, decision D-007: a student joins a class only with its
// invitation code. No route may enroll by class ID, which would let anyone
// who learns a class's UUID skip the code.
func TestJoiningNeedsAnInvitationCode(t *testing.T) {
	for _, k := range routeKeys(t) {
		method, path, _ := strings.Cut(k, " ")
		if method != http.MethodPost || !strings.HasPrefix(path, "/enrollments") {
			continue
		}
		t.Run(k, func(t *testing.T) {
			if path != "/enrollments/join" {
				t.Fatalf("POST %s enrolls without a code", path)
			}
		})
	}
}

// A handler that reads middleware.Body gets utils.Missing unless its route
// is in withBody: the approve route's optional role (PRD R-7) was silently
// dropped that way, and only the E2E run caught it. Every route whose
// handler method reads the body directly must be flagged.
func TestBodyReadersAreFlagged(t *testing.T) {
	// Handler type name -> Router field, e.g. "AdminHandler" -> "Admin".
	field := map[string]string{}
	rt := reflect.TypeOf(Router{})
	for i := 0; i < rt.NumField(); i++ {
		field[rt.Field(i).Type.Elem().Name()] = rt.Field(i).Name
	}
	files, err := filepath.Glob("../handler/*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("handler sources: %v", err)
	}
	readers := map[string]bool{} // "Admin.Approve"
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Body == nil {
				continue
			}
			star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			recv, ok := star.X.(*ast.Ident)
			if !ok || field[recv.Name] == "" {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Body" {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == "middleware" {
						readers[field[recv.Name]+"."+fn.Name.Name] = true
					}
				}
				return true
			})
		}
	}
	rf, err := loadRoutes()
	if err != nil {
		t.Fatal(err)
	}
	var cases []routeDef
	for _, r := range rf.Routes {
		if readers[r.Handler] {
			cases = append(cases, r)
		}
	}
	if len(cases) < 20 {
		t.Fatalf("found only %d body-reading routes; the scan is broken", len(cases))
	}
	for _, r := range cases {
		key := r.Method + " " + r.Path
		t.Run(key, func(t *testing.T) {
			if !withBody[key] {
				t.Errorf("%s (%s) reads the body but is not in withBody", key, r.Handler)
			}
		})
	}
}

// PRD p.6, D-024 Q-4: one chat per student per task. The retired session
// routes (list per task, end, resume, auto-end, delete) are gone, and
// Complete task is there, for students.
func TestOneChatPerTaskRoutes(t *testing.T) {
	keys := map[string]bool{}
	for _, k := range routeKeys(t) {
		keys[k] = true
	}
	cases := []struct {
		route string
		want  bool
	}{
		{"POST /chat/sessions/task/:task_id", true},
		{"POST /chat/sessions/:session_id/complete", true},
		{"POST /chat/sessions/:session_id/stream", true},
		// Retry after a failed reply (PRD p.25, D-031 Q-3).
		{"POST /chat/sessions/:session_id/retry", true},
		// The session-less tutor routes are gone (D-031 Q-5).
		{"POST /chat/direct/stream", false},
		{"POST /chat/direct/generate", false},
		{"GET /chat/sessions/task/:task_id", false},
		{"POST /chat/sessions/:session_id/end", false},
		{"POST /chat/sessions/:session_id/resume", false},
		{"POST /chat/sessions/:session_id/auto-end", false},
		{"DELETE /chat/sessions/:session_id", false},
	}
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			if keys[c.route] != c.want {
				t.Fatalf("route present = %v, want %v", keys[c.route], c.want)
			}
			if _, guarded := access[c.route]; guarded != c.want {
				t.Fatalf("access entry present = %v, want %v", guarded, c.want)
			}
		})
	}
}

// PRD T-15, D-025: a teacher's own Private agents live under /agents, for
// teachers (and admins, whom the service sends to /admin/agents); the
// writes that read a body are flagged.
func TestTeacherAgentRoutes(t *testing.T) {
	keys := map[string]bool{}
	for _, k := range routeKeys(t) {
		keys[k] = true
	}
	cases := []struct {
		route string
		body  bool
	}{
		{"GET /agents", false},
		{"GET /agents/web-tools", false},
		{"POST /agents", true},
		{"PUT /agents/:agent_id", true},
		{"DELETE /agents/:agent_id", false},
		{"POST /agents/:agent_id/duplicate", false},
	}
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			if !keys[c.route] {
				t.Fatal("route missing")
			}
			if access[c.route] != mw.Teacher {
				t.Fatalf("access = %v, want Teacher", access[c.route])
			}
			if withBody[c.route] != c.body {
				t.Fatalf("withBody = %v, want %v", withBody[c.route], c.body)
			}
		})
	}
}

// The question bank is the admin's alone (PRD p.6: Admin authors the
// literacy test; A-7, A-8, D-026); its images load for any signed-in user.
func TestLiteracyBankRoutes(t *testing.T) {
	keys := map[string]bool{}
	for _, k := range routeKeys(t) {
		keys[k] = true
	}
	cases := []struct {
		route  string
		access mw.Access
		body   bool
	}{
		{"GET /admin/literacy/questions", mw.Admin, false},
		{"POST /admin/literacy/questions", mw.Admin, true},
		{"GET /admin/literacy/questions/:question_id", mw.Admin, false},
		{"PUT /admin/literacy/questions/:question_id", mw.Admin, true},
		{"DELETE /admin/literacy/questions/:question_id", mw.Admin, false},
		{"POST /admin/literacy/images", mw.Admin, false},
		{"GET /admin/literacy/teachers", mw.Admin, false},
		{"GET /literacy-images/:image_id", mw.Authenticated, false},
	}
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			if !keys[c.route] {
				t.Fatal("route missing")
			}
			if access[c.route] != c.access {
				t.Fatalf("access = %v, want %v", access[c.route], c.access)
			}
			if withBody[c.route] != c.body {
				t.Fatalf("withBody = %v, want %v", withBody[c.route], c.body)
			}
		})
	}
}

// Admin Settings and the provider connections are the admin's alone
// (PRD p.3: platform settings, AI providers; D-027).
func TestAISettingsRoutes(t *testing.T) {
	keys := map[string]bool{}
	for _, k := range routeKeys(t) {
		keys[k] = true
	}
	cases := []struct {
		route string
		body  bool
	}{
		{"GET /admin/settings", false},
		{"PUT /admin/settings", true},
		{"GET /admin/ai-connections", false},
		{"POST /admin/ai-connections", true},
		{"PUT /admin/ai-connections/:connection_id", true},
		{"DELETE /admin/ai-connections/:connection_id", false},
		{"POST /admin/ai-connections/:connection_id/test", false},
		{"POST /admin/settings/web/test-search", true},
		{"POST /admin/settings/web/test-fetch", true},
	}
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			if !keys[c.route] {
				t.Fatal("route missing")
			}
			if access[c.route] != mw.Admin {
				t.Fatalf("access = %v, want admin", access[c.route])
			}
			if withBody[c.route] != c.body {
				t.Fatalf("withBody = %v, want %v", withBody[c.route], c.body)
			}
		})
	}
}

// The Chats tab, review modal and revision (WP-6, PRD T-12..T-14, REV):
// teachers and admins only (students never see ICAP); the service limits
// them to the class owner or an Admin. The retired per-prompt classifier's
// routes are gone (D-003, D-028 Q-2).
func TestICAPRoutes(t *testing.T) {
	keys := map[string]bool{}
	for _, k := range routeKeys(t) {
		keys[k] = true
	}
	cases := []struct {
		route string
		want  bool
		body  bool
	}{
		{"GET /classes/:class_id/chats", true, false},
		{"GET /chats/:chat_id/review", true, false},
		{"PUT /chats/:chat_id/revision", true, true},
		{"GET /analytics/me/classifications", false, false},
		{"GET /analytics/class/:class_id/classifications", false, false},
		{"GET /analytics/task/:task_id/classifications", false, false},
		{"GET /analytics/student/:student_id/classifications", false, false},
	}
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			if keys[c.route] != c.want {
				t.Fatalf("route present = %v, want %v", keys[c.route], c.want)
			}
			if !c.want {
				return
			}
			if access[c.route] != mw.Teacher {
				t.Fatalf("access = %v, want teacher", access[c.route])
			}
			if withBody[c.route] != c.body {
				t.Fatalf("withBody = %v, want %v", withBody[c.route], c.body)
			}
		})
	}
}

// The class detail's owner routes (WP-8, D-030): teachers and admins
// reach them; the handler admits only the owner or an Admin. Listing and
// downloading files is open to any signed-in user, so enrolled students
// reach them too (PRD S-7, WP-9); the service checks who.
func TestClassOwnerRoutes(t *testing.T) {
	keys := map[string]bool{}
	for _, k := range routeKeys(t) {
		keys[k] = true
	}
	for _, c := range []struct {
		route string
		body  bool
		want  mw.Access
	}{
		{"GET /classes/:class_id/card", false, mw.Teacher},
		{"GET /classes/:class_id/students", false, mw.Teacher},
		{"DELETE /classes/:class_id/students/:student_id", false, mw.Teacher},
		{"GET /classes/:class_id/tasks", false, mw.Teacher},
		{"POST /classes/:class_id/tasks", true, mw.Teacher},
		{"GET /classes/:class_id/materials", false, mw.Authenticated},
		{"POST /classes/:class_id/materials", false, mw.Teacher},
		{"GET /materials/:material_id/download", false, mw.Authenticated},
		{"DELETE /materials/:material_id", false, mw.Teacher},
	} {
		t.Run(c.route, func(t *testing.T) {
			if !keys[c.route] {
				t.Fatal("route missing")
			}
			if access[c.route] != c.want {
				t.Fatalf("access = %v, want %v", access[c.route], c.want)
			}
			if withBody[c.route] != c.body {
				t.Fatalf("withBody = %v, want %v", withBody[c.route], c.body)
			}
		})
	}
}
