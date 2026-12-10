package handler

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

func classBody(over map[string]any) map[string]any {
	b := map[string]any{"name": "Physics 7A", "description": "Mechanics", "start_date": "2026-12-01",
		"end_date": "2027-06-30", "owner_id": uuid.NewString()}
	for k, v := range over {
		if v == nil {
			delete(b, k)
			continue
		}
		b[k] = v
	}
	return b
}

// PRD p.6: name 3–80 after trimming, description up to 300, dates as
// YYYY-MM-DD with the end on or after the start; the admin names an owner.
func TestParseClassLimits(t *testing.T) {
	cases := []struct {
		name     string
		over     map[string]any
		admin    bool
		wantErr  string
		wantName string
	}{
		{"short name", map[string]any{"name": "  ab  "}, false, "Name must be 3 to 80 characters.", ""},
		{"long name", map[string]any{"name": strings.Repeat("é", 81)}, false, "Name must be 3 to 80 characters.", ""},
		{"long description", map[string]any{"description": strings.Repeat("x", 301)}, false, "at most 300", ""},
		{"bad date", map[string]any{"start_date": "01/12/2026"}, false, "YYYY-MM-DD", ""},
		{"end before start", map[string]any{"end_date": "2026-11-30"}, false, "End date must be on or after the start date.", ""},
		{"admin, no owner", map[string]any{"owner_id": nil}, true, "Field required", ""},
		{"80 characters trimmed, one-day class, teacher without owner",
			map[string]any{"name": "  " + strings.Repeat("é", 80) + " ", "owner_id": nil, "end_date": "2026-12-01"},
			false, "", strings.Repeat("é", 80)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var errs utils.Errors
			in := parseClass(&errs, classBody(c.over), c.admin)
			if c.wantErr != "" {
				if d := detail(t, &errs); !strings.Contains(d.Msg, c.wantErr) {
					t.Fatalf("%q, want %q", d.Msg, c.wantErr)
				}
				return
			}
			if errs.Len() != 0 || in.Name != c.wantName || in.OwnerID != nil {
				t.Fatalf("valid body: %+v %v", in, errs.Err())
			}
		})
	}
}

// PRD p.6–7: title 3–120 after trimming, agent required on create.
func TestParseTaskCreate(t *testing.T) {
	agent := uuid.NewString()
	cases := []struct {
		name      string
		body      map[string]any
		wantErrs  int
		wantTitle string
	}{
		{"short title", map[string]any{"title": "ab", "agent_id": agent}, 1, ""},
		{"long title", map[string]any{"title": strings.Repeat("x", 121), "agent_id": agent}, 1, ""},
		{"no agent", map[string]any{"title": "Free fall"}, 1, ""},
		{"valid, title trimmed", map[string]any{"title": " Free fall ", "agent_id": agent}, 0, "Free fall"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var errs utils.Errors
			in := parseTaskCreate(&errs, c.body)
			if errs.Len() != c.wantErrs {
				t.Fatalf("%d errors, want %d: %v", errs.Len(), c.wantErrs, errs.Err())
			}
			if c.wantErrs == 0 && (in.Title != c.wantTitle || in.AgentID.String() != agent) {
				t.Fatalf("valid: %+v", in)
			}
		})
	}
}

// PRD p.7: an update never clears a task's agent; a null agent_id is
// refused and leaves it out of the update.
func TestParseTaskUpdate(t *testing.T) {
	agent := uuid.NewString()
	cases := []struct {
		name      string
		body      map[string]any
		wantAgent bool
		wantErrs  int
	}{
		{"null agent refused, not cleared", map[string]any{"agent_id": nil, "title": "New title"}, false, 1},
		{"new agent is kept", map[string]any{"agent_id": agent, "title": "New title"}, true, 0},
		{"no agent leaves it as it is", map[string]any{"title": "New title"}, false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var errs utils.Errors
			fields := parseTaskUpdate(&errs, c.body)
			_, hasAgent := fields["agent_id"]
			if errs.Len() != c.wantErrs || hasAgent != c.wantAgent || fields["title"] != "New title" {
				t.Fatalf("fields %v %v", fields, errs.Err())
			}
		})
	}
}

// PRD p.6, TS-2 and AS-5: a copy takes the class fields with the same
// rules; the teacher's modal sends no description, which keeps the
// source's, while the admin's prefilled form sends one, even blank.
func TestParseClassCopy(t *testing.T) {
	cases := []struct {
		name     string
		over     map[string]any
		admin    bool
		wantKeep bool
		wantDesc *string
		wantErr  string
	}{
		{"teacher, no description key", map[string]any{"description": nil, "owner_id": nil}, false, true, nil, ""},
		{"admin, description sent", map[string]any{}, true, false, strPtr("Mechanics"), ""},
		{"admin, blank description clears it", map[string]any{"description": "  "}, true, false, nil, ""},
		{"admin, no teacher", map[string]any{"owner_id": nil}, true, false, nil, "Field required"},
		{"short name", map[string]any{"name": "ab", "owner_id": nil}, false, false, nil, "Name must be 3 to 80 characters."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var errs utils.Errors
			in := parseClassCopy(&errs, classBody(c.over), c.admin)
			if c.wantErr != "" {
				if d := detail(t, &errs); !strings.Contains(d.Msg, c.wantErr) {
					t.Fatalf("%q, want %q", d.Msg, c.wantErr)
				}
				return
			}
			if errs.Len() != 0 {
				t.Fatalf("errors: %v", errs.Err())
			}
			if in.KeepDescription != c.wantKeep || (in.Description == nil) != (c.wantDesc == nil) ||
				(in.Description != nil && *in.Description != *c.wantDesc) {
				t.Fatalf("keep %v description %v", in.KeepDescription, in.Description)
			}
		})
	}
}

func strPtr(s string) *string { return &s }
