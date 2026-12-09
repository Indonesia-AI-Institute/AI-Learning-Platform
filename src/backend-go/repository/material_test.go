package repository

import "testing"

func TestUniqueFileName(t *testing.T) {
	taken := map[string]bool{"notes.pdf": true, "notes (2).pdf": true, "README": true}
	cases := map[string]string{
		"slides.pptx": "slides.pptx",
		"notes.pdf":   "notes (3).pdf",
		"README":      "README (2)",
	}
	for in, want := range cases {
		if got := UniqueFileName(in, taken); got != want {
			t.Errorf("UniqueFileName(%q) = %q, want %q", in, got, want)
		}
	}
}
