package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

func serve(t *testing.T, origins []string, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	e := echo.New()
	m := NewPathMatcher([]string{"/", "/api/v1/courses/", "/api/v1/courses/:course_id", "/api/v1/courses/create/"})
	e.Pre(CORS(origins))
	e.Pre(Routing(m))
	ok := func(c echo.Context) error { return c.String(http.StatusOK, "handler") }
	e.GET("/api/v1/courses/", ok)
	e.GET("/api/v1/courses/:course_id", ok)
	e.POST("/api/v1/courses/create/", ok)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestCORSLikeStarlette(t *testing.T) {
	allowed := []string{"http://localhost:3000"}

	pre := httptest.NewRequest(http.MethodOptions, "/anything", nil)
	pre.Header.Set("Origin", "http://localhost:3000")
	pre.Header.Set("Access-Control-Request-Method", "PUT")
	pre.Header.Set("Access-Control-Request-Headers", "content-type,x-custom")
	rec := serve(t, allowed, pre)
	h := rec.Header()
	if rec.Code != 200 || rec.Body.String() != "OK" || h.Get("Access-Control-Allow-Origin") != "http://localhost:3000" ||
		h.Get("Access-Control-Allow-Methods") != corsMethods || h.Get("Access-Control-Allow-Headers") != "content-type,x-custom" ||
		h.Get("Access-Control-Allow-Credentials") != "true" || h.Get("Access-Control-Max-Age") != "600" || h.Get("Vary") != "Origin" {
		t.Errorf("allowed preflight: %d %q %v", rec.Code, rec.Body.String(), h)
	}

	pre.Header.Set("Origin", "https://evil.example")
	rec = serve(t, allowed, pre)
	if rec.Code != 400 || rec.Body.String() != "Disallowed CORS origin" || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("disallowed preflight: %d %q", rec.Code, rec.Body.String())
	}

	pre.Header.Set("Access-Control-Request-Method", "TRACE")
	if rec = serve(t, allowed, pre); rec.Body.String() != "Disallowed CORS origin, method" {
		t.Errorf("bad method: %q", rec.Body.String())
	}

	get := httptest.NewRequest(http.MethodGet, "/api/v1/courses/", nil)
	get.Header.Set("Origin", "http://localhost:3000")
	rec = serve(t, allowed, get)
	if rec.Body.String() != "handler" || rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" ||
		rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Errorf("simple request: %v", rec.Header())
	}
	get.Header.Set("Origin", "https://evil.example")
	rec = serve(t, allowed, get)
	if rec.Header().Get("Access-Control-Allow-Origin") != "" || rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Errorf("simple request, other origin: %v", rec.Header())
	}
}

func TestTrailingSlashRedirect(t *testing.T) {
	cases := []struct {
		method, target, location string
		code                     int
	}{
		{"GET", "/api/v1/courses?skip=1", "http://example.com/api/v1/courses/?skip=1", 307},
		{"POST", "/api/v1/courses/create", "", 405}, // matches /courses/:course_id first
		{"GET", "/api/v1/courses/abc/", "http://example.com/api/v1/courses/abc", 307},
		{"GET", "/api/v1/nothing/", "", 404},
		{"OPTIONS", "/api/v1/courses/", "", 405},
		{"GET", "/", "", 404},
	}
	for _, c := range cases {
		rec := serve(t, nil, httptest.NewRequest(c.method, c.target, nil))
		if rec.Code != c.code || rec.Header().Get("Location") != c.location {
			t.Errorf("%s %s: got %d %q, want %d %q", c.method, c.target, rec.Code, rec.Header().Get("Location"), c.code, c.location)
		}
	}
}

func TestRoleMessages(t *testing.T) {
	cases := []struct {
		level Access
		role  model.UserRole
		want  string
	}{
		{Teacher, model.RoleStudent, "Requires teacher role"},
		{Student, model.RoleTeacher, "Requires student role"},
		{TeacherGuard, model.RoleStudent, "You do not have permission to access this resource."},
		{StudentGuard, model.RoleTeacher, "You do not have permission to access this resource."},
		{Teacher, model.RoleTeacher, ""},
		{StudentGuard, model.RoleStudent, ""},
		{Authenticated, model.RoleStudent, ""},
		// Admins manage every teacher's data, but are not students and only
		// they reach the admin routes.
		{Teacher, model.RoleAdmin, ""},
		{TeacherGuard, model.RoleAdmin, ""},
		{Student, model.RoleAdmin, "Requires student role"},
		{StudentGuard, model.RoleAdmin, "You do not have permission to access this resource."},
		{Admin, model.RoleAdmin, ""},
		{Admin, model.RoleTeacher, "Requires admin role"},
		{Admin, model.RoleStudent, "Requires admin role"},
		{Authenticated, model.RoleAdmin, ""},
	}
	for _, c := range cases {
		if got := roleError(c.level, c.role); got != c.want {
			t.Errorf("roleError(%d, %s) = %q, want %q", c.level, c.role, got, c.want)
		}
	}
}

func TestTokenSources(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Authorization", "bearer abc")
	if TokenFromRequest(r) != "abc" {
		t.Error("bearer token not read")
	}
	r.AddCookie(&http.Cookie{Name: CookieName, Value: "cookie"})
	if TokenFromRequest(r) != "cookie" {
		t.Error("cookie must win over the header")
	}
	for _, h := range []string{"Basic abc", "Bearer", "Bearer ", "abc"} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Authorization", h)
		if BearerToken(r) != "" {
			t.Errorf("%q accepted as a bearer token", h)
		}
	}
}
