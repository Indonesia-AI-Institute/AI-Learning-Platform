package handler

import (
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// detail returns the one validation error the parser collected. More than
// one, or none, is the failure the caller cares about.
func detail(t *testing.T, errs *utils.Errors) utils.ErrorDetail {
	t.Helper()
	err := errs.Err()
	if err == nil {
		t.Fatal("expected a validation error")
	}
	v, ok := err.(*utils.ValidationError)
	if !ok {
		t.Fatalf("expected a *utils.ValidationError (a 422), got %T: %v", err, err)
	}
	if len(v.Errors) != 1 {
		t.Fatalf("expected exactly one error, got %+v", v.Errors)
	}
	return v.Errors[0]
}

// A role outside the three the platform has must be a pydantic-shaped
// 422, not a value written to the role column (which the enum would
// reject as a 500) and not a silent fall-back to one of the real roles.
func TestChangeRoleRejectsAnUnknownRole(t *testing.T) {
	cases := map[string]struct {
		body     any
		wantType string
		wantMsg  string
	}{
		"unknown role": {
			body:     map[string]any{"role": "owner"},
			wantType: "enum",
			wantMsg:  "Input should be 'student', 'teacher' or 'admin'",
		},
		// A role is required: an empty body must not be read as "leave
		// the role alone", which would make the route a no-op.
		"no role": {
			body:     map[string]any{},
			wantType: "missing",
			wantMsg:  "Field required",
		},
		"wrong type": {
			body:     map[string]any{"role": 7},
			wantType: "enum",
			wantMsg:  "Input should be 'student', 'teacher' or 'admin'",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var errs utils.Errors
			got := parseAdminChangeRole(&errs, c.body)
			d := detail(t, &errs)
			if d.Type != c.wantType || d.Msg != c.wantMsg {
				t.Errorf("got %q / %q, want %q / %q", d.Type, d.Msg, c.wantType, c.wantMsg)
			}
			// pydantic locates a body field as ["body", <name>].
			if len(d.Loc) != 2 || d.Loc[0] != "body" || d.Loc[1] != "role" {
				t.Errorf("wrong loc: %v", d.Loc)
			}
			if got != "" {
				t.Errorf("a rejected body must not yield a role, got %q", got)
			}
		})
	}
}

// The valid roles convert to the stored upper-case form, including admin:
// unlike a registration, an admin changing a role may choose any of them.
func TestChangeRoleAcceptsEveryRole(t *testing.T) {
	cases := []struct {
		api  string
		want model.UserRole
	}{
		{"student", model.RoleStudent},
		{"teacher", model.RoleTeacher},
		{"admin", model.RoleAdmin},
	}
	for _, c := range cases {
		t.Run(c.api, func(t *testing.T) {
			var errs utils.Errors
			got := parseAdminChangeRole(&errs, map[string]any{"role": c.api})
			if err := errs.Err(); err != nil || got != c.want {
				t.Fatalf("got %q %v, want %q", got, err, c.want)
			}
		})
	}
}

// The CSV arrives as a string field, not a file upload, so a missing or
// empty "csv" must be the same pydantic-shaped 422 as any other body
// field — and an empty string must not reach the parser as "a file with
// no rows", which would read as a problem with the admin's file.
func TestImportBodyRequiresTheCSVField(t *testing.T) {
	cases := map[string]struct {
		body     any
		wantType string
	}{
		"no csv":       {map[string]any{}, "missing"},
		"empty csv":    {map[string]any{"csv": ""}, "string_too_short"},
		"blank csv":    {map[string]any{"csv": "   "}, "value_error"},
		"not a string": {map[string]any{"csv": 7}, "string_type"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var errs utils.Errors
			if got := parseAdminImport(&errs, c.body); got != "" {
				t.Errorf("parsed %q from an unusable body", got)
			}
			if d := detail(t, &errs); d.Type != c.wantType {
				t.Errorf("error type %q, want %q (%+v)", d.Type, c.wantType, d)
			}
		})
	}
}

// A body that is a JSON array, or no body at all, is not an object: the
// parser must say so rather than reading a field off nothing.
func TestImportBodyMustBeAnObject(t *testing.T) {
	cases := []struct {
		name string
		body any
	}{
		{"JSON array", []any{"full_name,email,id,role"}},
		{"string", "full_name,email,id,role"},
		{"no body", utils.Missing},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var errs utils.Errors
			if got := parseAdminImport(&errs, c.body); got != "" {
				t.Fatalf("parsed %q from a non-object body", got)
			}
			if d := detail(t, &errs); d.Type == "" {
				t.Fatalf("no error type: %+v", d)
			}
		})
	}
}
