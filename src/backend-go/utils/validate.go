package utils

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Request validation reproduces FastAPI + pydantic v2's 422 responses:
//
//	{"detail": [{"type", "loc", "msg", "input", "ctx"?}, ...]}
//
// The frontend shows these messages to users, so the types, messages and
// locations follow pydantic's (see testdata/pydantic_cases.json, captured
// from the Python backend's container).

// ErrorDetail is one pydantic error.
type ErrorDetail struct {
	Type  string         `json:"type"`
	Loc   []any          `json:"loc"`
	Msg   string         `json:"msg"`
	Input any            `json:"input"`
	Ctx   map[string]any `json:"ctx,omitempty"`
}

// ValidationError renders as a 422 with every collected error.
type ValidationError struct{ Errors []ErrorDetail }

func (e *ValidationError) Error() string {
	if len(e.Errors) == 0 {
		return "validation error"
	}
	return fmt.Sprintf("validation error: %s at %v", e.Errors[0].Msg, e.Errors[0].Loc)
}

// Errors collects validation errors in the order FastAPI reports them:
// path parameters, then query parameters, then the body.
type Errors struct{ list []ErrorDetail }

func (e *Errors) Add(typ string, loc []any, msg string, input any, ctx map[string]any) {
	e.list = append(e.list, ErrorDetail{Type: typ, Loc: loc, Msg: msg, Input: input, Ctx: ctx})
}

func (e *Errors) Len() int { return len(e.list) }

// Err returns a *ValidationError, or nil when nothing failed.
func (e *Errors) Err() error {
	if len(e.list) == 0 {
		return nil
	}
	return &ValidationError{Errors: e.list}
}

func at(loc []any, more ...any) []any {
	out := make([]any, 0, len(loc)+len(more))
	return append(append(out, loc...), more...)
}

// ---- JSON body ----

// Missing marks a request without a body.
type missingBody struct{}

var Missing any = missingBody{}

// BodyObject checks that the body is present and is a JSON object. When it
// is not, the error is recorded and ok is false.
func (e *Errors) BodyObject(body any) (obj map[string]any, ok bool) {
	if body == Missing {
		e.Add("missing", []any{"body"}, "Field required", nil, nil)
		return nil, false
	}
	obj, ok = body.(map[string]any)
	if !ok {
		e.Add("model_attributes_type", []any{"body"},
			"Input should be a valid dictionary or object to extract fields from", body, nil)
	}
	return obj, ok
}

// ---- field rules ----

// Field describes how an absent or null value is treated.
type Field struct {
	Optional bool // may be omitted (has a default)
	Nullable bool // null is a valid value (Optional[...] in pydantic)
}

// lookup returns the value and whether it was set. A missing required field
// is recorded here.
func (e *Errors) lookup(obj map[string]any, loc []any, name string, f Field) (any, bool) {
	v, ok := obj[name]
	if !ok {
		if !f.Optional {
			e.Add("missing", at(loc, name), "Field required", obj, nil)
		}
		return nil, false
	}
	return v, true
}

// StrRule is a str field with pydantic Field(min_length, max_length) and an
// optional after-validator (field_validator), whose error becomes a
// "Value error, ..." message.
type StrRule struct {
	Field
	MinLen int
	MaxLen int
	After  func(string) (string, error)
}

// Str validates a string field. val is nil when the value is null or absent;
// set reports whether the key was present (pydantic's exclude_unset).
func (e *Errors) Str(obj map[string]any, loc []any, name string, r StrRule) (val *string, set bool) {
	raw, set := e.lookup(obj, loc, name, r.Field)
	if !set {
		return nil, false
	}
	if raw == nil && r.Nullable {
		return nil, true
	}
	s, ok := e.checkStr(at(loc, name), raw, r)
	if !ok {
		return nil, true
	}
	return &s, true
}

