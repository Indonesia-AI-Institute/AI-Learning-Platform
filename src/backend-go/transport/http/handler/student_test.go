package handler

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// An answer is a choice index or essay text, one of them; null clears it.
func TestParseTestAnswer(t *testing.T) {
	for _, tc := range []struct {
		name      string
		body      map[string]any
		wantType  string
		wantIndex *int
		wantText  *string
	}{
		{"choice", map[string]any{"chosen_index": json.Number("2")}, "", ptrInt(2), nil},
		{"choice cleared", map[string]any{"chosen_index": nil}, "", nil, nil},
		{"essay", map[string]any{"essay_text": "Two checks."}, "", nil, ptrStr("Two checks.")},
		{"essay cleared", map[string]any{"essay_text": nil}, "", nil, nil},
		{"fractional choice", map[string]any{"chosen_index": json.Number("1.5")}, "int_type", nil, nil},
		{"string choice", map[string]any{"chosen_index": "1"}, "int_type", nil, nil},
		{"both", map[string]any{"chosen_index": json.Number("1"), "essay_text": "x"}, "value_error", nil, nil},
		{"neither", map[string]any{}, "missing", nil, nil},
		{"essay not a string", map[string]any{"essay_text": json.Number("3")}, "string_type", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var errs utils.Errors
			got := parseTestAnswer(&errs, tc.body)
			if tc.wantType != "" {
				if d := detail(t, &errs); d.Type != tc.wantType {
					t.Errorf("error = %+v, want type %s", d, tc.wantType)
				}
				return
			}
			if errs.Err() != nil {
				t.Fatal(errs.Err())
			}
			if !eqPtr(got.ChosenIndex, tc.wantIndex) || !eqPtr(got.EssayText, tc.wantText) {
				t.Errorf("got %+v", got)
			}
		})
	}
}

func ptrInt(v int) *int       { return &v }
func ptrStr(v string) *string { return &v }

func eqPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func TestPathPosition(t *testing.T) {
	for _, tc := range []struct {
		raw      string
		want     int
		wantType string
	}{
		{"1", 1, ""},
		{"13", 13, ""},
		{"0", 0, "greater_than_equal"},
		{"-2", 0, "greater_than_equal"},
		{"x", 0, "int_parsing"},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			c := echo.New().NewContext(httptest.NewRequest("PUT", "/", nil), httptest.NewRecorder())
			c.SetParamNames("position")
			c.SetParamValues(tc.raw)
			var errs utils.Errors
			got := pathPosition(c, &errs)
			if tc.wantType != "" {
				if d := detail(t, &errs); d.Type != tc.wantType {
					t.Errorf("error = %+v, want type %s", d, tc.wantType)
				}
				return
			}
			if errs.Err() != nil || got != tc.want {
				t.Errorf("got %d %v", got, errs.Err())
			}
		})
	}
}

func TestParseLiteracySettings(t *testing.T) {
	for _, tc := range []struct {
		name     string
		body     map[string]any
		want     bool
		wantType string
	}{
		{"on", map[string]any{"require_literacy_test": true}, true, ""},
		{"off", map[string]any{"require_literacy_test": false}, false, ""},
		{"missing", map[string]any{}, false, "missing"},
		{"not a bool", map[string]any{"require_literacy_test": "maybe"}, false, "bool_parsing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var errs utils.Errors
			got := parseLiteracySettings(&errs, tc.body)
			if tc.wantType != "" {
				if d := detail(t, &errs); d.Type != tc.wantType {
					t.Errorf("error = %+v, want type %s", d, tc.wantType)
				}
				return
			}
			if errs.Err() != nil || got != tc.want {
				t.Errorf("got %v %v", got, errs.Err())
			}
		})
	}
}

// A bad answer is a 422; a missing question 404; taken or not started 409.
func TestTestErrorStatus(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"choice", &service.ValueError{Msg: service.MsgChooseAnswer}, 422},
		{"too long", &service.ValueError{Msg: service.MsgEssayTooLong}, 422},
		{"wrong kind", &service.ValueError{Msg: service.MsgAnswerType}, 422},
		{"no question", &service.ValueError{Msg: "Question not found"}, 404},
		{"taken", &service.ConflictError{Msg: service.MsgAlreadyTaken}, 409},
		{"not started", &service.ConflictError{Msg: service.MsgStartFirst}, 409},
		{"not ready", &service.ConflictError{Msg: service.MsgTestNotReady}, 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			he, ok := testError(tc.err).(*utils.HTTPError)
			if !ok || he.Status != tc.want {
				t.Errorf("got %v, want %d", tc.err, tc.want)
			}
		})
	}
}
