package utils

import (
	"regexp"
	"testing"
)

// TestNewCodes: setup codes are XXXX-XXXX-XXXX in Crockford base32 and
// temporary passwords xxxx-xxxx-xxxx without look-alike characters; both
// are random, so many draws must not repeat.
func TestNewCodes(t *testing.T) {
	cases := []struct {
		name  string
		make  func() (string, error)
		shape *regexp.Regexp
		draws int
	}{
		{"setup code", NewSetupCode,
			regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}$`), 50},
		{"temporary password", NewTemporaryPassword,
			regexp.MustCompile(`^[a-hjkmnp-z2-9]{4}-[a-hjkmnp-z2-9]{4}-[a-hjkmnp-z2-9]{4}$`), 50},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			seen := map[string]bool{}
			for range c.draws {
				code, err := c.make()
				if err != nil {
					t.Fatal(err)
				}
				if !c.shape.MatchString(code) {
					t.Fatalf("%q has the wrong shape", code)
				}
				seen[code] = true
			}
			if len(seen) < c.draws {
				t.Fatalf("codes repeat: %d distinct of %d", len(seen), c.draws)
			}
		})
	}
}

func TestSetupCodesMatch(t *testing.T) {
	cases := []struct {
		name, want, got string
		ok              bool
	}{
		{"exact", "ABCD-EFGH-JK12", "ABCD-EFGH-JK12", true},
		{"lower case with spaces", "ABCD-EFGH-JK12", "abcd efgh jk12", true},
		{"no dashes, padded", "ABCD-EFGH-JK12", " abcdefghjk12 ", true},
		{"one character off", "ABCD-EFGH-JK12", "ABCD-EFGH-JK13", false},
		{"empty guess", "ABCD-EFGH-JK12", "", false},
		// An empty configured code must never match an empty guess.
		{"empty code, empty guess", "", "", false},
		{"blank code, empty guess", " - ", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := SetupCodesMatch(c.want, c.got); got != c.ok {
				t.Fatalf("SetupCodesMatch(%q, %q) = %v, want %v", c.want, c.got, got, c.ok)
			}
		})
	}
}
