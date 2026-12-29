package repository

import "testing"

func TestUniqueFileName(t *testing.T) {
	taken := map[string]bool{"notes.pdf": true, "notes (2).pdf": true, "README": true, ".env": true}
	cases := []struct {
		name, in, want string
	}{
		{"free name kept", "slides.pptx", "slides.pptx"},
		{"next free number", "notes.pdf", "notes (3).pdf"},
		{"no extension", "README", "README (2)"},
		{"a hidden file keeps its whole name", ".env", ".env (2)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := UniqueFileName(c.in, taken); got != c.want {
				t.Fatalf("UniqueFileName(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}
