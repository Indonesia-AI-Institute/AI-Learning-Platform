package handler

import (
	"encoding/json"
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// A revised score is a whole number (PRD p.17); 3.5 or "4" is a 422, not a
// value rounded behind the grader's back.
func TestParseRevision(t *testing.T) {
	const reason = "A clear enough reason."
	for _, tc := range []struct {
		name       string
		body       map[string]any
		wantType   string // the error's type; "" for none
		wantScore  int
		wantReason string
	}{
		{"whole number", map[string]any{"score": json.Number("4"), "reason": reason}, "", 4, reason},
		{"zero", map[string]any{"score": json.Number("0"), "reason": reason}, "", 0, reason},
		{"fraction", map[string]any{"score": json.Number("3.5"), "reason": reason}, "int_type", 0, ""},
		{"string", map[string]any{"score": "4", "reason": reason}, "int_type", 0, ""},
		{"null", map[string]any{"score": nil, "reason": reason}, "int_type", 0, ""},
		{"missing", map[string]any{"reason": reason}, "missing", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var errs utils.Errors
			score, got := parseRevision(&errs, tc.body)
			if tc.wantType != "" {
				if d := detail(t, &errs); d.Type != tc.wantType {
					t.Errorf("error = %+v, want type %s", d, tc.wantType)
				}
				return
			}
			if errs.Err() != nil || score != tc.wantScore || got != tc.wantReason {
				t.Errorf("got %d %q %v", score, got, errs.Err())
			}
		})
	}
}

// Refused revision input is a 422 with the PRD's text; the rest map as
// usual (a missing attempt is a 404).
func TestLiteracyErrorStatus(t *testing.T) {
	for _, tc := range []struct {
		name string
		msg  string
		want int
	}{
		{"reason", service.MsgRevisionReason, 422},
		{"score", service.MsgRevisionScore(5), 422},
		{"not an essay", service.MsgNotEssay, 422},
		{"not a teacher", service.MsgNotTeacher, 422},
		{"no attempt", "Literacy test attempt not found", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := literacyError(&service.ValueError{Msg: tc.msg})
			he, ok := err.(*utils.HTTPError)
			if !ok || he.Status != tc.want {
				t.Errorf("%q: got %v, want %d", tc.msg, err, tc.want)
			}
		})
	}
}
