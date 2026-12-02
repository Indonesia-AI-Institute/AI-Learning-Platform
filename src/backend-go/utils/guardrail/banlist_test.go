package guardrail

import (
	"reflect"
	"testing"
)

func TestBanlistNormalizesEvasions(t *testing.T) {
	b := NewBanlist([]string{" illegal ", "Exploit", "", "joki tugas"})
	cases := map[string][]string{
		"how is this ILLEGAL?":       {"illegal"},
		"i l l-e.g_a l":              {"illegal"},
		"ｉｌｌｅｇａｌ":                    {"illegal"}, // full-width, folded by NFKC
		"an exploit and illegal one": {"illegal", "Exploit"},
		"tolong JOKI-TUGAS saya":     {"joki tugas"},
		"perfectly fine question":    nil,
		"":                           nil,
	}
	for text, want := range cases {
		if got := b.Check(text); !reflect.DeepEqual(got, want) {
			t.Errorf("Check(%q) = %q, want %q", text, got, want)
		}
	}
}
