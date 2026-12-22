package main

import (
	"reflect"
	"strings"
	"testing"
)

const hash = "0123456789abcdef0123456789abcdef01234567"

func TestParse(t *testing.T) {
	cases := []struct {
		name     string
		message  string
		err      bool
		category string
		scope    string
		bump     Bump
		descs    []string
		breaking []string
		notices  []string
		mr       string
	}{
		{name: "feat bumps minor", message: "feat: add a thing\n", category: "features", bump: Minor,
			descs: []string{"add a thing"}},
		{name: "fix bumps patch", message: "fix: mend it", category: "bug fixes", bump: Patch,
			descs: []string{"mend it"}},
		{name: "perf bumps patch", message: "perf: faster", category: "performance improvements", bump: Patch,
			descs: []string{"faster"}},
		{name: "refactor bumps patch", message: "refactor: tidy", category: "refactoring", bump: Patch,
			descs: []string{"tidy"}},
		{name: "docs bump nothing", message: "docs: write", category: "documentation", bump: NoRelease,
			descs: []string{"write"}},
		{name: "revert bumps nothing, own section", message: "revert: undo", category: "revert",
			bump: NoRelease, descs: []string{"undo"}},
		{name: "a scope", message: "fix(api): mend", category: "bug fixes", scope: "api", bump: Patch,
			descs: []string{"mend"}},
		{name: "! is major", message: "feat!: drop v1", category: "features", bump: Major,
			descs: []string{"drop v1"}},
		{name: "BREAKING CHANGE is major and stays a description",
			message: "fix: mend\n\nBREAKING CHANGE: the API moved\n", category: "bug fixes", bump: Major,
			descs: []string{"mend", "BREAKING CHANGE: the API moved"}, breaking: []string{"the API moved"}},
		{name: "a notice", message: "chore: bump\n\nNOTICE: read the README\n", category: "chores",
			descs: []string{"bump", "NOTICE: read the README"}, notices: []string{"read the README"}},
		{name: "a squash merge's PR number", message: "feat: add (#24)", category: "features", bump: Minor,
			descs: []string{"add (#24)"}, mr: "#24"},
		{name: "wrapped lines join, bullets stay",
			message:  "feat: add\n\nOne line\nwrapped here.\n- a bullet\n- another\n",
			category: "features", bump: Minor,
			descs: []string{"add", "One line wrapped here.\n- a bullet\n- another"}},
		{name: "footers on consecutive lines split",
			message: "fix: a\n\nReviewed-By: R <r@y>\nCo-Authored-By: X <x@y>\n", category: "bug fixes", bump: Patch,
			descs: []string{"a", "Reviewed-By: R <r@y>", "Co-Authored-By: X <x@y>"}},
		{name: "a footer right after text joins it, as in PSR",
			message: "fix: a\n\n- another\nCo-Authored-By: X <x@y>\n", category: "bug fixes", bump: Patch,
			descs: []string{"a", "- another Co-Authored-By: X <x@y>"}},
		{name: "a hyphen split across lines", message: "fix: a\n\nset-\npassword works", category: "bug fixes",
			bump: Patch, descs: []string{"a", "set-password works"}},
		{name: "a merge commit is not parsed", message: "Merge pull request #24 from x/y\n\nfeat: z", err: true,
			category: "unknown"},
		{name: "a release commit is not parsed", message: "3.8.0\n\nAutomatically generated", err: true,
			category: "unknown"},
		{name: "an unknown type is not parsed", message: "wip: stuff", err: true, category: "unknown"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := Parse(Commit{Hash: hash, Message: c.message})
			got := []any{p.Err, p.Category, p.Scope, p.Bump, p.Descriptions, p.Breaking, p.Notices, p.MergeRequest}
			want := []any{c.err, c.category, c.scope, c.bump, c.descs, c.breaking, c.notices, c.mr}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("Parse(%q)\n got %#v\nwant %#v", c.message, got, want)
			}
		})
	}
}

