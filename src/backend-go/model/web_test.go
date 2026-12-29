package model

import (
	"reflect"
	"testing"
)

// The domain lists (text[]) and a reply's sources (jsonb) round-trip
// through their column values.
func TestTextArray(t *testing.T) {
	cases := []struct {
		name string
		in   TextArray
		lit  string
	}{
		{"empty", TextArray{}, "{}"},
		{"domains", TextArray{"example.com", "a.org"}, `{"example.com","a.org"}`},
		{"quotes and commas", TextArray{`a"b`, "c,d", `e\f`}, `{"a\"b","c,d","e\\f"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, err := c.in.Value()
			if err != nil || v != c.lit {
				t.Fatalf("Value = %v, %v", v, err)
			}
			var back TextArray
			if err := back.Scan([]byte(c.lit)); err != nil || !reflect.DeepEqual(back, c.in) {
				t.Fatalf("Scan = %v, %v", back, err)
			}
		})
	}
	scans := []struct {
		name string
		raw  any
		want TextArray
		bad  bool
	}{
		{"unquoted", "{a.com,b.com}", TextArray{"a.com", "b.com"}, false},
		{"null element dropped", "{a.com,NULL}", TextArray{"a.com"}, false},
		{"null column", nil, nil, false},
		{"not an array", "a.com", nil, true},
		{"unterminated", `{"a`, nil, true},
		{"an element that does not end", `{"a}`, nil, true},
		{"a number", 5, nil, true},
	}
	for _, c := range scans {
		t.Run("scan "+c.name, func(t *testing.T) {
			var got TextArray
			err := got.Scan(c.raw)
			if (err != nil) != c.bad || (!c.bad && !reflect.DeepEqual(got, c.want)) {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	}
}

func TestSources(t *testing.T) {
	cases := []struct {
		name string
		in   Sources
		want any
	}{
		{"none is NULL", nil, nil},
		{"list", Sources{{Kind: SourceFetch, Title: "T", URL: "https://a.org"}}, `[{"kind":"fetch","title":"T","url":"https://a.org"}]`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, err := c.in.Value()
			if err != nil || v != c.want {
				t.Fatalf("Value = %v, %v", v, err)
			}
			var back Sources
			if err := back.Scan(v); err != nil || !reflect.DeepEqual(back, c.in) {
				t.Fatalf("Scan = %v, %v", back, err)
			}
		})
	}
}