func (e *Errors) checkStr(loc []any, raw any, r StrRule) (string, bool) {
	s, ok := raw.(string)
	if !ok {
		e.Add("string_type", loc, "Input should be a valid string", raw, nil)
		return "", false
	}
	n := utf8.RuneCountInString(s)
	if r.MinLen > 0 && n < r.MinLen {
		e.Add("string_too_short", loc,
			fmt.Sprintf("String should have at least %d character%s", r.MinLen, plural(r.MinLen)),
			s, map[string]any{"min_length": r.MinLen})
		return "", false
	}
	if r.MaxLen > 0 && n > r.MaxLen {
		e.Add("string_too_long", loc,
			fmt.Sprintf("String should have at most %d character%s", r.MaxLen, plural(r.MaxLen)),
			s, map[string]any{"max_length": r.MaxLen})
		return "", false
	}
	if r.After != nil {
		out, err := r.After(s)
		if err != nil {
			e.Add("value_error", loc, "Value error, "+err.Error(), s, map[string]any{"error": map[string]any{}})
			return "", false
		}
		s = out
	}
	return s, true
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// Bool validates a bool field with pydantic's lax coercion.
func (e *Errors) Bool(obj map[string]any, loc []any, name string, f Field) (val *bool, set bool) {
	raw, set := e.lookup(obj, loc, name, f)
	if !set {
		return nil, false
	}
	if raw == nil && f.Nullable {
		return nil, true
	}
	b, ok := e.checkBool(at(loc, name), raw)
	if !ok {
		return nil, true
	}
	return &b, true
}

func (e *Errors) checkBool(loc []any, raw any) (bool, bool) {
	const parsing = "Input should be a valid boolean, unable to interpret input"
	switch v := raw.(type) {
	case bool:
		return v, true
	case string:
		switch strings.ToLower(v) {
		case "1", "on", "t", "true", "y", "yes":
			return true, true
		case "0", "off", "f", "false", "n", "no":
			return false, true
		}
		e.Add("bool_parsing", loc, parsing, raw, nil)
		return false, false
	case json.Number:
		if isJSONInt(v) {
			switch v.String() {
			case "0", "-0":
				return false, true
			case "1":
				return true, true
			}
			e.Add("bool_parsing", loc, parsing, raw, nil)
			return false, false
		}
		f, _ := v.Float64()
		if f == 0 || f == 1 {
			return f == 1, true
		}
	}
	e.Add("bool_type", loc, "Input should be a valid boolean", raw, nil)
	return false, false
}

func isJSONInt(n json.Number) bool { return !strings.ContainsAny(n.String(), ".eE") }

// UUID validates a UUID field.
func (e *Errors) UUID(obj map[string]any, loc []any, name string, f Field) (val *uuid.UUID, set bool) {
	raw, set := e.lookup(obj, loc, name, f)
	if !set {
		return nil, false
	}
	if raw == nil && f.Nullable {
		return nil, true
	}
	s, ok := raw.(string)
	if !ok {
		e.Add("uuid_type", at(loc, name), "UUID input should be a string, bytes or UUID object", raw, nil)
		return nil, true
	}
	id, ok := e.ParseUUID(at(loc, name), s)
	if !ok {
		return nil, true
	}
	return &id, true
}

// ParseUUID validates a UUID string (a path or query parameter, or a body
// field) and records pydantic's uuid_parsing error on failure.
func (e *Errors) ParseUUID(loc []any, s string) (uuid.UUID, bool) {
	id, err := ParseUUIDLikePython(s)
	if err != nil {
		e.Add("uuid_parsing", loc, "Input should be a valid UUID, "+err.Error(), s, map[string]any{"error": err.Error()})
		return uuid.Nil, false
	}
	return id, true
}

// ParseUUIDLikePython accepts what pydantic (the Rust uuid crate) accepts:
// 32 hex digits, the hyphenated form, braces, or a urn:uuid: prefix. Errors
// carry the crate's messages.
func ParseUUIDLikePython(s string) (uuid.UUID, error) {
	var inner string
	switch {
	case len(s) == 32 || len(s) == 36:
		inner = s
	case len(s) == 38 && s[0] == '{' && s[37] == '}':
		inner = s[1:37]
	case len(s) == 45 && strings.HasPrefix(s, "urn:uuid:"):
		inner = s[9:]
	}
	if inner != "" && (len(inner) == 32 || isHyphenated(inner)) {
		if id, err := uuid.Parse(inner); err == nil {
			return id, nil
		}
	}
	return uuid.Nil, uuidError(s)
}

func isHyphenated(s string) bool {
	return len(s) == 36 && s[8] == '-' && s[13] == '-' && s[18] == '-' && s[23] == '-'
}

func uuidError(input string) error {
	body, offset, simple := input, 0, true
	switch {
	case len(input) >= 2 && input[0] == '{' && input[len(input)-1] == '}':
		body, offset, simple = input[1:len(input)-1], 1, false
	case strings.HasPrefix(input, "urn:uuid:"):
		body, offset, simple = input[9:], 9, false
	}
	hyphens := 0
	var bounds [4]int
	for i, r := range body {
		switch {
		case r >= utf8.RuneSelf:
			return fmt.Errorf("invalid character: expected an optional prefix of `urn:uuid:` followed by [0-9a-fA-F-], found `%c` at %d", r, i+offset+1)
		case r == '-':
			if hyphens < 4 {
				bounds[hyphens] = i
			}
			hyphens++
		case !isHex(byte(r)):
			return fmt.Errorf("invalid character: expected an optional prefix of `urn:uuid:` followed by [0-9a-fA-F-], found `%c` at %d", r, i+offset+1)
		}
	}
	if hyphens == 0 && simple {
		return fmt.Errorf("invalid length: expected length 32 for simple format, found %d", len(input))
	}
	if hyphens != 4 {
		return fmt.Errorf("invalid group count: expected 5, found %d", hyphens+1)
	}
	starts := [5]int{0, 9, 14, 19, 24}
	expected := [5]int{8, 4, 4, 4, 12}
	for i := 0; i < 4; i++ {
		if bounds[i] != starts[i+1]-1 {
			return fmt.Errorf("invalid group length in group %d: expected %d, found %d", i, expected[i], bounds[i]-starts[i])
		}
	}
	return fmt.Errorf("invalid group length in group 4: expected 12, found %d", len(body)-starts[4])
}

func isHex(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

// Enum validates a string enum such as UserRole.
func (e *Errors) Enum(obj map[string]any, loc []any, name string, f Field, values ...string) (val *string, set bool) {
	raw, set := e.lookup(obj, loc, name, f)
	if !set {
		return nil, false
	}
	if raw == nil && f.Nullable {
		return nil, true
	}
	if s, ok := raw.(string); ok {
		for _, v := range values {
			if s == v {
				return &s, true
			}
		}
	}
	expected := quoteJoin(values)
	e.Add("enum", at(loc, name), "Input should be "+expected, raw, map[string]any{"expected": expected})
	return nil, true
}

// quoteJoin renders pydantic's expected list: 'a', 'b' or 'c'.
func quoteJoin(values []string) string {
	q := make([]string, len(values))
	for i, v := range values {
		q[i] = "'" + v + "'"
	}
	if len(q) == 1 {
		return q[0]
	}
	return strings.Join(q[:len(q)-1], ", ") + " or " + q[len(q)-1]
}

// Email validates a pydantic EmailStr and returns the normalized address.
func (e *Errors) Email(obj map[string]any, loc []any, name string, f Field) (val *string, set bool) {
	raw, set := e.lookup(obj, loc, name, f)
	if !set {
		return nil, false
	}
	s, ok := raw.(string)
	if !ok {
		e.Add("string_type", at(loc, name), "Input should be a valid string", raw, nil)
		return nil, true
	}
	addr, reason := NormalizeEmail(s)
	if reason != "" {
		e.Add("value_error", at(loc, name), "value is not a valid email address: "+reason, raw,
			map[string]any{"reason": reason})
		return nil, true
	}
	return &addr, true
}

// DateTime validates an Optional[datetime] field. Values without a time
// zone are taken as UTC, which is what the Python backend stores them as.
func (e *Errors) DateTime(obj map[string]any, loc []any, name string, f Field) (val *time.Time, set bool) {
	raw, set := e.lookup(obj, loc, name, f)
	if !set {
		return nil, false
	}
	if raw == nil && f.Nullable {
		return nil, true
	}
	var t time.Time
	var msg string
	switch v := raw.(type) {
	case string:
		t, msg = parsePyDateTime(v)
	case json.Number:
		x, err := v.Float64()
		if err != nil {
			msg = "invalid number"
		} else {
			t = unixToTime(x)
		}
	default:
		e.Add("datetime_type", at(loc, name), "Input should be a valid datetime", raw, nil)
		return nil, true
	}
	if msg != "" {
		e.Add("datetime_from_date_parsing", at(loc, name), "Input should be a valid datetime or date, "+msg, raw,
			map[string]any{"error": msg})
		return nil, true
	}
	return &t, true
}

func unixToTime(x float64) time.Time {
	// pydantic reads values above 2e10 as milliseconds.
	if math.Abs(x) > 2e10 {
		x /= 1000
	}
	sec, frac := math.Modf(x)
	return time.Unix(int64(sec), int64(math.Round(frac*1e6))*1000).UTC()
}

// parsePyDateTime accepts what pydantic's lax datetime parsing accepts:
// YYYY-MM-DD, optionally followed by T/t/space/_ and HH:MM[:SS[.ffffff]]
// and Z or ±HH[:]MM, or a unix timestamp. On failure it returns the message
// pydantic reports, which comes from re-parsing the input as a date.
func parsePyDateTime(s string) (time.Time, string) {
	if f, err := strconv.ParseFloat(s, 64); err == nil && !strings.ContainsAny(s, "eEnNiI") {
		return unixToTime(f), ""
	}
	if t, ok := parseDateTimeStrict(s); ok {
		return t, ""
	}
	return time.Time{}, dateParseError(s)
}

func parseDateTimeStrict(s string) (time.Time, bool) {
	if len(s) < 10 || dateParseError(s[:10]) != "" {
		return time.Time{}, false
	}
	y, _ := strconv.Atoi(s[0:4])
	mo, _ := strconv.Atoi(s[5:7])
	d, _ := strconv.Atoi(s[8:10])
	if len(s) == 10 {
		return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC), true
	}
	switch s[10] {
	case 'T', 't', ' ', '_':
	default:
		return time.Time{}, false
	}
	rest := s[11:]
	num2 := func(p string) (int, bool) {
		if len(p) < 2 || !isDigit(p[0]) || !isDigit(p[1]) {
			return 0, false
		}
		return int(p[0]-'0')*10 + int(p[1]-'0'), true
	}
	hh, ok := num2(rest)
	if !ok || hh > 23 || len(rest) < 5 || rest[2] != ':' {
		return time.Time{}, false
	}
	mm, ok := num2(rest[3:])
	if !ok || mm > 59 {
		return time.Time{}, false
	}
	rest = rest[5:]
	ss, nanos := 0, 0
	if len(rest) > 0 && rest[0] == ':' {
		if ss, ok = num2(rest[1:]); !ok || ss > 59 {
			return time.Time{}, false
		}
		rest = rest[3:]
		if len(rest) > 0 && (rest[0] == '.' || rest[0] == ',') {
			i := 1
			for i < len(rest) && isDigit(rest[i]) {
				i++
			}
			if i == 1 {
				return time.Time{}, false
			}
			digits := rest[1:i]
			if len(digits) > 6 {
				digits = digits[:6] // pydantic truncates to microseconds
			}
			us, _ := strconv.Atoi(digits + strings.Repeat("0", 6-len(digits)))
			nanos = us * 1000
			rest = rest[i:]
		}
	}
	loc := time.UTC
	switch {
	case rest == "":
	case rest == "Z" || rest == "z":
	case rest[0] == '+' || rest[0] == '-':
		tz := strings.Replace(rest[1:], ":", "", 1)
		if len(tz) != 4 {
			return time.Time{}, false
		}
		th, ok1 := num2(tz)
		tm, ok2 := num2(tz[2:])
		if !ok1 || !ok2 || th > 23 || tm > 59 {
			return time.Time{}, false
		}
		off := th*3600 + tm*60
		if rest[0] == '-' {
			off = -off
		}
		loc = time.FixedZone("", off)
	default:
		return time.Time{}, false
	}
	return time.Date(y, time.Month(mo), d, hh, mm, ss, nanos, loc).UTC(), true
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func dateParseError(s string) string {
	if len(s) < 10 {
		return "input is too short"
	}
	for i := 0; i < 4; i++ {
		if !isDigit(s[i]) {
			return "invalid character in year"
		}
	}
	if s[4] != '-' {
		return "invalid date separator, expected `-`"
	}
	if !isDigit(s[5]) || !isDigit(s[6]) {
		return "invalid character in month"
	}
	if s[7] != '-' {
		return "invalid date separator, expected `-`"
	}
	if !isDigit(s[8]) || !isDigit(s[9]) {
		return "invalid character in day"
	}
	y, _ := strconv.Atoi(s[0:4])
	mo, _ := strconv.Atoi(s[5:7])
	d, _ := strconv.Atoi(s[8:10])
	if mo < 1 || mo > 12 {
		return "month value is outside expected range of 1-12"
	}
	if d < 1 || d > daysIn(y, mo) {
		return "day value is outside expected range"
	}
	if len(s) > 10 {
		return "unexpected extra characters at the end of the input"
	}
	return ""
}

func daysIn(y, m int) int {
	return time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// List validates a list field, returning its items.
func (e *Errors) List(obj map[string]any, loc []any, name string, f Field, maxLen int) (items []any, ok bool) {
	raw, set := e.lookup(obj, loc, name, f)
	if !set {
		return nil, false
	}
	items, isList := raw.([]any)
	if !isList {
		e.Add("list_type", at(loc, name), "Input should be a valid list", raw, nil)
		return nil, false
	}
	return items, true
}

// ListTooLong records pydantic's too_long error, which is reported after
// the items themselves are validated.
func (e *Errors) ListTooLong(loc []any, items []any, maxLen int) {
	e.Add("too_long", loc,
		fmt.Sprintf("List should have at most %d item%s after validation, not %d", maxLen, plural(maxLen), len(items)),
		items, map[string]any{"field_type": "List", "max_length": maxLen, "actual_length": len(items)})
}

// NestedObject validates one element of a list of models.
func (e *Errors) NestedObject(loc []any, raw any) (map[string]any, bool) {
	obj, ok := raw.(map[string]any)
	if !ok {
		e.Add("model_attributes_type", loc,
			"Input should be a valid dictionary or object to extract fields from", raw, nil)
	}
	return obj, ok
}

// ---- query parameters ----

// IntRule is an int query parameter with optional Query(ge, le) bounds.
type IntRule struct {
	Default int
	Min     *int
	Max     *int
}

func Bound(n int) *int { return &n }

// QueryInt parses an int query parameter (value is the raw string, or nil
// when absent).
func (e *Errors) QueryInt(name string, raw *string, r IntRule) int {
	if raw == nil {
		return r.Default
	}
	loc := []any{"query", name}
	s := strings.TrimSpace(*raw)
	if i := strings.IndexByte(s, '.'); i >= 0 && strings.Trim(s[i+1:], "0") == "" && i > 0 {
		s = s[:i]
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		e.Add("int_parsing", loc, "Input should be a valid integer, unable to parse string as an integer", *raw, nil)
		return r.Default
	}
	if r.Min != nil && n < *r.Min {
		e.Add("greater_than_equal", loc, fmt.Sprintf("Input should be greater than or equal to %d", *r.Min), *raw,
			map[string]any{"ge": *r.Min})
		return r.Default
	}
	if r.Max != nil && n > *r.Max {
		e.Add("less_than_equal", loc, fmt.Sprintf("Input should be less than or equal to %d", *r.Max), *raw,
			map[string]any{"le": *r.Max})
		return r.Default
	}
	return n
}
