package handler

import (
	"strings"
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

func accountBody(over map[string]any) map[string]any {
	b := map[string]any{"full_name": "Budi Santoso", "email": "budi@school.sch.id", "password": "kelas7a2026",
		"role": "student", "id_number": "2024-07", "setup_code": "code"}
	for k, v := range over {
		b[k] = v
	}
	return b
}

// PRD p.4 FIELDS (WP-13): User ID at most 32 letters, digits and dashes;
// name 2 to 100; a chosen password has 8 characters with letters and
// digits. The same rules on every route that creates an account, and the
// password rule on a password change.
func TestAccountFieldRules(t *testing.T) {
	parsers := []struct {
		name  string
		parse func(*utils.Errors, map[string]any)
	}{
		{"register", func(e *utils.Errors, b map[string]any) { parseRegister(e, b) }},
		{"first admin", func(e *utils.Errors, b map[string]any) { parseSetupAdmin(e, b) }},
		{"admin create", func(e *utils.Errors, b map[string]any) { parseAdminCreateUser(e, b) }},
	}
	cases := []struct {
		name    string
		over    map[string]any
		wantErr string
	}{
		{"valid", nil, ""},
		{"ID with a space", map[string]any{"id_number": "2024 07"}, utils.UserIDRuleMessage},
		{"ID of 33 characters", map[string]any{"id_number": strings.Repeat("a", 33)}, utils.UserIDRuleMessage},
		{"ID blank", map[string]any{"id_number": "  "}, "ID number is required."},
		{"ID trimmed", map[string]any{"id_number": " 2024-07 "}, ""},
		{"name of one letter", map[string]any{"full_name": " B "}, utils.FullNameRuleMessage},
		{"name of 101 characters", map[string]any{"full_name": strings.Repeat("é", 101)}, utils.FullNameRuleMessage},
		{"name blank", map[string]any{"full_name": "   "}, "Full name is required."},
		{"password letters only", map[string]any{"password": "onlyletters"}, utils.PasswordRuleMessage},
		{"password too short", map[string]any{"password": "abc123"}, utils.PasswordRuleMessage},
	}
	for _, p := range parsers {
		for _, c := range cases {
			t.Run(p.name+"/"+c.name, func(t *testing.T) {
				var errs utils.Errors
				p.parse(&errs, accountBody(c.over))
				if c.wantErr == "" {
					if errs.Len() != 0 {
						t.Fatalf("valid body refused: %v", errs.Err())
					}
					return
				}
				if d := detail(t, &errs); !strings.Contains(d.Msg, c.wantErr) {
					t.Fatalf("%q, want %q", d.Msg, c.wantErr)
				}
			})
		}
	}
}

func TestParseChangePasswordRule(t *testing.T) {
	cases := []struct {
		name    string
		next    string
		wantErr string
	}{
		{"letters and digits", "kelas7a2026", ""},
		{"digits only", "12345678", utils.PasswordRuleMessage},
		{"too short", "ab1", utils.PasswordRuleMessage},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var errs utils.Errors
			_, next := parseChangePassword(&errs, map[string]any{"current_password": "old", "new_password": c.next})
			if c.wantErr == "" {
				if errs.Len() != 0 || next != c.next {
					t.Fatalf("valid: %q %v", next, errs.Err())
				}
				return
			}
			if d := detail(t, &errs); !strings.Contains(d.Msg, c.wantErr) {
				t.Fatalf("%q, want %q", d.Msg, c.wantErr)
			}
		})
	}
}

// PRD p.35 edit conflict (WP-13): the form's loaded updated_at travels as
// expected_updated_at; it is optional for older clients.
func TestParseTaskUpdateExpected(t *testing.T) {
	cases := []struct {
		name    string
		body    map[string]any
		want    bool
		wantErr bool
	}{
		{"absent", map[string]any{"title": "New title"}, false, false},
		{"API timestamp", map[string]any{"title": "New title", "expected_updated_at": "2026-12-21T06:53:05.123456Z"}, true, false},
		{"not a time", map[string]any{"title": "New title", "expected_updated_at": "yesterday"}, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var errs utils.Errors
			f := parseTaskUpdate(&errs, c.body)
			if (errs.Len() != 0) != c.wantErr {
				t.Fatalf("errors %v", errs.Err())
			}
			if _, got := f[service.ExpectedUpdatedAt]; got != c.want && !c.wantErr {
				t.Fatalf("expected_updated_at present %v, want %v", got, c.want)
			}
		})
	}
}
