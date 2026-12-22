package main

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Rendering, ported from python-semantic-release 9's "angular/md"
// templates (changes.md.j2, macros.md.j2, versioned_changes.md.j2) and
// this repo's branded .release_notes.md.j2, so CHANGELOG.md and the
// GitHub Release body keep their format (WP-15, D-033 Q-1).

// Release is one version and its commits, in git's topological order.
type Release struct {
	Version string // "3.8.0"
	Date    string // "2026-12-21"
	Commits []Parsed
}

// Tag is the release's git tag.
func (r Release) Tag() string { return "v" + r.Version }

// Repo builds the GitHub links.
type Repo struct{ URL string } // https://github.com/<owner>/<name>

func (g Repo) commit(hash string) string { return g.URL + "/commit/" + hash }
func (g Repo) compare(from, to string) string {
	return g.URL + "/compare/" + from + "..." + to
}
func (g Repo) pull(mr string) string { return g.URL + "/pull/" + strings.TrimLeft(mr, "#!") }

// RenderVersion is one release's section: the heading and its changes,
// wrapped at width (100 in CHANGELOG.md, 1000 in the release notes).
func RenderVersion(r Release, repo Repo, width int) string {
	return fmt.Sprintf("## %s (%s)\n", r.Tag(), r.Date) + renderChanges(r.Commits, repo, width)
}

// sections groups commits by category, keeping their order, and lists
// the categories sorted (Jinja's dictsort: ignoring case).
func sections(commits []Parsed) ([]string, map[string][]Parsed) {
	by := map[string][]Parsed{}
	var names []string
	for _, c := range commits {
		if _, ok := by[c.Category]; !ok {
			names = append(names, c.Category)
		}
		by[c.Category] = append(by[c.Category], c)
	}
	sort.SliceStable(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	return names, by
}

func renderChanges(commits []Parsed, repo Repo, width int) string {
	names, by := sections(commits)
	var b strings.Builder
	for _, name := range names {
		if name == "unknown" {
			continue
		}
		var lines []string
		for _, c := range ordered(by[name], func(c Parsed) string { return first(c.Descriptions) }) {
			d := "- " + summaryLine(c, repo)
			if len(c.Descriptions) > 1 {
				d += "\n\n" + strings.Join(c.Descriptions[1:], "\n\n")
			}
			lines = append(lines, autofit(d, width, 2))
		}
		if lines = unique(lines); len(lines) > 0 {
			fmt.Fprintf(&b, "\n### %s\n\n%s\n", title(name), strings.Join(lines, "\n\n"))
		}
	}
	// As the PSR template does: only the first commit of each section is
	// looked at for breaking changes and notices.
	var firsts []Parsed
	for _, name := range names {
		if c := by[name][0]; !c.Err {
			firsts = append(firsts, c)
		}
	}
	extra := func(heading string, pick func(Parsed) []string) {
		var with []Parsed
		for _, c := range firsts {
			if len(pick(c)) > 0 {
				with = append(with, c)
			}
		}
		if len(with) == 0 {
			return
		}
		var items []string
		for _, c := range ordered(with, func(c Parsed) string { return first(pick(c)) }) {
			var paras []string
			for _, p := range pick(c) {
				if strings.TrimSpace(p) != "" {
					paras = append(paras, strings.TrimSpace(capitalizeFirstWord(p)))
				}
			}
			text := strings.TrimSpace(strings.Join(paras, "\n\n"))
			if c.Scope != "" {
				text = "**" + c.Scope + "**: " + text
			}
			items = append(items, autofit("- "+strings.ReplaceAll(text, "\n\n", "\n\n- "), width, 2))
		}
		fmt.Fprintf(&b, "\n### %s\n\n%s\n", heading, strings.Join(unique(items), "\n\n"))
	}
	extra("Breaking Changes", func(c Parsed) []string { return c.Breaking })
	extra("Additional Release Information", func(c Parsed) []string { return c.Notices })
	return b.String()
}

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

// ordered sorts commits without a scope by key, then those with one by
// scope and key, ignoring case (Jinja's sort), keeping ties in order.
func ordered(commits []Parsed, key func(Parsed) string) []Parsed {
	var plain, scoped []Parsed
	for _, c := range commits {
		if c.Err {
			continue
		}
		if c.Scope == "" {
			plain = append(plain, c)
		} else {
			scoped = append(scoped, c)
		}
	}
	sort.SliceStable(plain, func(i, j int) bool {
		return strings.ToLower(key(plain[i])) < strings.ToLower(key(plain[j]))
	})
	sort.SliceStable(scoped, func(i, j int) bool {
		si, sj := strings.ToLower(scoped[i].Scope), strings.ToLower(scoped[j].Scope)
		if si != sj {
			return si < sj
		}
		return strings.ToLower(key(scoped[i])) < strings.ToLower(key(scoped[j]))
	})
	return append(plain, scoped...)
}

// summaryLine is the subject with its first word capitalised and the
// commit (and pull request, if any) linked.
func summaryLine(c Parsed, repo Repo) string {
	line := capitalizeFirstWord(first(c.Descriptions))
	hash := fmt.Sprintf("[`%s`](%s)", c.Hash[:7], repo.commit(c.Hash))
	if c.MergeRequest != "" {
		line = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(line, "(pull request", "("),
			"("+c.MergeRequest+")", ""))
		line = fmt.Sprintf("%s ([%s](%s), %s)", line, c.MergeRequest, repo.pull(c.MergeRequest), hash)
	} else {
		line = fmt.Sprintf("%s (%s)", line, hash)
	}
	if c.Scope != "" {
		line = "**" + c.Scope + "**: " + line
	}
	return line
}

