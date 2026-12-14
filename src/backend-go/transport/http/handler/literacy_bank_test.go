package handler

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// The editor's body (D-026): types only here, the field rules and their
// messages are the service's.
func TestParseQuestion(t *testing.T) {
	base := func(over map[string]any) map[string]any {
		b := map[string]any{"title": "Main idea", "type": "MCQ", "prompt": "<p>Q</p>",
			"options": []any{"A", "B", "C", "D"}, "correct_index": json.Number("2"), "max_score": json.Number("1")}
		for k, v := range over {
			if v == nil {
				delete(b, k)
			} else {
				b[k] = v
			}
		}
		return b
	}
	for _, tc := range []struct {
		name     string
		body     map[string]any
		wantType string
		check    func(service.QuestionInput) bool
	}{
		{"choice", base(nil), "", func(in service.QuestionInput) bool {
			return in.Type == "MCQ" && len(in.Options) == 4 && *in.CorrectIndex == 2 && in.MaxScore == 1
		}},
		{"essay without options", map[string]any{"title": "Essay", "type": "ESSAY", "prompt": "<p>Q</p>",
			"rubric": "Two checks.", "max_score": json.Number("5")}, "", func(in service.QuestionInput) bool {
			return in.Options == nil && in.CorrectIndex == nil && *in.Rubric == "Two checks." && in.MaxScore == 5
		}},
		{"null correct index", base(map[string]any{"correct_index": nil}), "", func(in service.QuestionInput) bool {
			return in.CorrectIndex == nil
		}},
		{"unknown type", base(map[string]any{"type": "TRUE_FALSE"}), "enum", nil},
		{"no points", base(map[string]any{"max_score": nil}), "missing", nil},
		{"fractional points", base(map[string]any{"max_score": json.Number("2.5")}), "int_type", nil},
		{"points as text", base(map[string]any{"max_score": "2"}), "int_type", nil},
		{"option not text", base(map[string]any{"options": []any{"A", json.Number("1"), "C", "D"}}), "string_type", nil},
		{"no title", base(map[string]any{"title": nil}), "missing", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var errs utils.Errors
			in := parseQuestion(&errs, tc.body)
			if tc.wantType != "" {
				if d := detail(t, &errs); d.Type != tc.wantType {
					t.Errorf("error = %+v, want type %s", d, tc.wantType)
				}
				return
			}
			if errs.Err() != nil || !tc.check(in) {
				t.Errorf("got %+v, err %v", in, errs.Err())
			}
		})
	}
}

// Refused question input is a 422 with the design's text; a missing
// question is a 404.
func TestBankErrorStatus(t *testing.T) {
	for _, tc := range []struct {
		msg  string
		want int
	}{
		{service.MsgQuestionTitle, http.StatusUnprocessableEntity},
		{service.MsgQuestionOptions, http.StatusUnprocessableEntity},
		{service.MsgImageAlt, http.StatusUnprocessableEntity},
		{service.MsgQuestionType, http.StatusUnprocessableEntity},
		{service.MsgNoQuestion, http.StatusNotFound},
	} {
		t.Run(tc.msg, func(t *testing.T) {
			he, ok := bankError(&service.ValueError{Msg: tc.msg}).(*utils.HTTPError)
			if !ok || he.Status != tc.want {
				t.Errorf("got %v, want %d", he, tc.want)
			}
		})
	}
}
