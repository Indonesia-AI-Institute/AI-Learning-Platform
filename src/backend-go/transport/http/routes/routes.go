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
	Class      *handler.ClassHandler
	Enrollment *handler.EnrollmentHandler
	Task       *handler.TaskHandler
	Chat       *handler.ChatHandler
	Analytics  *handler.AnalyticsHandler
	Setup      *handler.SetupHandler
	Admin      *handler.AdminHandler
	Agent      *handler.AgentHandler
	Catalog    *handler.CatalogHandler
	TaskImage  *handler.TaskImageHandler
	Literacy   *handler.LiteracyHandler
	Bank       *handler.LiteracyBankHandler
	Student    *handler.StudentHandler
	AISettings *handler.AISettingsHandler
	ChatReview *handler.ChatReviewHandler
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
	"GET /admin/dashboard":                      mw.Admin,
	"GET /admin/users/:user_id":                 mw.Admin,
	"POST /admin/users":                         mw.Admin,
	"POST /admin/users/:user_id/approve":        mw.Admin,
	"POST /admin/users/:user_id/reject":         mw.Admin,
	"POST /admin/users/:user_id/suspend":        mw.Admin,
	"POST /admin/users/:user_id/reactivate":     mw.Admin,
	"POST /admin/users/:user_id/reset-password": mw.Admin,
	"PATCH /admin/users/:user_id":               mw.Admin,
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
	"GET /agents/web-tools":                     mw.Teacher,
	"POST /agents":                              mw.Teacher,
	"PUT /agents/:agent_id":                     mw.Teacher,
	"DELETE /agents/:agent_id":                  mw.Teacher,
	"POST /agents/:agent_id/duplicate":          mw.Teacher,

	"GET /admin/classes/:class_id/tasks":         mw.Admin,
	"POST /admin/classes/:class_id/tasks":        mw.Admin,
	"PUT /admin/tasks/:task_id":                  mw.Admin,
	"DELETE /admin/tasks/:task_id":               mw.Admin,
	"GET /admin/classes/:class_id/materials":     mw.Admin,
	"POST /admin/classes/:class_id/materials":    mw.Admin,
	"GET /admin/materials/:material_id/download": mw.Admin,
	"DELETE /admin/materials/:material_id":       mw.Admin,
	// Task images (D-009): the class's managers upload them (teacher
	// routes admit admins); reading is any signed-in user, and the service
	// answers 404 unless they manage or are enrolled in the class.
	"POST /classes/:class_id/task-images":                  mw.Teacher,
	"GET /admin/classes":                                   mw.Admin,
	"POST /admin/classes":                                  mw.Admin,
	"GET /admin/classes/:class_id":                         mw.Admin,
	"PUT /admin/classes/:class_id":                         mw.Admin,
	"DELETE /admin/classes/:class_id":                      mw.Admin,
	"POST /admin/classes/:class_id/invite-code":            mw.Admin,
	"GET /admin/classes/:class_id/students":                mw.Admin,
	"DELETE /admin/classes/:class_id/students/:student_id": mw.Admin,

	"GET /classes/school":                 mw.Teacher,
	"POST /classes/:class_id/copy":        mw.Teacher,
	"POST /classes/:class_id/invite-code": mw.Teacher,
	"POST /classes/":                      mw.Teacher,
	"PUT /classes/:class_id":              mw.Teacher,
	"DELETE /classes/:class_id":           mw.Teacher,
	"POST /tasks/class/:class_id":         mw.Teacher,
	"PUT /tasks/:task_id":                 mw.Teacher,
	"DELETE /tasks/:task_id":              mw.Teacher,

	"DELETE /enrollments/:enrollment_id": mw.Student,
	"GET /enrollments/me":                mw.Student,
	"POST /enrollments/join":             mw.Student,
	"GET /enrollments/class/:class_id":   mw.Teacher,

	"POST /chat/sessions/task/:task_id":      mw.StudentGuard,
	"GET /chat/sessions/my":                  mw.StudentGuard,
	"GET /chat/sessions/:session_id":         mw.StudentGuard,
	"POST /chat/sessions/:session_id/stream": mw.StudentGuard,
	"POST /chat/sessions/:session_id/retry":  mw.StudentGuard,
	// A student's chat images (D-031 Q-1): the student uploads; the image
	// itself is for any signed-in user the service admits (the chat's
	// student, the class's managers).
	"POST /chat/sessions/:session_id/images":         mw.StudentGuard,
	"POST /chat/sessions/:session_id/complete":       mw.StudentGuard,
	"GET /chat/sessions/:session_id/history":         mw.StudentGuard,
	"GET /chat/teacher/student/:student_id/sessions": mw.TeacherGuard,
	"GET /chat/teacher/sessions/:session_id/history": mw.TeacherGuard,

	// The Chats tab, review modal and revision (WP-6): teachers and admins;
	// the service allows only the class owner or an Admin (REV).
	"GET /classes/:class_id/chats": mw.Teacher,

	// The class detail's owner routes (WP-8): teachers and admins; the
	// handler admits only the class owner or an Admin (D-030). Listing and
	// downloading a class's files is open to any signed-in user: the
	// service admits the class's managers and its enrolled students
	// (PRD S-7, SS-5; WP-9).
	"GET /classes/:class_id/card":                    mw.Teacher,
	"GET /classes/:class_id/students":                mw.Teacher,
	"DELETE /classes/:class_id/students/:student_id": mw.Teacher,
	"GET /classes/:class_id/tasks":                   mw.Teacher,
	"POST /classes/:class_id/tasks":                  mw.Teacher,
	"POST /classes/:class_id/materials":              mw.Teacher,
	"DELETE /materials/:material_id":                 mw.Teacher,
	"GET /chats/:chat_id/review":                     mw.Teacher,
	"PUT /chats/:chat_id/revision":                   mw.Teacher,

	"GET /analytics/class/:class_id":      mw.TeacherGuard,
	"GET /analytics/task/:task_id":        mw.TeacherGuard,
	"GET /analytics/sessions/:session_id": mw.TeacherGuard,

	// Teacher dashboard and literacy results (D-013): teachers and admins.
	// The attempt page and revisions also need a grader, which the
	// service checks (AS-6).
	"GET /teacher/dashboard":                                            mw.Teacher,
	"GET /literacy/results":                                             mw.Teacher,
	"GET /literacy/attempts/:attempt_id":                                mw.Teacher,
	"PUT /literacy/attempts/:attempt_id/answers/:answer_id/revision":    mw.Teacher,
	"DELETE /literacy/attempts/:attempt_id/answers/:answer_id/revision": mw.Teacher,
	"GET /admin/literacy/graders":                                       mw.Admin,
	"PUT /admin/literacy/graders":                                       mw.Admin,
	// The question bank and the Graders tab's teachers (A-7, A-8, D-026).
	"GET /admin/literacy/questions":                 mw.Admin,
	"POST /admin/literacy/questions":                mw.Admin,
	"GET /admin/literacy/questions/:question_id":    mw.Admin,
	"PUT /admin/literacy/questions/:question_id":    mw.Admin,
	"DELETE /admin/literacy/questions/:question_id": mw.Admin,
	"POST /admin/literacy/images":                   mw.Admin,
	"GET /admin/literacy/teachers":                  mw.Admin,

	// Admin Settings: the page's save and the AI provider connections
	// (P-0..P-5, D-027).
	"GET /admin/settings":                            mw.Admin,
	"PUT /admin/settings":                            mw.Admin,
	"GET /admin/ai-connections":                      mw.Admin,
	"POST /admin/ai-connections":                     mw.Admin,
	"PUT /admin/ai-connections/:connection_id":       mw.Admin,
	"DELETE /admin/ai-connections/:connection_id":    mw.Admin,
	"POST /admin/ai-connections/:connection_id/test": mw.Admin,
	// The Web search and fetch tab's Test buttons (P-6, P-7, D-035).
	"POST /admin/settings/web/test-search": mw.Admin,
	"POST /admin/settings/web/test-fetch":  mw.Admin,

	// The student's literacy test and Dashboard (D-019, D-020), and the
	// P-0 setting.
	"GET /literacy/test":                   mw.Student,
	"POST /literacy/test/start":            mw.Student,
	"PUT /literacy/test/answers/:position": mw.Student,
	"POST /literacy/test/submit":           mw.Student,
	"GET /student/dashboard":               mw.Student,
	"GET /admin/settings/literacy":         mw.Admin,
	"PUT /admin/settings/literacy":         mw.Admin,
}

