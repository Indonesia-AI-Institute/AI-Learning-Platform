package routes

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/handler"
	mw "github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	// [IMPORTS]
)

// routesJSON is the route table. `hexa-go add ...` appends entries to it.
//
//go:embed routes.json
var routesJSON []byte

// Router holds the handlers that routes.json names.
type Router struct {
	Health     *handler.HealthHandler
	Auth       *handler.AuthHandler
	Course     *handler.CourseHandler
	Class      *handler.ClassHandler
	Enrollment *handler.EnrollmentHandler
	Task       *handler.TaskHandler
	Chat       *handler.ChatHandler
	Analytics  *handler.AnalyticsHandler
	Setup      *handler.SetupHandler
	Admin      *handler.AdminHandler
	Agent      *handler.AgentHandler
	// [HANDLER-FIELDS-EXPORTED]
}

// access lists every route that is not simply "any signed-in user", which
// is the default: a route added to routes.json without an entry here is
// authenticated, never accidentally public. It lives here rather than in
// routes.json because `hexa-go add` rewrites that file.
var access = map[string]mw.Access{
	"GET /health":         mw.Public,
	"GET /health/ready":   mw.Public,
	"GET /health/live":    mw.Public,
	"POST /auth/register": mw.Public,
	"POST /auth/login":    mw.Public,
	"POST /auth/logout":   mw.Public,

	// First-run setup: the setup code in the body is the credential.
	"GET /setup/status":  mw.Public,
	"POST /setup/verify": mw.Public,
	"POST /setup/admin":  mw.Public,

	"GET /admin/users":                          mw.Admin,
	"GET /admin/users/summary":                  mw.Admin,
	"GET /admin/users/:user_id":                 mw.Admin,
	"POST /admin/users":                         mw.Admin,
	"POST /admin/users/:user_id/approve":        mw.Admin,
	"POST /admin/users/:user_id/reject":         mw.Admin,
	"POST /admin/users/:user_id/suspend":        mw.Admin,
	"POST /admin/users/:user_id/reactivate":     mw.Admin,
	"POST /admin/users/:user_id/reset-password": mw.Admin,
	"PATCH /admin/users/:user_id/role":          mw.Admin,
	"POST /admin/users/import/validate":         mw.Admin,
	"POST /admin/users/import":                  mw.Admin,
	"GET /admin/agents":                         mw.Admin,
	"POST /admin/agents":                        mw.Admin,
	"PUT /admin/agents/:agent_id":               mw.Admin,
	"DELETE /admin/agents/:agent_id":            mw.Admin,
	"POST /admin/agents/:agent_id/default":      mw.Admin,
	"POST /admin/agents/:agent_id/duplicate":    mw.Admin,
	"GET /agents":                               mw.Teacher,

	"POST /courses/create/":         mw.Teacher,
	"PUT /courses/:course_id":       mw.Teacher,
	"DELETE /courses/:course_id":    mw.Teacher,
	"POST /classes/":                mw.Teacher,
	"PUT /classes/:class_id":        mw.Teacher,
	"DELETE /classes/:class_id":     mw.Teacher,
	"POST /tasks/course/:course_id": mw.Teacher,
	"PUT /tasks/:task_id":           mw.Teacher,
	"DELETE /tasks/:task_id":        mw.Teacher,

	"POST /enrollments/":                 mw.Student,
	"DELETE /enrollments/:enrollment_id": mw.Student,
	"GET /enrollments/me":                mw.Student,
	"GET /enrollments/class/:class_id":   mw.Teacher,

	"POST /chat/sessions/task/:task_id":              mw.StudentGuard,
	"GET /chat/sessions/my":                          mw.StudentGuard,
	"GET /chat/sessions/task/:task_id":               mw.StudentGuard,
	"GET /chat/sessions/:session_id":                 mw.StudentGuard,
	"POST /chat/sessions/:session_id/stream":         mw.StudentGuard,
	"POST /chat/sessions/:session_id/end":            mw.StudentGuard,
	"POST /chat/sessions/:session_id/resume":         mw.StudentGuard,
	"POST /chat/sessions/:session_id/auto-end":       mw.StudentGuard,
	"DELETE /chat/sessions/:session_id":              mw.StudentGuard,
	"GET /chat/sessions/:session_id/history":         mw.StudentGuard,
	"GET /chat/teacher/student/:student_id/sessions": mw.TeacherGuard,
	"GET /chat/teacher/sessions/:session_id/history": mw.TeacherGuard,

	"GET /analytics/class/:class_id":                     mw.TeacherGuard,
	"GET /analytics/class/:class_id/classifications":     mw.TeacherGuard,
	"GET /analytics/course/:course_id/classifications":   mw.TeacherGuard,
	"GET /analytics/task/:task_id":                       mw.TeacherGuard,
	"GET /analytics/task/:task_id/classifications":       mw.TeacherGuard,
	"GET /analytics/student/:student_id/classifications": mw.TeacherGuard,
	"GET /analytics/sessions/:session_id":                mw.TeacherGuard,
}

