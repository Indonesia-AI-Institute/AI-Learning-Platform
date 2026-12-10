package middleware

import (
	"fmt"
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
	const good, evil = "http://localhost:3000", "https://evil.example"
	cases := []struct {
		name, method, target, origin, reqMethod string
		code                                    int
		body                                    string
		headers                                 map[string]string // "" means absent
	}{
		{"allowed preflight", http.MethodOptions, "/anything", good, "PUT", 200, "OK", map[string]string{
			"Access-Control-Allow-Origin": good, "Access-Control-Allow-Methods": corsMethods,
			"Access-Control-Allow-Headers": "content-type,x-custom", "Access-Control-Allow-Credentials": "true",
			"Access-Control-Max-Age": "600", "Vary": "Origin",
		}},
		{"disallowed origin preflight", http.MethodOptions, "/anything", evil, "PUT", 400, "Disallowed CORS origin",
			map[string]string{"Access-Control-Allow-Origin": ""}},
		{"disallowed origin and method", http.MethodOptions, "/anything", evil, "TRACE", 400, "Disallowed CORS origin, method", nil},
		{"simple request", http.MethodGet, "/api/v1/courses/", good, "", 200, "handler", map[string]string{
			"Access-Control-Allow-Origin": good, "Access-Control-Allow-Credentials": "true",
		}},
		{"simple request, other origin", http.MethodGet, "/api/v1/courses/", evil, "", 200, "handler", map[string]string{
			"Access-Control-Allow-Origin": "", "Access-Control-Allow-Credentials": "true",
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(c.method, c.target, nil)
			req.Header.Set("Origin", c.origin)
			if c.reqMethod != "" {
				req.Header.Set("Access-Control-Request-Method", c.reqMethod)
				req.Header.Set("Access-Control-Request-Headers", "content-type,x-custom")
			}
			rec := serve(t, allowed, req)
			if rec.Code != c.code || rec.Body.String() != c.body {
				t.Fatalf("got %d %q, want %d %q", rec.Code, rec.Body.String(), c.code, c.body)
			}
			for k, want := range c.headers {
				if got := rec.Header().Get(k); got != want {
					t.Errorf("%s = %q, want %q", k, got, want)
				}
			}
		})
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
		t.Run(c.method+" "+c.target, func(t *testing.T) {
			rec := serve(t, nil, httptest.NewRequest(c.method, c.target, nil))
			if rec.Code != c.code || rec.Header().Get("Location") != c.location {
				t.Fatalf("got %d %q, want %d %q", rec.Code, rec.Header().Get("Location"), c.code, c.location)
			}
		})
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
		t.Run(fmt.Sprintf("level %d, %s", c.level, c.role), func(t *testing.T) {
			if got := roleError(c.level, c.role); got != c.want {
				t.Fatalf("roleError = %q, want %q", got, c.want)
			}
		})
	}
}

func TestTokenSources(t *testing.T) {
	cases := []struct {
		name, header, cookie string
		want, wantBearer     string
	}{
		{"bearer header, any case", "bearer abc", "", "abc", "abc"},
		{"cookie wins over the header", "bearer abc", "cookie", "cookie", "abc"},
		{"basic auth is not a bearer token", "Basic abc", "", "", ""},
		{"scheme only", "Bearer", "", "", ""},
		{"scheme and space", "Bearer ", "", "", ""},
		{"no scheme", "abc", "", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.Header.Set("Authorization", c.header)
			if c.cookie != "" {
				r.AddCookie(&http.Cookie{Name: CookieName, Value: c.cookie})
			}
			if got := TokenFromRequest(r); got != c.want {
				t.Errorf("TokenFromRequest = %q, want %q", got, c.want)
			}
			if got := BearerToken(r); got != c.wantBearer {
				t.Errorf("BearerToken = %q, want %q", got, c.wantBearer)
			}
		})
	}
}
