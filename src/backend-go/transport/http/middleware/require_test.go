package middleware

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// Rule 3: a route needs a signed-in user unless it is public. What the
// handler sees of the caller, and what a refused caller gets.
func TestRequire(t *testing.T) {
	jwt := utils.NewJWT("secret", time.Hour)
	id := uuid.New()
	token, sid := jwt.CreateAccessToken(id.String(), "student")
	notRevoked := dbtest.N(`FROM "token_blacklist"`, 0)
	user := func(status model.UserStatus) dbtest.Step {
		return dbtest.Q(`FROM "users" WHERE id = $1`, dbtest.Row{"id": id, "role": "STUDENT", "status": string(status), "is_deleted": false})
	}
	held := gateFunc(func(*model.User) (bool, error) { return true, nil })
	for _, c := range []struct {
		name     string
		level    Access
		token    string
		steps    []dbtest.Step
		gate     LiteracyGate
		status   int // 0 reaches the handler; -1 is a failure
		detail   string
		signedIn bool
		gated    bool
	}{
		{"a public route needs no one", Public, "", nil, nil, 0, "", false, false},
		{"no token", Authenticated, "", nil, nil, 401, "Not authenticated", false, false},
		{"the token list cannot be read", Authenticated, token, []dbtest.Step{notRevoked.Fails(dbtest.ErrDB)}, nil, -1, "database failure", false, false},
		{"a suspended account", Authenticated, token, []dbtest.Step{notRevoked, user(model.StatusSuspended)}, nil, 403, "account_suspended", false, false},
		{"a student", Student, token, []dbtest.Step{notRevoked, user(model.StatusActive)}, nil, 0, "", true, false},
		{"a student at the literacy test", Student, token, []dbtest.Step{notRevoked, user(model.StatusActive)}, held, 0, "", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			db := dbtest.Open(t, c.steps...)
			a := NewAuth(service.NewAuthService(repository.NewUserRepository(db), repository.NewTokenBlacklistRepository(db), jwt))
			if c.gate != nil {
				a.WithLiteracyGate(c.gate)
			}
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Authorization", "Bearer "+c.token)
			ctx := echo.New().NewContext(req, httptest.NewRecorder())
			reached := false
			err := a.Require(c.level, false, c.gated)(func(ctx echo.Context) error {
				reached = true
				u := CurrentUser(ctx)
				if (u != nil) != c.signedIn || (u != nil && u.ID != id) || LiteracyGated(ctx) != c.gated {
					t.Errorf("user %+v, gated %v", u, LiteracyGated(ctx))
				}
				actor, ok := events.ActorFrom(ctx.Request().Context())
				if ok != c.signedIn || ok && (actor.UserID != id || actor.Role != "student" || actor.SessionID == nil || *actor.SessionID != sid) {
					t.Errorf("events see %+v, %v", actor, ok)
				}
				return nil
			})(ctx)
			status, detail := outcome(err)
			if status != c.status || !strings.HasSuffix(detail, c.detail) || reached != (c.status == 0) {
				t.Fatalf("got %d %q, handler reached %v; want %d %q", status, detail, reached, c.status, c.detail)
			}
		})
	}
}

func TestParseBody(t *testing.T) {
	for _, c := range []struct {
		name   string
		body   io.Reader
		status int // 0 reaches the handler
		want   any
	}{
		{"JSON", strings.NewReader(`"text"`), 0, "text"},
		{"no body", strings.NewReader(""), 0, utils.Missing},
		{"not JSON", strings.NewReader(`{`), 422, nil},
		{"over 10 MB", strings.NewReader(strings.Repeat(" ", maxBodySize+1)), 413, nil},
		{"a connection that breaks", iotest.ErrReader(errors.New("reset")), 400, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", c.body)
			req.Header.Set("Content-Type", "application/json")
			reached := false
			err := ParseBody(func(ctx echo.Context) error {
				reached = true
				if got := Body(ctx); got != c.want {
					t.Errorf("body %#v, want %#v", got, c.want)
				}
				return nil
			})(echo.New().NewContext(req, httptest.NewRecorder()))
			if status, detail := outcome(err); status != c.status || reached != (c.status == 0) {
				t.Fatalf("got %d %q, handler reached %v; want %d", status, detail, reached, c.status)
			}
		})
	}
}

func TestBodyOfARouteWithoutOne(t *testing.T) {
	for _, c := range []struct {
		name string
		set  any
		want any
	}{{"never parsed", nil, utils.Missing}, {"parsed", parsedBody{"x"}, "x"}} {
		t.Run(c.name, func(t *testing.T) {
			ctx := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/", nil), httptest.NewRecorder())
			if c.set != nil {
				ctx.Set(bodyKey, c.set)
			}
			if got := Body(ctx); got != c.want {
				t.Fatalf("got %#v", got)
			}
		})
	}
}

func TestSlashRedirectKeepsTheScheme(t *testing.T) {
	m := NewPathMatcher([]string{"/a/:id", "/b/"})
	for _, c := range []struct{ name, url, want string }{
		{"https stays https", "https://x.id/b?q=1", "https://x.id/b/?q=1"},
		{"http stays http", "http://x.id/b", "http://x.id/b/"},
		{"an empty parameter is no match", "http://x.id/a/", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := m.SlashRedirect(httptest.NewRequest(http.MethodGet, c.url, nil)); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}