// passwordChange lists the routes a user who must change their password
// may still use: enough to see who they are and set the new password.
// Logout is public, so it needs no entry.
var passwordChange = map[string]bool{
	"GET /auth/me":               true,
	"POST /auth/change-password": true,
}

// withBody lists the routes that take a JSON body. Their body is decoded
// before authentication, as FastAPI does.
var withBody = map[string]bool{
	"POST /auth/register":                    true,
	"POST /auth/login":                       true,
	"POST /auth/change-password":             true,
	"POST /setup/verify":                     true,
	"POST /setup/admin":                      true,
	"POST /admin/users":                      true,
	"PATCH /admin/users/:user_id/role":       true,
	"POST /admin/users/import/validate":      true,
	"POST /admin/users/import":               true,
	"POST /admin/agents":                     true,
	"PUT /admin/agents/:agent_id":            true,
	"POST /courses/create/":                  true,
	"PUT /courses/:course_id":                true,
	"POST /classes/":                         true,
	"PUT /classes/:class_id":                 true,
	"POST /tasks/course/:course_id":          true,
	"PUT /tasks/:task_id":                    true,
	"POST /enrollments/":                     true,
	"POST /chat/direct/stream":               true,
	"POST /chat/direct/generate":             true,
	"POST /chat/sessions/task/:task_id":      true,
	"POST /chat/sessions/:session_id/stream": true,
}

// routeDef is one entry of routes.json. Handler is "Field.Method": a field of
// Router and an echo handler method on it.
type routeDef struct {
	Method  string `json:"method"`
	Path    string `json:"path"`
	Handler string `json:"handler"`
}

type routeFile struct {
	Prefix string     `json:"prefix"`
	Routes []routeDef `json:"routes"`
}

func loadRoutes() (routeFile, error) {
	var rf routeFile
	if err := json.Unmarshal(routesJSON, &rf); err != nil {
		return rf, fmt.Errorf("routes.json: %w", err)
	}
	return rf, nil
}

// SetupRoutes registers GET / and every route in routes.json under its
// prefix, each behind its access rule. It fails before serving if an entry
// is malformed or names a handler that does not exist, and returns a
// matcher over all registered paths for the trailing-slash redirect.
func SetupRoutes(e *echo.Echo, r *Router, auth *mw.Auth) (*mw.PathMatcher, error) {
	rf, err := loadRoutes()
	if err != nil {
		return nil, err
	}
	paths := []string{"/"}
	e.GET("/", r.Health.Root)

	for _, def := range rf.Routes {
		h, err := resolve(r, def.Handler)
		if err != nil {
			return nil, fmt.Errorf("routes.json %s %s: %w", def.Method, def.Path, err)
		}
		method := strings.ToUpper(def.Method)
		switch method {
		case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			return nil, fmt.Errorf("routes.json %s %s: unsupported method", def.Method, def.Path)
		}
		key := method + " " + def.Path
		chain := []echo.MiddlewareFunc{}
		if withBody[key] {
			chain = append(chain, mw.ParseBody)
		}
		chain = append(chain, auth.Require(access[key], passwordChange[key]))
		full := rf.Prefix + def.Path
		// No HEAD for GET routes: FastAPI's routes answer HEAD with 405.
		e.Add(method, full, h, chain...)
		paths = append(paths, full)
	}
	return mw.NewPathMatcher(paths), nil
}

// resolve finds the handler method named "Field.Method" on the router.
func resolve(r *Router, name string) (echo.HandlerFunc, error) {
	field, method, ok := strings.Cut(name, ".")
	if !ok || field == "" || method == "" {
		return nil, fmt.Errorf("handler %q must look like Field.Method", name)
	}
	f := reflect.ValueOf(r).Elem().FieldByName(field)
	if !f.IsValid() || (f.Kind() == reflect.Ptr && f.IsNil()) {
		return nil, fmt.Errorf("router has no registered handler %q", field)
	}
	m := f.MethodByName(method)
	if !m.IsValid() {
		return nil, fmt.Errorf("%s has no method %q", field, method)
	}
	h, ok := m.Interface().(func(echo.Context) error)
	if !ok {
		return nil, fmt.Errorf("%s.%s is not an echo handler (want func(echo.Context) error)", field, method)
	}
	return h, nil
}
