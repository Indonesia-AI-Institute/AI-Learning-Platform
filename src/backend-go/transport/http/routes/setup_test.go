package routes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/handler"
	mw "github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
)

// The server does not start on a route table it cannot serve; the error
// names the entry.
func TestSetupRoutesRefusesABadTable(t *testing.T) {
	entry := func(method, handler string) string {
		b, err := json.Marshal(map[string]any{"prefix": "/api", "routes": []map[string]string{{"method": method, "path": "/x", "handler": handler}}})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	cases := []struct {
		name, table, want string // want "": it is served
	}{
		{"a good entry", entry("get", "Health.Live"), ""},
		{"not JSON", "{", "routes.json: "},
		{"no method name", entry("GET", "Health"), `handler "Health" must look like Field.Method`},
		{"no field name", entry("GET", ".Live"), "must look like Field.Method"},
		{"no such handler", entry("GET", "Nobody.Live"), `router has no registered handler "Nobody"`},
		{"a handler that is not wired", entry("GET", "Auth.Login"), `router has no registered handler "Auth"`},
		{"no such method", entry("GET", "Health.Nothing"), `Health has no method "Nothing"`},
		{"a method that is no route", entry("GET", "Agent.SetWebAvailable"), "Agent.SetWebAvailable is not an echo handler"},
		{"an HTTP method without routes", entry("TRACE", "Health.Live"), "routes.json TRACE /x: unsupported method"},
	}
	embedded := routesJSON
	t.Cleanup(func() { routesJSON = embedded })
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			routesJSON = []byte(c.table)
			e := echo.New()
			var m *mw.PathMatcher
			// MustSetup panics with SetupRoutes' error.
			err := func() (err error) {
				defer func() { err, _ = recover().(error) }()
				m = MustSetup(e, &Router{Health: handler.NewHealthHandler(), Agent: handler.NewAgentHandler(nil)}, mw.NewAuth(nil))
				return nil
			}()
			if c.want != "" {
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("got %v, want %q", err, c.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !m.Match("/api/x") || m.Match("/api/y") {
				t.Fatal("the matcher does not know the table's paths")
			}
			// The route is there; without a token it asks for one.
			routed := false
			for _, r := range e.Routes() {
				routed = routed || (r.Method == http.MethodGet && r.Path == "/api/x")
			}
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
			if !routed || rec.Code != http.StatusOK {
				t.Fatalf("routed %v, GET / answered %d", routed, rec.Code)
			}
		})
	}
}
