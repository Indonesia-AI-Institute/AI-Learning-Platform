package main

import (
	"regexp"
	"strings"
	"unicode"
)

// The commit parser: python-semantic-release 9's "angular" parser with
// this repo's settings (the old pyproject.toml), ported so CHANGELOG.md
// and the release notes come out the same (WP-15, D-033 Q-1).

// Bump is a version bump level.
type Bump int

const (
	NoRelease Bump = iota
	Patch
	Minor
	Major
)

func (b Bump) String() string {
	return [...]string{"no release", "patch", "minor", "major"}[b]
}

// allowedTags are the commit types, in the order the parser tries them.
var allowedTags = []string{"feat", "fix", "perf", "refactor", "docs", "style", "test", "chore", "ci", "build", "revert"}

var tagBump = map[string]Bump{"feat": Minor, "fix": Patch, "perf": Patch, "refactor": Patch}

// longTypeNames name each type's changelog section.
var longTypeNames = map[string]string{
	"build": "build system", "ci": "continuous integration", "chore": "chores",
	"docs": "documentation", "feat": "features", "fix": "bug fixes",
	"perf": "performance improvements", "refactor": "refactoring",
	"style": "code style", "test": "testing",
}

var (
	reParser = regexp.MustCompile(`(?s)^(?P<type>` + strings.Join(allowedTags, "|") + `)` +
		`(?:\((?P<scope>[^\n]+)\))?(?P<break>!)?:\s+(?P<subject>[^\n]+)(?:\n\n(?P<text>.+))?`)
	reBreaking      = regexp.MustCompile(`^BREAKING[ -]CHANGE:\s?(.*)`)
	reNotice        = regexp.MustCompile(`^NOTICE: (.+)$`)
	reMergeRequest  = regexp.MustCompile(`[\t ]+\((?:pull request )?([#!]\d+)\)[\t ]*$`)
	reTrimLineEnds  = regexp.MustCompile(`[\r\t\f\v ]*\r?\n`)
	reGitFooterGap  = regexp.MustCompile(`(?m)^ {0,2}([\w-]*: .+)$\n( *[^:\n]+:)`)
	reParagraphGaps = "\n\n"
)

// Commit is one commit from git.
type Commit struct {
	Hash    string
	Message string
}

// Parsed is a commit as the changelog sees it. Err is set when the
// message is not a conventional commit (merges, release commits): such a
// commit bumps nothing and has no section.
type Parsed struct {
	Commit
	Err          bool
	Category     string // the section, e.g. "features"
	Scope        string
	Descriptions []string // the subject, then each body paragraph
	Breaking     []string
	Notices      []string
	MergeRequest string // "#24" when the subject ends with "(#24)"
	Bump         Bump
}

// Parse reads one commit message.
func Parse(c Commit) Parsed {
	m := reParser.FindStringSubmatch(c.Message)
	if m == nil {
		return Parsed{Commit: c, Err: true, Category: "unknown"}
	}
	group := func(name string) string { return m[reParser.SubexpIndex(name)] }
	typ, subject := group("type"), group("subject")
	p := Parsed{Commit: c, Scope: group("scope"), Category: typ}
	if long, ok := longTypeNames[typ]; ok {
		p.Category = long
	}
	if mr := reMergeRequest.FindStringSubmatch(subject); mr != nil {
		p.MergeRequest = mr[1]
	}
	for _, text := range append([]string{subject}, paragraphs(group("text"))...) {
		if b := reBreaking.FindStringSubmatch(text); b != nil && b[1] != "" {
			p.Breaking = append(p.Breaking, b[1])
		} else if n := reNotice.FindStringSubmatch(text); n != nil && n[1] != "" {
			p.Notices = append(p.Notices, n[1])
		}
		// The paragraph stays a description either way (PSR 9 keeps it).
		if !contains(p.Descriptions, text) {
			p.Descriptions = append(p.Descriptions, text)
		}
	}
	switch {
	case len(p.Breaking) > 0 || group("break") != "":
		p.Bump = Major
	default:
		p.Bump = tagBump[typ]
	}
	return p
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// paragraphs splits a body into paragraphs, joining wrapped lines with a
// space but keeping a line break before an indented or bulleted line, and
// giving each git footer (Key: value) a paragraph of its own.
func paragraphs(text string) []string {
	text = reTrimLineEnds.ReplaceAllString(text, "\n")
	text = unWrapHyphen(text)
	for prev := ""; prev != text; {
		prev = text
		text = reGitFooterGap.ReplaceAllString(text, "$1\n\n$2")
	}
	var out []string
	for _, p := range strings.Split(strings.TrimSpace(text), reParagraphGaps) {
		if p = strings.TrimSpace(unWrap(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func isWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// unWrapHyphen joins a word split as "word-\nword" (keeps the hyphen).
func unWrapHyphen(s string) string {
	r := []rune(s)
	var b strings.Builder
	for i := 0; i < len(r); i++ {
		if r[i] == '-' && i > 0 && i+2 < len(r) && r[i+1] == '\n' && isWord(r[i-1]) && isWord(r[i+2]) {
			b.WriteRune('-')
			i++ // drop the newline
			continue
		}
		b.WriteRune(r[i])
	}
	return b.String()
}

// unWrap turns a line break into a space unless the line ends in "-" or
// the next line starts with whitespace, "*" or "-".
func unWrap(s string) string {
	r := []rune(s)
	var b strings.Builder
	for i, c := range r {
		if c == '\n' && (i == 0 || r[i-1] != '-') &&
			(i+1 == len(r) || !(unicode.IsSpace(r[i+1]) || r[i+1] == '*' || r[i+1] == '-')) {
			b.WriteRune(' ')
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}
