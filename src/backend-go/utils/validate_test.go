package utils

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeEmailMatchesPydantic(t *testing.T) {
	raw, err := os.ReadFile("testdata/email_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases [][]any
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		input, ok := c[0].(string), c[1].(bool)
		t.Run(fmt.Sprintf("%d %q", i, input), func(t *testing.T) {
			got, reason := NormalizeEmail(input)
			if ok {
				if reason != "" || got != c[2].(string) {
					t.Fatalf("got (%q, %q), want %q", got, reason, c[2])
				}
				return
			}
			want := strings.TrimPrefix(c[3].(string), "value is not a valid email address: ")
			if reason != want {
				t.Fatalf("got reason %q, want %q", reason, want)
			}
		})
	}
}

// pydanticCases are captured from the Python backend's pydantic version;
// see testdata/pydantic_cases.json.
func loadPydanticCases(t *testing.T) map[string][]json.RawMessage {
	raw, err := os.ReadFile("testdata/pydantic_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string][]json.RawMessage
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

// roundTrip turns Go values into the generic JSON shape for comparison.
func roundTrip(t *testing.T, v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func decodeCase(t *testing.T, raw json.RawMessage) (input any, want any) {
	var pair []json.RawMessage
	if err := json.Unmarshal(raw, &pair); err != nil {
		t.Fatal(err)
	}
	in, err := DecodeBody("application/json", pair[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(pair[1], &want); err != nil {
		t.Fatal(err)
	}
	return in, want
}

func errorsOf(t *testing.T, e *Errors, field string) any {
	var ve *ValidationError
	err := e.Err()
	if err == nil {
		return nil
	}
	ve = err.(*ValidationError)
	for i := range ve.Errors {
		ve.Errors[i].Loc = append([]any{field}, ve.Errors[i].Loc...)
	}
	return roundTrip(t, ve.Errors)
}

func TestDateTimeMatchesPydantic(t *testing.T) {
	for i, raw := range loadPydanticCases(t)["dt"] {
		t.Run(fmt.Sprintf("%d %s", i, raw), func(t *testing.T) { checkDateTimeCase(t, raw) })
	}
}

func checkDateTimeCase(t *testing.T, raw json.RawMessage) {
	{
		input, want := decodeCase(t, raw)
		var e Errors
		got, _ := e.DateTime(map[string]any{"d": input}, nil, "d", Field{Optional: true, Nullable: true})
		wantList, isList := want.([]any)
		if isList && len(wantList) == 2 && wantList[0] == "OK" {
			if e.Len() != 0 {
				t.Fatalf("%v: unexpected error %v", input, errorsOf(t, &e, "x"))
			}
			wantStr := wantList[1].(map[string]any)["d"].(string)
			// Naive values are stored as UTC; compare the instant.
			if !strings.HasSuffix(wantStr, "Z") && !strings.Contains(wantStr[10:], "+") {
				wantStr += "Z"
			}
			wantT, ok := parseDateTimeStrict(wantStr)
			if !ok || !got.Equal(wantT) {
				t.Fatalf("%v: got %v, want %s", input, got, wantStr)
			}
			return
		}
		var ve *ValidationError
		if err := e.Err(); err != nil {
			ve = err.(*ValidationError)
		}
		if ve == nil {
			t.Fatalf("%v: expected an error", input)
		}
		gotErr := roundTrip(t, ve.Errors)
		for _, x := range gotErr.([]any) {
			x.(map[string]any)["loc"] = []any{"d"}
		}
		if !reflect.DeepEqual(gotErr, want) {
			t.Fatalf("%v:\n got  %v\n want %v", input, gotErr, want)
		}
	}
}

// UUID and bool fields validate like pydantic (testdata/pydantic_cases.json).
func TestScalarsMatchPydantic(t *testing.T) {
	cases := []struct {
		name, set, field string
		parse            func(e *Errors, obj map[string]any) any
	}{
		{"uuid", "uuid", "u", func(e *Errors, obj map[string]any) any {
			got, _ := e.UUID(obj, nil, "u", Field{})
			if got == nil {
				return nil
			}
			return got.String()
		}},
		{"bool", "bool", "b", func(e *Errors, obj map[string]any) any {
			got, _ := e.Bool(obj, nil, "b", Field{Optional: true})
			if got == nil {
				return nil
			}
			return *got
		}},
	}
	all := loadPydanticCases(t)
	for _, c := range cases {
		for i, raw := range all[c.set] {
			t.Run(fmt.Sprintf("%s %d %s", c.name, i, raw), func(t *testing.T) {
				input, want := decodeCase(t, raw)
				var e Errors
				got := c.parse(&e, map[string]any{c.field: input})
				if wl, ok := want.([]any); ok && len(wl) == 2 && wl[0] == "OK" {
					if e.Len() != 0 || got != wl[1].(map[string]any)[c.field] {
						t.Fatalf("got %v %v", got, errorsOf(t, &e, "x"))
					}
					return
				}
				gotErr := roundTrip(t, e.Err().(*ValidationError).Errors)
				if !reflect.DeepEqual(gotErr, want) {
					t.Fatalf("\n got  %v\n want %v", gotErr, want)
				}
			})
		}
	}
}

// Captured from the Python backend: POST /auth/login with each body.
func TestDecodeBodyMatchesPythonJSONErrors(t *testing.T) {
	cases := []struct {
		body string
		pos  int
		msg  string
	}{
		{"not json", 0, "Expecting value"},
		{"{", 1, "Expecting property name enclosed in double quotes"},
		{`{"a":}`, 5, "Expecting value"},
		{"[1,]", 3, "Expecting value"},
		{`{"a" 1}`, 5, "Expecting ':' delimiter"},
		{"{'a':1}", 1, "Expecting property name enclosed in double quotes"},
		{"1 2", 2, "Extra data"},
		{"  ", 2, "Expecting value"},
		{"nul", 0, "Expecting value"},
		{`{"a":1,}`, 7, "Expecting property name enclosed in double quotes"},
		{`"abc`, 0, "Unterminated string starting at"},
		{"tru", 0, "Expecting value"},
		{`{"é":"x"`, 8, "Expecting ',' delimiter"},
		{`{"email": "x@y.com", "password": "12345678"} x`, 45, "Extra data"},
	}
	for _, c := range cases {
		t.Run(c.body, func(t *testing.T) {
			_, err := DecodeBody("application/json", []byte(c.body))
			ve, ok := err.(*ValidationError)
			if !ok {
				t.Fatalf("got %v, want json_invalid", err)
			}
			d := ve.Errors[0]
			if d.Loc[1] != c.pos || d.Ctx["error"] != c.msg {
				t.Fatalf("got (%v, %v), want (%d, %q)", d.Loc[1], d.Ctx["error"], c.pos, c.msg)
			}
		})
	}
}

func TestDecodeBodyAccepts(t *testing.T) {
	cases := []struct {
		name, contentType string
		body              []byte
		want              any
	}{
		{"JSON with charset, every value type", "application/json; charset=utf-8",
			[]byte(` {"a": [1, 2.5, "x\u00e9\n", null, true]} `), map[string]any{"a": []any{1.0, 2.5, "xé\n", nil, true}}},
		{"other content type stays raw text", "text/plain", []byte(`{"a":1}`), `{"a":1}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, err := DecodeBody(c.contentType, c.body)
			if err != nil {
				t.Fatal(err)
			}
			if got := roundTrip(t, v); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("decoded %v, want %v", got, c.want)
			}
		})
	}
	t.Run("empty body is Missing", func(t *testing.T) {
		if v, _ := DecodeBody("", nil); v != Missing {
			t.Fatalf("got %v", v)
		}
	})
}

func TestPydanticListAndNestedModelErrors(t *testing.T) {
	cases := loadPydanticCases(t)["msgs"]
	inputs := []any{
		map[string]any{"messages": json.Number("5")},
		map[string]any{"messages": []any{json.Number("5")}},
		map[string]any{"messages": []any{map[string]any{"role": json.Number("1")}}},
		map[string]any{"messages": []any{map[string]any{"role": "user", "content": ""}}},
	}
	names := []string{"not a list", "item not an object", "role not a string", "empty content"}
	for i, in := range inputs {
		t.Run(names[i], func(t *testing.T) {
			var e Errors
			validateMessagesForTest(&e, in.(map[string]any))
			var want any
			if err := json.Unmarshal(cases[i], &want); err != nil {
				t.Fatal(err)
			}
			got := roundTrip(t, e.Err().(*ValidationError).Errors)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("\n got  %v\n want %v", got, want)
			}
		})
	}
}

// validateMessagesForTest mirrors the chat request's messages rule.
func validateMessagesForTest(e *Errors, obj map[string]any) {
	items, ok := e.List(obj, nil, "messages", Field{}, 200)
	if !ok {
		return
	}
	for i, it := range items {
		m, ok := e.NestedObject([]any{"messages", i}, it)
		if !ok {
			continue
		}
		loc := []any{"messages", i}
		e.Str(m, loc, "role", StrRule{})
		e.Str(m, loc, "content", StrRule{MinLen: 1, MaxLen: 8000})
	}
	if len(items) > 200 {
		e.ListTooLong([]any{"messages"}, items, 200)
	}
}

func TestPyFloat(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{126, "126.0"}, {0, "0.0"}, {26.5, "26.5"}, {1e16, "1e+16"}, {0.00001, "1e-05"}, {1234567.0, "1234567.0"}, {-3, "-3.0"},
	}
	for _, c := range cases {
		t.Run(c.want, func(t *testing.T) {
			if b, _ := PyFloat(c.in).MarshalJSON(); string(b) != c.want {
				t.Fatalf("PyFloat(%v) = %s", c.in, b)
			}
		})
	}
}

// PyRound rounds half to even on the binary value, like Python's round().
func TestPyRound(t *testing.T) {
	cases := []struct {
		x    float64
		n    int
		want float64
	}{
		{0.125, 2, 0.12}, {0.375, 2, 0.38}, {2.675, 2, 2.67}, {33.33333, 1, 33.3}, {66.66666, 1, 66.7}, {12.5, 0, 12},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%v to %d", c.x, c.n), func(t *testing.T) {
			if got := PyRound(c.x, c.n); got != c.want {
				t.Fatalf("PyRound(%v, %d) = %v, want %v", c.x, c.n, got, c.want)
			}
		})
	}
}
