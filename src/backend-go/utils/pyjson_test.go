package utils

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestTimesSerializeLikePython(t *testing.T) {
	whole := time.Date(2026, 12, 7, 16, 0, 0, 999, time.FixedZone("WIB", 7*3600))
	micro := whole.Add(288237 * time.Microsecond)
	for _, c := range []struct {
		name string
		got  any
		want string
	}{
		{"response model", PyTime{micro}, `"2026-12-07T09:00:00.288237Z"`},
		{"whole second", PyTime{whole}, `"2026-12-07T09:00:00Z"`},
		{"plain dict", IsoTime{micro}, `"2026-12-07T09:00:00.288237+00:00"`},
		{"pointer", PyTimePtr(&whole), `"2026-12-07T09:00:00Z"`},
		{"plain dict pointer", IsoTimePtr(&whole), `"2026-12-07T09:00:00+00:00"`},
		{"no time", PyTimePtr(nil), `null`},
		{"no time in a plain dict", IsoTimePtr(nil), `null`},
		{"not a number", PyFloat(math.NaN()), `null`},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, err := json.Marshal(c.got)
			if err != nil || string(b) != c.want {
				t.Fatalf("got %s, %v; want %s", b, err, c.want)
			}
			if s, ok := c.got.(interface{ String() string }); ok && c.want != "null" && s.String() != c.want {
				t.Fatalf("String() = %s", s.String())
			}
		})
	}
}

func TestPyReprList(t *testing.T) {
	for _, c := range []struct {
		name string
		in   []string
		want string
	}{
		{"words", []string{"illegal", "exploit"}, `['illegal', 'exploit']`},
		{"empty", nil, `[]`},
		{"a single quote turns the quotes", []string{"it's"}, `["it's"]`},
		{"both quotes", []string{`it's "x"`}, `['it\'s "x"']`},
		{"escapes", []string{"a\\b\n\r\t\x01\x7f"}, `['a\\b\n\r\t\x01\x7f']`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := PyReprList(c.in); got != c.want {
				t.Fatalf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestParsePythonJSON(t *testing.T) {
	num := func(s string) json.Number { return json.Number(s) }
	for _, c := range []struct {
		name, in string
		want     any
		err      string
	}{
		{"every escape", `"\"\\\/\b\f\n\r\t\u00E9\u00e9"`, "\"\\/\b\f\n\r\téé", ""},
		{"a surrogate pair", `"\ud83d\ude00"`, "😀", ""},
		{"false, null and true", `[false, null, true]`, []any{false, nil, true}, ""},
		{"numbers", `[-12, 0, 1.25, 1e5, 2E-3, 7]`, []any{num("-12"), num("0"), num("1.25"), num("1e5"), num("2E-3"), num("7")}, ""},
		{"empty object and array", `[{}, []]`, []any{map[string]any{}, []any{}}, ""},
		{"an exponent without digits", `1e+`, nil, "Extra data: line 1 column 2 (char 1)"},
		{"a lone minus", `-`, nil, "Expecting value: line 1 column 1 (char 0)"},
		{"a minus and a letter", `-a`, nil, "Expecting value: line 1 column 1 (char 0)"},
		{"half a word", `fals`, nil, "Expecting value: line 1 column 1 (char 0)"},
		{"a wrong word", `trux`, nil, "Expecting value: line 1 column 1 (char 0)"},
		{"a control character in a string", "\"a\nb\"", nil, "Invalid control character at: line 1 column 3 (char 2)"},
		{"a string ending in a backslash", `"a\`, nil, "Unterminated string starting at: line 1 column 1 (char 0)"},
		{"an unknown escape", `"\x"`, nil, "Invalid \\escape: line 1 column 2 (char 1)"},
		{"a short unicode escape", `"\u12"`, nil, "Invalid \\uXXXX escape: line 1 column 3 (char 2)"},
		{"a unicode escape that is not hex", `"\u12zz"`, nil, "Invalid \\uXXXX escape: line 1 column 3 (char 2)"},
		{"an array without a comma", `[1 2]`, nil, "Expecting ',' delimiter: line 1 column 4 (char 3)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParsePythonJSON(c.in)
			text := ""
			if err != nil {
				text = err.Error()
			}
			if text != c.err || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %#v, %q; want %#v, %q", got, text, c.want, c.err)
			}
		})
	}
}

func TestDecodeBodyContentTypes(t *testing.T) {
	for _, c := range []struct {
		name, contentType, body string
		want                    any
		status                  int
	}{
		{"no content type is JSON", "", `[]`, []any{}, 0},
		{"a JSON suffix", "application/problem+json", `[]`, []any{}, 0},
		{"a byte order mark", "application/json", "\uFEFF[]", []any{}, 0},
		{"a broken content type is text", "application/json; =", `[]`, `[]`, 0},
		{"not UTF-8", "application/json", "\"\xff\"", nil, 400},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := DecodeBody(c.contentType, []byte(c.body))
			if he, ok := err.(*HTTPError); (ok && he.Status != c.status) || (!ok && c.status != 0) || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %#v, %v", got, err)
			}
		})
	}
}

func TestPyTruthy(t *testing.T) {
	for _, c := range []struct {
		name string
		v    any
		want bool
	}{
		{"null", nil, false}, {"false", false, false}, {"true", true, true},
		{"zero", json.Number("0.0"), false}, {"a number", json.Number("-1"), true}, {"a number too large", json.Number("1e999"), true},
		{"empty text", "", false}, {"text", "x", true},
		{"empty list", []any{}, false}, {"list", []any{nil}, true},
		{"empty object", map[string]any{}, false}, {"object", map[string]any{"a": nil}, true},
		{"anything else", 0, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := PyTruthy(c.v); got != c.want {
				t.Fatalf("PyTruthy(%#v) = %v", c.v, got)
			}
		})
	}
}
