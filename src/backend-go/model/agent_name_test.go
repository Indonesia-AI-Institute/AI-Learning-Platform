package model

import (
	"strings"
	"testing"
)

func TestUniqueAgentName(t *testing.T) {
	long := strings.Repeat("a", AgentNameMax)
	cases := []struct {
		name  string
		base  string
		taken []string
		want  string
	}{
		{"free", "Coach", nil, "Coach"},
		{"taken, other case and spaces", "Coach", []string{" coach "}, "Coach (2)"},
		{"(2) taken too", "Coach", []string{"coach", "COACH (2)"}, "Coach (3)"},
		{"a long name is cut to fit the suffix", long, []string{long}, long[:AgentNameMax-4] + " (2)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			taken := map[string]bool{}
			for _, n := range c.taken {
				taken[AgentNameKey(n)] = true
			}
			got := UniqueAgentName(c.base, taken)
			if got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
			if len([]rune(got)) > AgentNameMax {
				t.Fatalf("%d characters", len([]rune(got)))
			}
		})
	}
}
