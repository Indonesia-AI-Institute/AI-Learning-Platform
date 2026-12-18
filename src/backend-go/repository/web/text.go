package web

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// MaxTutorChars is how much of a page's text the tutor gets.
const MaxTutorChars = 20_000

// skipped elements carry no text a reader sees.
var skipped = map[string]bool{
	"script": true, "style": true, "noscript": true, "template": true, "svg": true,
	"iframe": true, "object": true, "canvas": true, "head": true, "nav": true, "footer": true, "form": true,
}

// blocks end a line.
var blocks = map[string]bool{
	"p": true, "div": true, "br": true, "li": true, "tr": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "section": true, "article": true, "header": true, "main": true,
	"blockquote": true, "pre": true, "table": true, "ul": true, "ol": true, "dt": true, "dd": true,
	"figcaption": true, "hr": true, "td": true, "th": true,
}

// HTMLText turns an HTML page into its title and plain text: scripts,
// styles, navigation and forms dropped, one line per block, spaces
// collapsed.
func HTMLText(doc string) (title, text string) {
	z := html.NewTokenizer(strings.NewReader(doc))
	var b strings.Builder
	skip, inTitle := 0, false
	line := func() {
		s := b.String()
		if s != "" && !strings.HasSuffix(s, "\n") {
			b.WriteByte('\n')
		}
	}
	for {
		switch z.Next() {
		case html.ErrorToken:
			return strings.TrimSpace(title), tidy(b.String())
		case html.StartTagToken, html.SelfClosingTagToken:
			tt := z.Token()
			tag := tt.Data
			if tag == "title" && tt.Type == html.StartTagToken {
				inTitle = true
			}
			if skipped[tag] && tt.Type == html.StartTagToken {
				skip++
			}
			if blocks[tag] {
				line()
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if tag == "title" {
				inTitle = false
			}
			if skipped[tag] && skip > 0 {
				skip--
			}
			if blocks[tag] {
				line()
			}
		case html.TextToken:
			t := string(z.Text())
			if inTitle {
				if title == "" {
					title = collapse(t)
				}
				continue
			}
			if skip > 0 {
				continue
			}
			// The page's own spacing is kept (tidy collapses it per line), so
			// "Second <b>law</b>." stays one word and its stop.
			b.WriteString(strings.Map(func(r rune) rune {
				if unicode.IsSpace(r) {
					return ' '
				}
				return r
			}, t))
		}
	}
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

// tidy trims each line and drops empty ones.
func tidy(s string) string {
	lines := strings.Split(s, "\n")
	out := lines[:0]
	for _, l := range lines {
		if l = collapse(l); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// Cut keeps the first n characters of s (whole runes), marking a cut.
func Cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	i := 0
	for j := range s {
		if i == n {
			return s[:j] + "\n[… cut]"
		}
		i++
	}
	return s
}
