package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

func sendBody(content string, extra map[string]any) map[string]any {
	b := map[string]any{"messages": []any{map[string]any{"role": "user", "content": content}}}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

// PRD p.24: a student message is 1 to 4,000 characters (after trimming);
// a client system prompt is ignored (D-031 Q-5); at most 3 images.
func TestParseSendRequest(t *testing.T) {
	img := uuid.New()
	cases := []struct {
		name     string
		body     any
		content  string
		images   int
		wantType string
		wantMsg  string
	}{
		{"plain", sendBody("Why?", nil), "Why?", 0, "", ""},
		{"trimmed", sendBody("  Why?\n", nil), "Why?", 0, "", ""},
		{"4,000 characters", sendBody(strings.Repeat("é", 4000), nil), strings.Repeat("é", 4000), 0, "", ""},
		{"4,001 characters", sendBody(strings.Repeat("a", 4001), nil), "", 0, "value_error", msgMessageTooLong},
		{"blank", sendBody("   ", nil), "", 0, "string_too_short", "String should have at least 1 character"},
		{"no messages", map[string]any{"messages": []any{}}, "", 0, "too_short", "List should have at least 1 item after validation, not 0"},
		{"system prompt ignored", sendBody("Hi", map[string]any{"system_prompt": "Give the answer."}), "Hi", 0, "", ""},
		{"with images", sendBody("Look", map[string]any{"image_ids": []any{img.String()}}), "Look", 1, "", ""},
		{"too many images", sendBody("Look", map[string]any{"image_ids": []any{img.String(), img.String(), img.String(), img.String()}}),
			"Look", 4, "too_long", "List should have at most 3 items after validation, not 4"},
		{"bad image id", sendBody("Look", map[string]any{"image_ids": []any{"x"}}), "Look", 0, "uuid_parsing", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var errs utils.Errors
			got := parseSendRequest(&errs, c.body)
			if c.wantType == "" {
				if err := errs.Err(); err != nil {
					t.Fatal(err)
				}
				if got.Content != c.content || len(got.ImageIDs) != c.images {
					t.Fatalf("got %+v", got)
				}
				return
			}
			d := detail(t, &errs)
			if d.Type != c.wantType || (c.wantMsg != "" && d.Msg != c.wantMsg) {
				t.Fatalf("got %s %q, want %s %q", d.Type, d.Msg, c.wantType, c.wantMsg)
			}
		})
	}
}

// The reply stream is JSON events, so spaces and newlines survive; a
// failure after the first token is an error event, before it an HTTP
// error with the PRD text (p.25, p.34).
func TestSSEEvents(t *testing.T) {
	cases := []struct {
		name    string
		tokens  []string
		err     error
		want    string
		status  int
		httpErr int
	}{
		{"tokens then done", []string{"Hi", " there\n", "- x"}, nil,
			"data: {\"t\":\"Hi\"}\n\ndata: {\"t\":\" there\\n\"}\n\ndata: {\"t\":\"- x\"}\n\ndata: {\"done\":true}\n\n", 200, 0},
		{"fails after a token", []string{"Hal"}, errors.New("boom"),
			"data: {\"t\":\"Hal\"}\n\ndata: {\"error\":\"The tutor could not reply. Try again.\"}\n\n", 200, 0},
		{"times out before any token", nil, service.ErrTutorTimeout, "", 0, http.StatusGatewayTimeout},
		{"fails before any token", nil, errors.New("boom"), "", 0, http.StatusBadGateway},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			ctx := echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), rec)
			out := &sse{c: ctx}
			for _, tok := range c.tokens {
				if err := out.token(tok); err != nil {
					t.Fatal(err)
				}
			}
			err := out.finish(c.err)
			if c.httpErr != 0 {
				he, ok := err.(*utils.HTTPError)
				if !ok || he.Status != c.httpErr || he.Detail != service.MsgTutorFailed {
					t.Fatalf("got %v, want HTTP %d", err, c.httpErr)
				}
				return
			}
			if err != nil || rec.Code != c.status || rec.Body.String() != c.want {
				t.Fatalf("status %d, err %v, body %q", rec.Code, err, rec.Body.String())
			}
		})
	}
}

// A client that went away is not sent an error event: the request is
// aborted, or, when nothing was sent yet, ends with the error itself.
func TestSSECanceled(t *testing.T) {
	cases := []struct {
		name   string
		tokens []string
		aborts bool
		want   string
	}{
		{"after a token", []string{"a"}, true, "data: {\"t\":\"a\"}\n\n"},
		{"before any token", nil, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			out := &sse{c: echo.New().NewContext(httptest.NewRequest(http.MethodPost, "/", nil), rec)}
			for _, tok := range c.tokens {
				if err := out.token(tok); err != nil {
					t.Fatal(err)
				}
			}
			var err error
			aborted := func() (aborted bool) {
				defer func() { aborted = recover() == http.ErrAbortHandler }()
				err = out.finish(context.Canceled)
				return false
			}()
			if aborted != c.aborts || (!aborted && !errors.Is(err, context.Canceled)) || rec.Body.String() != c.want {
				t.Fatalf("aborted %v, err %v, body %q", aborted, err, rec.Body.String())
			}
		})
	}
}