// capitalizeFirstWord is Jinja's capitalize on the first word only: its
// first letter upper case, the rest of that word lower case.
func capitalizeFirstWord(s string) string {
	word, rest, found := strings.Cut(s, " ")
	r := []rune(strings.ToLower(word))
	if len(r) > 0 {
		r[0] = unicode.ToTitle(r[0])
	}
	if !found {
		return string(r)
	}
	return string(r) + " " + rest
}

// title is Jinja's title filter for a section name.
func title(s string) string {
	words := strings.Split(s, " ")
	for i, w := range words {
		r := []rune(strings.ToLower(w))
		if len(r) > 0 {
			r[0] = unicode.ToUpper(r[0])
		}
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

// unique drops repeats, ignoring case, keeping the first.
func unique(items []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range items {
		if k := strings.ToLower(s); !seen[k] {
			seen[k] = true
			out = append(out, s)
		}
	}
	return out
}

// autofit wraps each paragraph to width, indenting continuation lines.
func autofit(text string, width, indent int) string {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) <= width {
		return text
	}
	pad := strings.Repeat(" ", indent)
	var paras []string
	for _, p := range strings.Split(text, "\n\n") {
		words := strings.FieldsFunc(strings.ReplaceAll(strings.ReplaceAll(p, "\r", ""), "\n", " "),
			func(r rune) bool { return r == ' ' })
		if len(words) == 0 {
			paras = append(paras, "")
			continue
		}
		var lines []string
		line := words[0]
		for _, w := range words[1:] {
			if next := line + " " + w; utf8.RuneCountInString(next) <= width {
				line = next
				continue
			}
			lines = append(lines, line)
			line = pad + w
		}
		paras = append(paras, strings.Join(append(lines, line), "\n"))
	}
	return strings.TrimSpace(strings.Join(paras, "\n\n"))
}

// ReleaseNotes is the GitHub Release body: the branded header, the
// version's changes unwrapped, the diff link and the getting-started
// link. release.yml appends "## Images" after it.
func ReleaseNotes(r Release, prevTag string, repo Repo) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# 🎓 AI Learning Platform %s\n", r.Tag())
	b.WriteString(RenderVersion(r, repo, 1000))
	if prevTag != "" {
		fmt.Fprintf(&b, "\n---\n\n**Full diff**: [%s...%s](%s)", prevTag, r.Tag(), repo.compare(prevTag, r.Tag()))
	}
	b.WriteString("\n\n---\n\n**Getting started**: see the [README](" + repo.URL +
		"#-quick-start) for Docker setup instructions.\n")
	return b.String()
}

const changelogHeader = "# CHANGELOG\n\n"

// PrependChangelog puts the release's section first in CHANGELOG.md, as
// PSR's full re-render placed it: "# CHANGELOG", a blank line, then each
// release as "\n<section>\n".
func PrependChangelog(current string, r Release, repo Repo) (string, error) {
	rest, ok := strings.CutPrefix(current, changelogHeader)
	if !ok {
		return "", fmt.Errorf("CHANGELOG.md does not start with %q", strings.TrimSpace(changelogHeader))
	}
	if strings.Contains(rest, "## "+r.Tag()+" ") {
		return "", fmt.Errorf("CHANGELOG.md already has %s", r.Tag())
	}
	return changelogHeader + "\n" + RenderVersion(r, repo, 100) + "\n" + rest, nil
}
