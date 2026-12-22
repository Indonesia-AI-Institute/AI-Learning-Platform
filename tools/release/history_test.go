package main

import (
	"os"
	"strings"
	"testing"
)

// TestHistoryMatchesChangelog renders every released version from this
// repo's own git history and compares it with its section in CHANGELOG.md,
// as python-semantic-release wrote it. Needs the full history and tags
// (actions/checkout with fetch-depth: 0); skipped in a shallow clone.
func TestHistoryMatchesChangelog(t *testing.T) {
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir("tools/release") })
	if out, err := git("rev-parse", "--is-shallow-repository"); err != nil || strings.TrimSpace(out) != "false" {
		t.Skip("shallow clone: the history test needs fetch-depth: 0")
	}
	h, err := readHistory()
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Order) == 0 {
		t.Skip("no v* tags fetched")
	}
	b, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	sections := splitChangelog(string(b))
	repo := Repo{URL: "https://github.com/" + defaultRepo}

	// The whole file, as PSR's full re-render made it.
	whole := changelogHeader
	for _, tag := range h.Order {
		rel := Release{Version: strings.TrimPrefix(tag, "v"), Date: h.TagDates[tag], Commits: h.Released[tag]}
		whole += "\n" + RenderVersion(rel, repo, 100) + "\n"
	}
	// PSR wrote the file with one newline at the end.
	if whole = strings.TrimRight(whole, "\n") + "\n"; whole != string(b) {
		t.Errorf("CHANGELOG.md rebuilt from history differs from the file (%d vs %d bytes)", len(whole), len(b))
	}

	// The GitHub Release bodies, before release.yml appended "## Images".
	for i, tag := range h.Order {
		fixture, err := os.ReadFile("tools/release/testdata/notes-" + tag + ".md")
		if err != nil {
			continue
		}
		t.Run("notes "+tag, func(t *testing.T) {
			rel := Release{Version: strings.TrimPrefix(tag, "v"), Date: h.TagDates[tag], Commits: h.Released[tag]}
			if got := ReleaseNotes(rel, h.Order[i+1], repo); got != string(fixture) {
				t.Fatalf("release notes differ\n--- got ---\n%s\n--- want ---\n%s", got, fixture)
			}
		})
	}

	for _, tag := range h.Order {
		want, ok := sections[tag]
		if !ok {
			continue // tagged after this CHANGELOG.md, or before it began
		}
		t.Run(tag, func(t *testing.T) {
			rel := Release{Version: strings.TrimPrefix(tag, "v"), Date: h.TagDates[tag], Commits: h.Released[tag]}
			if got := RenderVersion(rel, repo, 100); got != want {
				t.Fatalf("%s differs from CHANGELOG.md\n--- got ---\n%s\n--- want ---\n%s", tag, got, want)
			}
		})
	}
}

// splitChangelog maps each "## vX.Y.Z (date)" heading to its section, as
// RenderVersion returns it (the heading through the last line, one "\n").
func splitChangelog(s string) map[string]string {
	rest, _ := strings.CutPrefix(s, changelogHeader)
	out := map[string]string{}
	for _, part := range strings.Split("\n"+rest, "\n\n## ")[1:] {
		part = "## " + strings.TrimRight(part, "\n") + "\n"
		tag, _, _ := strings.Cut(strings.TrimPrefix(part, "## "), " ")
		out[tag] = part
	}
	return out
}
