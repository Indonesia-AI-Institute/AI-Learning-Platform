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
	bad := map[string]struct {
		over  map[string]any
		admin bool
		want  string
	}{
		"short name":       {map[string]any{"name": "  ab  "}, false, "Name must be 3 to 80 characters."},
		"long name":        {map[string]any{"name": strings.Repeat("é", 81)}, false, "Name must be 3 to 80 characters."},
		"long description": {map[string]any{"description": strings.Repeat("x", 301)}, false, "at most 300"},
		"bad date":         {map[string]any{"start_date": "01/12/2026"}, false, "YYYY-MM-DD"},
		"end before start": {map[string]any{"end_date": "2026-11-30"}, false, "End date must be on or after the start date."},
		"admin, no owner":  {map[string]any{"owner_id": nil}, true, "Field required"},
	}
	for name, c := range bad {
		var errs utils.Errors
		parseClass(&errs, classBody(c.over), c.admin)
		if d := detail(t, &errs); !strings.Contains(d.Msg, c.want) {
			t.Errorf("%s: %q, want %q", name, d.Msg, c.want)
		}
	}

	var errs utils.Errors
	in := parseClass(&errs, classBody(map[string]any{"name": "  " + strings.Repeat("é", 80) + " ", "owner_id": nil,
		"end_date": "2026-12-01"}), false)
	if errs.Len() != 0 || in.Name != strings.Repeat("é", 80) || in.OwnerID != nil {
		t.Fatalf("valid body: %+v %v", in, errs.Err())
	}
}

// PRD p.6–7: title 3–120, agent required on create and never cleared.
func TestParseTaskLimits(t *testing.T) {
	agent := uuid.NewString()
	for name, body := range map[string]map[string]any{
		"short title": {"title": "ab", "agent_id": agent},
		"long title":  {"title": strings.Repeat("x", 121), "agent_id": agent},
		"no agent":    {"title": "Free fall"},
	} {
		var errs utils.Errors
		parseTaskCreate(&errs, body)
		if errs.Len() != 1 {
			t.Errorf("%s: %v", name, errs.Err())
		}
	}
	var errs utils.Errors
	in := parseTaskCreate(&errs, map[string]any{"title": " Free fall ", "agent_id": agent})
	if errs.Len() != 0 || in.Title != "Free fall" || in.AgentID.String() != agent {
		t.Fatalf("valid: %+v %v", in, errs.Err())
	}

	errs = utils.Errors{}
	fields := parseTaskUpdate(&errs, map[string]any{"agent_id": nil, "title": "New title"})
	if _, cleared := fields["agent_id"]; cleared || fields["title"] != "New title" {
		t.Fatalf("update fields %v %v", fields, errs.Err())
	}
}