func TestNextVersion(t *testing.T) {
	cases := []struct {
		name, last string
		bump       Bump
		want       string
	}{
		{"patch", "3.8.0", Patch, "3.8.1"},
		{"minor resets patch", "3.8.4", Minor, "3.9.0"},
		{"major resets both", "3.8.4", Major, "4.0.0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, err := nextVersion(c.last, c.bump); err != nil || got != c.want {
				t.Fatalf("nextVersion(%s, %s) = %s, %v; want %s", c.last, c.bump, got, err, c.want)
			}
		})
	}
}

func TestFormatting(t *testing.T) {
	long := strings.Repeat("word ", 30)
	cases := []struct {
		name, got, want string
	}{
		{"first word capitalised, the rest of it lowered", capitalizeFirstWord("UX, NFR pass"), "Ux, NFR pass"},
		{"a one-word subject", capitalizeFirstWord("tidy"), "Tidy"},
		{"section title", title("bug fixes"), "Bug Fixes"},
		{"short text is left alone", autofit("  - short  ", 100, 2), "- short"},
		{"long text wraps with a hanging indent", autofit(long, 40, 2),
			"word word word word word word word word\n  word word word word word word word\n" +
				"  word word word word word word word\n  word word word word word word word\n  word"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("got %q, want %q", c.got, c.want)
			}
		})
	}
}

func TestRenderVersion(t *testing.T) {
	repo := Repo{URL: "https://github.com/o/r"}
	commit := func(msg string) Parsed { return Parse(Commit{Hash: hash, Message: msg}) }
	link := "([`0123456`](https://github.com/o/r/commit/" + hash + "))"
	cases := []struct {
		name    string
		commits []Parsed
		want    string
	}{
		{"sections sorted, commits sorted, merges left out",
			[]Parsed{commit("feat: zebra"), commit("fix: mend"), commit("Merge branch x"), commit("feat: Apple")},
			"## v1.2.0 (2026-12-22)\n\n### Bug Fixes\n\n- Mend " + link + "\n\n### Features\n\n- Apple " + link +
				"\n\n- Zebra " + link + "\n"},
		{"scoped commits after the others",
			[]Parsed{commit("fix(ui): b"), commit("fix: a")},
			"## v1.2.0 (2026-12-22)\n\n### Bug Fixes\n\n- A " + link + "\n\n- **ui**: B " + link + "\n"},
		{"a pull request link",
			[]Parsed{commit("fix: mend (#7)")},
			"## v1.2.0 (2026-12-22)\n\n### Bug Fixes\n\n- Mend ([#7](https://github.com/o/r/pull/7),\n  [`0123456`](https://github.com/o/r/commit/" +
				hash + "))\n"},
		{"breaking changes listed",
			[]Parsed{commit("feat: drop\n\nBREAKING CHANGE: the old route is gone")},
			"## v1.2.0 (2026-12-22)\n\n### Features\n\n- Drop " + link + "\n\nBREAKING CHANGE: the old route is gone\n\n" +
				"### Breaking Changes\n\n- The old route is gone\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := RenderVersion(Release{Version: "1.2.0", Date: "2026-12-22", Commits: c.commits}, repo, 100)
			if got != c.want {
				t.Fatalf("\n got %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestPrependChangelog(t *testing.T) {
	repo := Repo{URL: "https://github.com/o/r"}
	rel := Release{Version: "1.2.0", Date: "2026-12-22", Commits: []Parsed{Parse(Commit{Hash: hash, Message: "fix: a"})}}
	cases := []struct {
		name, current, want, err string
	}{
		{"goes first, a blank line apart", "# CHANGELOG\n\n\n## v1.1.0 (2026-12-01)\n\n- old\n",
			"# CHANGELOG\n\n\n## v1.2.0 (2026-12-22)\n\n### Bug Fixes\n\n- A ([`0123456`](https://github.com/o/r/commit/" +
				hash + "))\n\n\n## v1.1.0 (2026-12-01)\n\n- old\n", ""},
		{"not a changelog", "hello\n", "", "does not start with"},
		{"already released", "# CHANGELOG\n\n\n## v1.2.0 (2026-12-22)\n", "", "already has v1.2.0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := PrependChangelog(c.current, rel, repo)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("error %v, want %q", err, c.err)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("got %q, %v\nwant %q", got, err, c.want)
			}
		})
	}
}
