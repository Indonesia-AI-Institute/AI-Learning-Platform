package utils

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// Each field rule on every kind of value: the value it gives, whether the
// key was set (pydantic's exclude_unset), and the type and message of the
// error it records.
func TestFields(t *testing.T) {
	num := func(s string) json.Number { return json.Number(s) }
	const (
		uuidText = "00000000-0000-0000-0000-00000000000a"
		boolText = "Input should be a valid boolean, unable to interpret input"
	)
	str := func(r StrRule) func(*Errors, map[string]any) (any, bool) {
		return func(e *Errors, o map[string]any) (any, bool) { v, set := e.Str(o, nil, "x", r); return deref(v), set }
	}
	boolean := func(f Field) func(*Errors, map[string]any) (any, bool) {
		return func(e *Errors, o map[string]any) (any, bool) { v, set := e.Bool(o, nil, "x", f); return deref(v), set }
	}
	id := func(f Field) func(*Errors, map[string]any) (any, bool) {
		return func(e *Errors, o map[string]any) (any, bool) {
			v, set := e.UUID(o, nil, "x", f)
			if v == nil {
				return nil, set
			}
			return v.String(), set
		}
	}
	enum := func(f Field, values ...string) func(*Errors, map[string]any) (any, bool) {
		return func(e *Errors, o map[string]any) (any, bool) {
			v, set := e.Enum(o, nil, "x", f, values...)
			return deref(v), set
		}
	}
	email := func(e *Errors, o map[string]any) (any, bool) {
		v, set := e.Email(o, nil, "x", Field{})
		return deref(v), set
	}
	when := func(f Field) func(*Errors, map[string]any) (any, bool) {
		return func(e *Errors, o map[string]any) (any, bool) {
			v, set := e.DateTime(o, nil, "x", f)
			if v == nil {
				return nil, set
			}
			return PyTime{*v}.String(), set
		}
	}
	upper := StrRule{MinLen: 1, MaxLen: 3, After: func(s string) (string, error) {
		if s == "bad" {
			return "", errors.New("not this one")
		}
		return strings.ToUpper(s), nil
	}}
	const dateMsg = "Input should be a valid datetime or date, "
	null := Field{Nullable: true}
	type obj = map[string]any
	for _, c := range []struct {
		name  string
		parse func(*Errors, map[string]any) (any, bool)
		in    map[string]any
		want  any
		set   bool
		err   string // "type: message"
	}{
		{"text", str(upper), obj{"x": "abc"}, "ABC", true, ""},
		{"text missing", str(upper), obj{}, nil, false, "missing: Field required"},
		{"text optional", str(StrRule{Field: Field{Optional: true}}), obj{}, nil, false, ""},
		{"text null", str(StrRule{Field: null}), obj{"x": nil}, nil, true, ""},
		{"text too short", str(upper), obj{"x": ""}, nil, true, "string_too_short: String should have at least 1 character"},
		{"text too long", str(upper), obj{"x": "éééé"}, nil, true, "string_too_long: String should have at most 3 characters"},
		{"text refused by its rule", str(upper), obj{"x": "bad"}, nil, true, "value_error: Value error, not this one"},

		{"bool", boolean(Field{}), obj{"x": true}, true, true, ""},
		{"bool from text", boolean(Field{}), obj{"x": "Yes"}, true, true, ""},
		{"bool from off", boolean(Field{}), obj{"x": "off"}, false, true, ""},
		{"bool from other text", boolean(Field{}), obj{"x": "maybe"}, nil, true, "bool_parsing: " + boolText},
		{"bool from 1", boolean(Field{}), obj{"x": num("1")}, true, true, ""},
		{"bool from 0", boolean(Field{}), obj{"x": num("0")}, false, true, ""},
		{"bool from 2", boolean(Field{}), obj{"x": num("2")}, nil, true, "bool_parsing: " + boolText},
		{"bool from 1.0", boolean(Field{}), obj{"x": num("1.0")}, true, true, ""},
		{"bool from 1.5", boolean(Field{}), obj{"x": num("1.5")}, nil, true, "bool_type: Input should be a valid boolean"},
		{"bool null", boolean(null), obj{"x": nil}, nil, true, ""},
		{"bool missing", boolean(Field{}), obj{}, nil, false, "missing: Field required"},

		{"uuid", id(Field{}), obj{"x": uuidText}, uuidText, true, ""},
		{"uuid as a urn", id(Field{}), obj{"x": "urn:uuid:" + uuidText}, uuidText, true, ""},
		{"uuid in braces", id(Field{}), obj{"x": "{" + uuidText + "}"}, uuidText, true, ""},
		{"uuid null", id(null), obj{"x": nil}, nil, true, ""},
		{"uuid missing", id(Field{}), obj{}, nil, false, "missing: Field required"},
		{"uuid from a number", id(Field{}), obj{"x": num("5")}, nil, true, "uuid_type: UUID input should be a string, bytes or UUID object"},
		{"uuid in braces, too short", id(Field{}), obj{"x": "{12}"}, nil, true,
			"uuid_parsing: Input should be a valid UUID, invalid group count: expected 5, found 1"},
		{"uuid urn with a letter", id(Field{}), obj{"x": "urn:uuid:z"}, nil, true,
			"uuid_parsing: Input should be a valid UUID, invalid character: expected an optional prefix of `urn:uuid:` followed by [0-9a-fA-F-], found `z` at 10"},
		{"uuid with an accent", id(Field{}), obj{"x": "é"}, nil, true,
			"uuid_parsing: Input should be a valid UUID, invalid character: expected an optional prefix of `urn:uuid:` followed by [0-9a-fA-F-], found `é` at 1"},
		{"uuid with a short group", id(Field{}), obj{"x": "0000000-0000-0000-0000-000000000000"}, nil, true,
			"uuid_parsing: Input should be a valid UUID, invalid group length in group 0: expected 8, found 7"},
		{"uuid with a short last group", id(Field{}), obj{"x": "00000000-0000-0000-0000-00000000000"}, nil, true,
			"uuid_parsing: Input should be a valid UUID, invalid group length in group 4: expected 12, found 11"},

		{"enum", enum(Field{}, "a", "b"), obj{"x": "b"}, "b", true, ""},
		{"enum null", enum(null, "a"), obj{"x": nil}, nil, true, ""},
		{"enum missing", enum(Field{}, "a"), obj{}, nil, false, "missing: Field required"},
		{"enum with one value", enum(Field{}, "a"), obj{"x": "c"}, nil, true, "enum: Input should be 'a'"},
		{"enum with three values", enum(Field{}, "a", "b", "c"), obj{"x": num("1")}, nil, true, "enum: Input should be 'a', 'b' or 'c'"},

		{"email", email, obj{"x": "Ani@School.id"}, "Ani@school.id", true, ""},
		{"email missing", email, obj{}, nil, false, "missing: Field required"},
		{"email from a number", email, obj{"x": num("1")}, nil, true, "string_type: Input should be a valid string"},
		{"email without an at", email, obj{"x": "ani"}, nil, true, "value_error: value is not a valid email address: An email address must have an @-sign."},

		{"time with an offset", when(Field{}), obj{"x": "2026-12-07T16:00:01.1234567+07:00"}, `"2026-12-07T09:00:01.123456Z"`, true, ""},
		{"time west of UTC", when(Field{}), obj{"x": "2026-12-07 01:00-0800"}, `"2026-12-07T09:00:00Z"`, true, ""},
		{"time in UTC", when(Field{}), obj{"x": "2026-12-07t09:00:00z"}, `"2026-12-07T09:00:00Z"`, true, ""},
		{"a date", when(Field{}), obj{"x": "2026-12-07"}, `"2026-12-07T00:00:00Z"`, true, ""},
		{"unix seconds", when(Field{}), obj{"x": num("1.5")}, `"1970-01-01T00:00:01.500000Z"`, true, ""},
		{"unix milliseconds as text", when(Field{}), obj{"x": "1800000000000"}, `"2027-01-15T08:00:00Z"`, true, ""},
		{"time null", when(null), obj{"x": nil}, nil, true, ""},
		{"time missing", when(Field{}), obj{}, nil, false, "missing: Field required"},
		{"time from a list", when(Field{}), obj{"x": []any{}}, nil, true, "datetime_type: Input should be a valid datetime"},
		{"a number too large", when(Field{}), obj{"x": num("1e999")}, nil, true, "datetime_from_date_parsing: " + dateMsg + "invalid number"},
		{"too short", when(Field{}), obj{"x": "2026"}, `"1970-01-01T00:33:46Z"`, true, ""},
		{"short text", when(Field{}), obj{"x": "today"}, nil, true, "datetime_from_date_parsing: " + dateMsg + "input is too short"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var e Errors
			got, set := c.parse(&e, c.in)
			if got != c.want || set != c.set || firstError(&e) != c.err {
				t.Fatalf("got %v, set %v, %q; want %v, %v, %q", got, set, firstError(&e), c.want, c.set, c.err)
			}
		})
	}
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func firstError(e *Errors) string {
	if e.Len() == 0 {
		return ""
	}
	return e.list[0].Type + ": " + e.list[0].Msg
}

