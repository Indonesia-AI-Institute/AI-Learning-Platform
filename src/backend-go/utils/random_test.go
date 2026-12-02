package utils

import (
	"regexp"
	"testing"
)

func TestSetupCodeShape(t *testing.T) {
	re := regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}$`)
	seen := map[string]bool{}
	for range 50 {
		code, err := NewSetupCode()
		if err != nil {
			t.Fatal(err)
		}
		if !re.MatchString(code) {
			t.Fatalf("setup code %q is not XXXX-XXXX-XXXX in Crockford base32", code)
		}
		seen[code] = true
	}
	if len(seen) < 50 {
		t.Fatalf("setup codes repeat: %d distinct of 50", len(seen))
	}
}

func TestSetupCodesMatch(t *testing.T) {
	cases := []struct {
		want, got string
		ok        bool
	}{
		{"ABCD-EFGH-JK12", "ABCD-EFGH-JK12", true},
		{"ABCD-EFGH-JK12", "abcd efgh jk12", true},
		{"ABCD-EFGH-JK12", " abcdefghjk12 ", true},
		{"ABCD-EFGH-JK12", "ABCD-EFGH-JK13", false},
		{"ABCD-EFGH-JK12", "", false},
		// An empty configured code must never match an empty guess.
		{"", "", false},
		{" - ", "", false},
	}
	for _, c := range cases {
		if got := SetupCodesMatch(c.want, c.got); got != c.ok {
			t.Errorf("SetupCodesMatch(%q, %q) = %v, want %v", c.want, c.got, got, c.ok)
		}
	}
}

func TestTemporaryPassword(t *testing.T) {
	re := regexp.MustCompile(`^[a-hjkmnp-z2-9]{4}-[a-hjkmnp-z2-9]{4}-[a-hjkmnp-z2-9]{4}$`)
	for range 20 {
		p, err := NewTemporaryPassword()
		if err != nil {
			t.Fatal(err)
		}
		if !re.MatchString(p) {
			t.Fatalf("temporary password %q has the wrong shape", p)
		}
	}
}
