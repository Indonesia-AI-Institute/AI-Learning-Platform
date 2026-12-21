package utils

import "testing"

// PRD p.4 FIELDS: User ID at most 32 letters, digits and dashes.
func TestUserIDFits(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"letters digits dashes", "2024-T-07", true},
		{"exactly 32", "abcdefghijklmnopqrstuvwxyz012345", true},
		{"33 characters", "abcdefghijklmnopqrstuvwxyz0123456", false},
		{"empty", "", false},
		{"space", "2024 07", false},
		{"underscore", "2024_07", false},
		{"dot", "NIP.123", false},
		{"non-ASCII letter", "ñ-1", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := UserIDFits(c.in); got != c.want {
				t.Fatalf("UserIDFits(%q) = %v, want %v", c.in, got, c.want)
			}
		})
	}
}

// PRD p.4 FIELDS: name 2 to 100 characters.
func TestFullNameFits(t *testing.T) {
	long := ""
	for len([]rune(long)) < 100 {
		long += "é"
	}
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"two letters", "Bu", true},
		{"one letter", "B", false},
		{"one letter with spaces", "  B  ", false},
		{"100 non-ASCII characters", long, true},
		{"101 characters", long + "a", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := FullNameFits(c.in); got != c.want {
				t.Fatalf("FullNameFits(%q) = %v, want %v", c.in, got, c.want)
			}
		})
	}
}
