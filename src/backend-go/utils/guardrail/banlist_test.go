package guardrail

import (
	"reflect"
	"testing"
)

func TestBanlistNormalizesEvasions(t *testing.T) {
	b := NewBanlist([]string{" illegal ", "Exploit", "", "joki tugas"})
	cases := []struct {
		name, text string
		want       []string
	}{
		{"upper case", "how is this ILLEGAL?", []string{"illegal"}},
		{"spaced and punctuated", "i l l-e.g_a l", []string{"illegal"}},
		{"full-width, folded by NFKC", "ｉｌｌｅｇａｌ", []string{"illegal"}},
		{"two terms, list order", "an exploit and illegal one", []string{"illegal", "Exploit"}},
		{"phrase with a dash", "tolong JOKI-TUGAS saya", []string{"joki tugas"}},
		{"clean", "perfectly fine question", nil},
		{"empty", "", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := b.Check(c.text); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("Check(%q) = %q, want %q", c.text, got, c.want)
			}
		})
	}
}
