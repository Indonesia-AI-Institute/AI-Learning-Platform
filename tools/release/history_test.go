package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// TestHistoryMatchesChangelog renders every released version from this
// repo's own git history and compares it with its section in CHANGELOG.md,
// as python-semantic-release wrote it (two commits it misfiled moved back
// first, see psrMisfiled). Needs the full history and tags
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
	asPSRFiled(t, &h)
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

// psrMisfiled lists the commits python-semantic-release filed under a
// release that does not contain them: it gave each commit to the last tag
// its `git log --topo-order` walk had passed, and a merge can list a newer
// tag before an older branch's commits. readHistory gives them to the
// release that first shipped them; CHANGELOG.md keeps PSR's placement.
var psrMisfiled = []struct{ commit, shipped, psr string }{
	{"b5e65ce", "v1.0.4", "v1.0.3"}, // chore: rename dockerfile
	{"bc8a756", "v3.6.0", "v3.5.0"}, // feat: web search and fetch (WP-5b)
}

// asPSRFiled moves each psrMisfiled commit from the release readHistory
// gave it to the one PSR wrote it under, in topo order, so the rest of the
// test compares with CHANGELOG.md as written. A commit not where the table
// says fails the test: readHistory must keep filing by containment.
func asPSRFiled(t *testing.T, h *History) {
	t.Helper()
	log, err := git("log", "--topo-order", "--format=%H", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	pos := map[string]int{}
	for i, sha := range strings.Fields(log) {
		pos[sha] = i
	}
	for _, m := range psrMisfiled {
		from := h.Released[m.shipped]
		i := slices.IndexFunc(from, func(p Parsed) bool { return strings.HasPrefix(p.Hash, m.commit) })
		if i < 0 {
			t.Fatalf("%s is not filed under %s, the release that first shipped it", m.commit, m.shipped)
		}
		c := from[i]
		h.Released[m.shipped] = slices.Delete(from, i, i+1)
		to := append(h.Released[m.psr], c)
		slices.SortStableFunc(to, func(a, b Parsed) int { return pos[a.Hash] - pos[b.Hash] })
		h.Released[m.psr] = to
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