// A time pydantic refuses is reported by what is wrong with its date, or as
// extra characters when the date is right.
func TestTimesRefused(t *testing.T) {
	const extra = "unexpected extra characters at the end of the input"
	for _, c := range []struct{ in, want string }{
		{"20x6-12-07", "invalid character in year"},
		{"2026/12-07", "invalid date separator, expected `-`"},
		{"2026-1x-07", "invalid character in month"},
		{"2026-12/07", "invalid date separator, expected `-`"},
		{"2026-12-0x", "invalid character in day"},
		{"2026-13-07", "month value is outside expected range of 1-12"},
		{"2026-02-30", "day value is outside expected range"},
		{"2026-12-07X09:00", extra}, {"2026-12-07T", extra}, {"2026-12-07T24:00", extra}, {"2026-12-07T09:60", extra},
		{"2026-12-07T09:00:60", extra}, {"2026-12-07T09:00:00.", extra}, {"2026-12-07T09:00+7", extra},
		{"2026-12-07T09:00+24:00", extra}, {"2026-12-07T09:00 WIB", extra},
	} {
		t.Run(c.in, func(t *testing.T) {
			if _, got := parsePyDateTime(c.in); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestBodyAndLists(t *testing.T) {
	const model = "model_attributes_type: Input should be a valid dictionary or object to extract fields from"
	for _, c := range []struct {
		name string
		do   func(e *Errors) any
		want any
		err  string
	}{
		{"an object", func(e *Errors) any { o, ok := e.BodyObject(map[string]any{"a": 1}); return ok && len(o) == 1 }, true, ""},
		{"no body", func(e *Errors) any { _, ok := e.BodyObject(Missing); return ok }, false, "missing: Field required"},
		{"not an object", func(e *Errors) any { _, ok := e.BodyObject("x"); return ok }, false, model},
		{"a list missing", func(e *Errors) any { _, ok := e.List(map[string]any{}, nil, "x", Field{}, 1); return ok }, false, "missing: Field required"},
		{"a list too long", func(e *Errors) any { e.ListTooLong([]any{"x"}, []any{1, 2}, 1); return nil }, nil,
			"too_long: List should have at most 1 item after validation, not 2"},
		{"no error is nil", func(e *Errors) any { return e.Err() == nil }, true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			var e Errors
			if got := c.do(&e); got != c.want || firstError(&e) != c.err {
				t.Fatalf("got %v, %q; want %v, %q", got, firstError(&e), c.want, c.err)
			}
		})
	}
}

func TestQueryInt(t *testing.T) {
	rule := IntRule{Default: 20, Min: Bound(1), Max: Bound(100)}
	text := func(s string) *string { return &s }
	for _, c := range []struct {
		name string
		raw  *string
		want int
		err  string
	}{
		{"absent", nil, 20, ""},
		{"a number", text(" 7 "), 7, ""},
		{"a whole decimal", text("7.00"), 7, ""},
		{"not whole", text("7.5"), 20, "int_parsing: Input should be a valid integer, unable to parse string as an integer"},
		{"too small", text("0"), 20, "greater_than_equal: Input should be greater than or equal to 1"},
		{"too large", text("101"), 20, "less_than_equal: Input should be less than or equal to 100"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var e Errors
			if got := e.QueryInt("limit", c.raw, rule); got != c.want || firstError(&e) != c.err {
				t.Fatalf("got %d, %q; want %d, %q", got, firstError(&e), c.want, c.err)
			}
		})
	}
}

// Rarer addresses than testdata/email_cases.json holds.
func TestNormalizeEmailEdges(t *testing.T) {
	many := func(s string, n int) string { return strings.Repeat(s, n) }
	label := many("a", 60)
	long := func(labels int) string { return strings.TrimSuffix(many(label+".", labels), ".") }
	for _, c := range []struct{ name, in, want, err string }{
		{"far too long", many("a", 2049), "", "Length must not exceed 2048 characters"},
		{"an accent is composed", "cafe\u0301@x.com", "café@x.com", ""},
		{"a sign that becomes a semicolon", "a\u037e@x.com", "", "After Unicode normalization: The email address contains invalid characters before the @-sign: ';'."},
		{"a shared mailbox is lower case", "INFO@x.com", "info@x.com", ""},
		{"a full-width at-sign", "a＠x.com", "", `The email address has the "full-width" at-sign (@) character instead of a regular at-sign.`},
		{"a small at-sign", "a﹫x.com", "", `The email address has the "small commercial at" character instead of a regular at-sign.`},
		{"an escape in quotes", `"a\"b"@x.com`, "", "Quoting the part before the @-sign is not allowed here."},
		{"text after the quotes", `"a" \@x.com`, "", `Extra character(s) found after close quote: SPACE, "\"`},
		{"an invisible character", "a\u200bb@x.com", "", "ZERO WIDTH SPACE"},
		{"an invisible character in the domain", "a@x\u200b.com", "", "ZERO WIDTH SPACE"},
		{"a tag character", "a\U000E0001b@x.com", "", "U+000E0001"},
		{"a control character by number", "a\x01b@x.com", "", "The email address contains invalid characters before the @-sign: U+0001."},
		{"a domain sign that becomes a semicolon", "a@x\u037e.com", "", "The part after the @-sign contains invalid characters after Unicode normalization: ';'."},
		{"two letters and two dashes", "a@ab--c.com", "", "An email address cannot have two letters followed by two dashes immediately after the @-sign or after a period, except Punycode."},
		{"a domain ending in a hyphen", "a@x.com-", "", "An email address cannot end with a hyphen."},
		{"a domain IDNA refuses", "a@\u0301x.com", "", "The part after the @-sign is invalid (idna: invalid label"},
		{"a label that maps to nothing", "a@x.\ufe0f.com", "", "The email address contains invalid characters after the @-sign after IDNA encoding."},
		{"a domain too long", "a@" + long(5), "", "The email address is too long after the @-sign (51 characters too many)."},
		{"a domain too long once encoded", "a@" + strings.TrimSuffix(many(many("é", 50)+".", 5), ".") + ".com", "", "after IDNA encoding)."},
		{"punycode that decodes to nothing valid", "a@xn--0.com", "", "The part after the @-sign is not valid IDNA ("},
		{"an address too long", many("a", 200) + "@" + long(1) + ".com", "", "The email address is too long (11 characters too many)."},
		{"an address too long once encoded", many("a", 60) + "@" + strings.TrimSuffix(many(many("é", 45)+".", 4), ".") + ".com", "",
			"The email address is too long (when converted to IDNA ASCII)."},
		{"an international address too long", many("é", 250) + "@x.com", "", "The email address is too long (2 characters too many)."},
		{"an international address with too many bytes", many("é", 150) + "@x.com", "", "The email address is too long (when encoded in bytes)."},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, reason := NormalizeEmail(c.in)
			if got != c.want || (c.err == "") != (reason == "") || !strings.HasSuffix(reason, c.err) && !strings.HasPrefix(reason, c.err) {
				t.Fatalf("got %q, %q; want %q, %q", got, reason, c.want, c.err)
			}
		})
	}
}
