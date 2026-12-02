// Package guardrail holds the keyword banlist checked before every LLM call.
//
// It is defense in depth, not content safety: normalized substring
// matching cannot catch synonyms, other languages or indirect phrasing.
package guardrail

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// normalize applies NFKC, lowercases, and drops everything but ASCII
// letters and digits, so "i l l-e.g a l" still matches "illegal".
func normalize(s string) string {
	return nonAlnum.ReplaceAllString(strings.ToLower(norm.NFKC.String(s)), "")
}

type keyword struct{ original, normalized string }

type Banlist struct{ keywords []keyword }

func NewBanlist(keywords []string) *Banlist {
	b := &Banlist{}
	for _, k := range keywords {
		k = strings.TrimFunc(k, unicode.IsSpace)
		if k != "" {
			b.keywords = append(b.keywords, keyword{k, normalize(k)})
		}
	}
	return b
}

// Check returns the configured keywords found in text, in configuration
// order.
func (b *Banlist) Check(text string) []string {
	if text == "" {
		return nil
	}
	n := normalize(text)
	var matched []string
	for _, k := range b.keywords {
		if k.normalized != "" && strings.Contains(n, k.normalized) {
			matched = append(matched, k.original)
		}
	}
	return matched
}