// passwordChange lists the routes a user who must change their password
// may still use: enough to see who they are and set the new password.
// Logout is public, so it needs no entry.
var passwordChange = map[string]bool{
	"GET /auth/me":               true,
	"POST /auth/change-password": true,
}

// literacyTest lists the routes a student held at the literacy test may
// still use (PRD p.21–22, G-2): who they are, their password, and the test
// itself. Logout is public, so it needs no entry.
var literacyTest = map[string]bool{
	"GET /auth/me":                         true,
	"POST /auth/change-password":           true,
	"GET /literacy/test":                   true,
	"POST /literacy/test/start":            true,
	"PUT /literacy/test/answers/:position": true,
	"POST /literacy/test/submit":           true,
	// A question's images show in the test (D-026 Q-4).
	"GET /literacy-images/:image_id": true,
}

// withBody lists the routes that take a JSON body. Their body is decoded
// before authentication, as FastAPI does.
var withBody = map[string]bool{
	"POST /auth/register":                                            true,
	"POST /auth/login":                                               true,
	"POST /auth/change-password":                                     true,
	"POST /setup/verify":                                             true,
	"POST /setup/admin":                                              true,
	"POST /admin/users":                                              true,
	"POST /admin/users/:user_id/approve":                             true,
	"PATCH /admin/users/:user_id":                                    true,
	"PATCH /admin/users/:user_id/role":                               true,
	"POST /admin/users/import/validate":                              true,
	"POST /admin/users/import":                                       true,
	"POST /admin/agents":                                             true,
	"PUT /admin/agents/:agent_id":                                    true,
	"POST /agents":                                                   true,
	"PUT /agents/:agent_id":                                          true,
	"POST /admin/literacy/questions":                                 true,
	"PUT /admin/literacy/questions/:question_id":                     true,
	"PUT /admin/settings":                                            true,
	"PUT /chats/:chat_id/revision":                                   true,
	"POST /classes/:class_id/tasks":                                  true,
	"POST /admin/ai-connections":                                     true,
	"PUT /admin/ai-connections/:connection_id":                       true,
	"POST /admin/classes/:class_id/tasks":                            true,
	"PUT /admin/tasks/:task_id":                                      true,
	"POST /admin/classes":                                            true,
	"PUT /admin/classes/:class_id":                                   true,
	"POST /admin/classes/:class_id/invite-code":                      true,
	"POST /enrollments/join":                                         true,
	"POST /classes/":                                                 true,
	"POST /classes/:class_id/copy":                                   true,
	"POST /classes/:class_id/invite-code":                            true,
	"PUT /classes/:class_id":                                         true,
	"POST /tasks/class/:class_id":                                    true,
	"PUT /tasks/:task_id":                                            true,
	"POST /chat/sessions/:session_id/stream":                         true,
	"PUT /literacy/attempts/:attempt_id/answers/:answer_id/revision": true,
	"PUT /admin/literacy/graders":                                    true,
	"PUT /literacy/test/answers/:position":                           true,
	"PUT /admin/settings/literacy":                                   true,
	"POST /admin/settings/web/test-search":                           true,
	"POST /admin/settings/web/test-fetch":                            true,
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
		chain = append(chain, auth.Require(access[key], passwordChange[key], literacyTest[key]))
		full := rf.Prefix + def.Path
		// No HEAD for GET routes: FastAPI's routes answer HEAD with 405.
		e.Add(method, full, h, chain...)
		paths = append(paths, full)
	}
	return mw.NewPathMatcher(paths), nil
}

// MustSetup is SetupRoutes for main. The table is embedded in the binary,
// so an error is a mistake in this build: it panics, and the server does
// not start.
func MustSetup(e *echo.Echo, r *Router, auth *mw.Auth) *mw.PathMatcher {
	m, err := SetupRoutes(e, r, auth)
	if err != nil {
		panic(err)
	}
	return m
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
