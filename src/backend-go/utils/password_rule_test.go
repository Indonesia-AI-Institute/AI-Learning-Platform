package utils

import "testing"

// PRD p.4 FIELDS: at least 8 characters, with letters and digits.
func TestPasswordFits(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"letters and digits", "kelas7a2026", true},
		{"exactly 8", "abcdef12", true},
		{"7 characters", "abcde12", false},
		{"letters only", "abcdefghij", false},
		{"digits only", "1234567890", false},
		{"non-ASCII letters count", "pässwörd1", true},
		{"empty", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := PasswordFits(c.in); got != c.want {
				t.Fatalf("PasswordFits(%q) = %v, want %v", c.in, got, c.want)
			}
		})
	}
}
