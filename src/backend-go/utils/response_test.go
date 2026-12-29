package utils

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
)

// brokenWriter is a client that left before its answer.
type brokenWriter struct{ *httptest.ResponseRecorder }

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("client gone") }

// Every error a handler returns becomes {"detail": ...}; text that is not
// meant for the client stays in the log.
func TestErrorHandler(t *testing.T) {
	validation := &ValidationError{Errors: []ErrorDetail{{Type: "missing", Loc: []any{"body", "name"}, Msg: "Field required"}}}
	for _, c := range []struct {
		name, method string
		err          error
		status       int
		body         string
	}{
		{"an HTTP error", "GET", NewHTTPError(403, "No <access>"), 403, `{"detail":"No <access>"}`},
		{"an HTTP error inside another", "GET", fmt.Errorf("x: %w", NewHTTPError(409, map[string]any{"code": "taken"})), 409, `{"detail":{"code":"taken"}}`},
		{"a validation error", "POST", validation, 422, `{"detail":[{"type":"missing","loc":["body","name"],"msg":"Field required","input":null}]}`},
		{"Echo's error with a text", "GET", echo.NewHTTPError(405, "Method Not Allowed"), 405, `{"detail":"Method Not Allowed"}`},
		{"Echo's error without a text", "GET", echo.NewHTTPError(413, errors.New("x")), 413, `{"detail":"Request Entity Too Large"}`},
		{"any other error is hidden", "GET", errors.New("password=secret"), 500, `{"detail":"Internal Server Error"}`},
		{"HEAD has no body", "HEAD", NewHTTPError(404, "Not Found"), 404, ``},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, rec := echo.New(), httptest.NewRecorder()
			e.JSONSerializer = JSONSerializer{}
			ErrorHandler(c.err, e.NewContext(httptest.NewRequest(c.method, "/", nil), rec))
			if rec.Code != c.status || rec.Body.String() != c.body || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("got %d %q %q", rec.Code, rec.Body, rec.Header().Get("Content-Type"))
			}
		})
	}
}

// An answer that has begun, or whose client left, is not written again.
func TestErrorHandlerCannotAnswer(t *testing.T) {
	for _, c := range []struct {
		name string
		w    http.ResponseWriter
		sent bool
		want int
	}{
		{"already answered", httptest.NewRecorder(), true, 200},
		{"client gone", brokenWriter{httptest.NewRecorder()}, false, 404},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := echo.New()
			ctx := e.NewContext(httptest.NewRequest("GET", "/", nil), c.w)
			if c.sent {
				_ = ctx.String(200, "done")
			}
			ErrorHandler(NewHTTPError(404, "Not Found"), ctx)
			if ctx.Response().Status != c.want {
				t.Fatalf("status %d, want %d", ctx.Response().Status, c.want)
			}
		})
	}
}

func TestErrorTexts(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"text detail", NewHTTPError(403, "No access"), "No access"},
		{"coded detail", NewHTTPError(403, map[string]any{"code": "x"}), "Forbidden"},
		{"validation without errors", &ValidationError{}, "validation error"},
		{"validation", &ValidationError{Errors: []ErrorDetail{{Loc: []any{"body"}, Msg: "Field required"}}}, "validation error: Field required at [body]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.err.Error() != c.want {
				t.Fatalf("got %q, want %q", c.err, c.want)
			}
		})
	}
}

func TestJSONSerializer(t *testing.T) {
	for _, c := range []struct {
		name string
		v    any
		want string
		ok   bool
	}{
		{"no HTML escaping, no newline", map[string]string{"a": "<b> & c"}, `{"a":"<b> & c"}`, true},
		{"a value JSON has no form for", math.Inf(1), ``, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			ctx := echo.New().NewContext(httptest.NewRequest("GET", "/", nil), rec)
			if err := (JSONSerializer{}).Serialize(ctx, c.v, ""); (err == nil) != c.ok || rec.Body.String() != c.want {
				t.Fatalf("got %q, %v", rec.Body, err)
			}
		})
	}
	t.Run("reads a body", func(t *testing.T) {
		var got struct{ A int }
		ctx := echo.New().NewContext(httptest.NewRequest("POST", "/", strings.NewReader(`{"a": 3}`)), httptest.NewRecorder())
		if err := (JSONSerializer{}).Deserialize(ctx, &got); err != nil || got.A != 3 {
			t.Fatalf("got %v, %v", got, err)
		}
	})
}
