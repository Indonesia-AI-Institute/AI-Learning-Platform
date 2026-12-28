package service

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Task instructions are rich text (PRD p.7) written in CKEditor 5 and
// stored as sanitised HTML (D-009). The API is the only place that cleans
// them; the web app renders the stored HTML through the same allowlist,
// never as raw HTML.
const (
	// MaxTaskImages is the most images one task's instructions may hold.
	MaxTaskImages = 10
	// MaxTaskImageSize is the largest image accepted, 5 MB.
	MaxTaskImageSize = 5 << 20
	// MaxInstructionsLen bounds the HTML a request may send.
	MaxInstructionsLen = 100_000

	MsgTaskImage = "Images must be PNG, JPG or WebP."
	// MsgImageSize is the PRD's upload-limit sentence for an image (p.35,
	// WP-13): the same words as a chat image's.
	MsgImageSize      = "Images must be 5 MB or smaller."
	MsgTooManyImages  = "A task can have up to 10 images."
	MsgNoInstructions = "Enter the instructions for students."
)

// imageSrc is the only image source kept: an image of ours, by id.
var imageSrc = regexp.MustCompile(`^/task-images/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`)

// imageSrcAnywhere finds candidate image ids in raw HTML, to look them up
// before cleaning.
var imageSrcAnywhere = regexp.MustCompile(`/task-images/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`)

// altText is what an image's alt may hold: any text up to 500 characters
// (the renderer escapes it). bluemonday.Paragraph, used before, has no
// colon, so "Chart: sites with fish" lost its alt without a word (found by
// the D-026 E2E run).
var altText = regexp.MustCompile(`^[^<>]{0,500}$`)

// instructionsPolicy is the allowlist (D-009): paragraphs, headings 2–4,
// bold, italic, lists, links (http, https, mailto), images with captions.
// Everything else (scripts, styles, classes, events, other URLs) is
// dropped; the text inside a dropped tag is kept.
var instructionsPolicy = func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("p", "h2", "h3", "h4", "strong", "b", "em", "i", "ul", "ol", "li", "br", "figure", "figcaption")
	p.AllowAttrs("href").Matching(regexp.MustCompile(`^(?i)(https?://|mailto:)`)).OnElements("a")
	p.AllowAttrs("src").Matching(imageSrc).OnElements("img")
	p.AllowAttrs("alt").Matching(altText).OnElements("img")
	// Image sources are relative (/task-images/…); links are held to
	// absolute URLs by their own pattern above.
	p.AllowRelativeURLs(true)
	p.AllowURLSchemes("http", "https", "mailto")
	p.RequireParseableURLs(true)
	p.RequireNoReferrerOnLinks(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)
	return p
}()

// ImageURL is how instructions refer to a task image.
func ImageURL(id uuid.UUID) string { return "/task-images/" + id.String() }

func parseFragment(s string) []*html.Node {
	nodes, err := html.ParseFragment(strings.NewReader(s), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return nil
	}
	return nodes
}

func imageID(n *html.Node, src *regexp.Regexp) (uuid.UUID, bool) {
	for _, a := range n.Attr {
		if a.Key == "src" {
			if m := src.FindStringSubmatch(a.Val); m != nil {
				id, err := uuid.Parse(m[1])
				return id, err == nil
			}
		}
	}
	return uuid.Nil, false
}

// CleanInstructions sanitises the editor's HTML. Images that allowed
// refuses (another class's, another task's) are removed, with a figure
// left empty by that. It returns the HTML and the images it uses, in
// order. Instructions with no text and no image are refused, as are more
// than MaxTaskImages images.
func CleanInstructions(raw string, allowed func(uuid.UUID) bool) (string, []uuid.UUID, error) {
	r, err := cleanRich(raw, instructionsPolicy, imageSrc, allowed)
	if err != nil {
		return "", nil, err
	}
	if !r.hasText && len(r.ids) == 0 {
		return "", nil, valueErr(MsgNoInstructions)
	}
	if len(r.ids) > MaxTaskImages {
		return "", nil, valueErr(MsgTooManyImages)
	}
	return r.html, r.ids, nil
}

// richClean is a sanitised editor fragment: its HTML, the images it keeps
// in order, whether it has any text, and whether a kept image lacks alt
// text.
type richClean struct {
	html    string
	ids     []uuid.UUID
	hasText bool
	noAlt   bool
}

// cleanRich runs policy over raw, then drops each image whose src (by the
// src pattern) allowed refuses, and any figure left without an image or a
// table.
func cleanRich(raw string, policy *bluemonday.Policy, src *regexp.Regexp, allowed func(uuid.UUID) bool) (richClean, error) {
	nodes := parseFragment(policy.Sanitize(raw))
	var ids []uuid.UUID
	hasText, noAlt := false, false
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			switch {
			case c.Type == html.ElementNode && c.DataAtom == atom.Img:
				if id, ok := imageID(c, src); ok && allowed(id) {
					ids = append(ids, id)
					if strings.TrimSpace(attr(c, "alt")) == "" {
						noAlt = true
					}
				} else {
					n.RemoveChild(c)
				}
			case c.Type == html.TextNode:
				if strings.TrimSpace(strings.ReplaceAll(c.Data, " ", " ")) != "" {
					hasText = true
				}
			default:
				walk(c)
				// CKEditor wraps an image or a table in a figure; one holding
				// neither (its image refused) goes.
				if c.Type == html.ElementNode && c.DataAtom == atom.Figure && !hasChild(c, atom.Img) && !hasChild(c, atom.Table) {
					n.RemoveChild(c)
				}
			}
			c = next
		}
	}
	root := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	for _, n := range nodes {
		root.AppendChild(n)
	}
	walk(root)
	var b strings.Builder
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if err := html.Render(&b, c); err != nil {
			return richClean{}, err
		}
	}
	return richClean{html: b.String(), ids: ids, hasText: hasText, noAlt: noAlt}, nil
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasChild(n *html.Node, a atom.Atom) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.DataAtom == a {
			return true
		}
	}
	return false
}

// InstructionsText is the instructions as plain text for the tutor's
// prompt (PRD p.26: the tutor gets the full instructions): paragraphs
// and headings as blocks, list items as "- " or "1. " lines, links as
// "text (url)", and each image as "[Image n: caption]" or "[Image n]". It
// also returns the images in that order, so image n can be sent as the
// n-th picture. Text without tags (written before the editor) comes back
// as it is.
func InstructionsText(s string) (string, []uuid.UUID) {
	if !strings.HasPrefix(strings.TrimSpace(s), "<") {
		return strings.TrimSpace(s), nil
	}
	t := &textWriter{src: imageSrc}
	return t.text(s), t.ids
}

// textWriter turns sanitised editor HTML into plain text.
type textWriter struct {
	src    *regexp.Regexp // the images it names; any other is left out
	alt    bool           // write each image's alt text too
	blocks []string
	ids    []uuid.UUID
}

func (t *textWriter) text(s string) string {
	for _, n := range parseFragment(s) {
		t.block(n)
	}
	return strings.Join(t.blocks, "\n\n")
}

func (t *textWriter) add(s string) {
	if s = strings.TrimSpace(s); s != "" {
		t.blocks = append(t.blocks, s)
	}
}

func (t *textWriter) image(n *html.Node, caption string) string {
	id, ok := imageID(n, t.src)
	if !ok {
		return ""
	}
	t.ids = append(t.ids, id)
	label := "[Image " + strconv.Itoa(len(t.ids))
	caption = strings.TrimSpace(caption)
	if alt := strings.TrimSpace(attr(n, "alt")); t.alt && alt != "" && alt != caption {
		if caption == "" {
			caption = alt
		} else {
			caption += " (" + alt + ")"
		}
	}
	if caption != "" {
		label += ": " + caption
	}
	return label + "]"
}

func (t *textWriter) block(n *html.Node) {
	if n.Type == html.TextNode {
		t.add(n.Data)
		return
	}
	if n.Type != html.ElementNode {
		return
	}
	switch n.DataAtom {
	case atom.Ul, atom.Ol:
		t.add(strings.Join(t.list(n, ""), "\n"))
	case atom.Blockquote:
		if !hasChild(n, atom.P) && !hasChild(n, atom.Ul) && !hasChild(n, atom.Ol) {
			t.add(t.inline(n))
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			t.block(c)
		}
	case atom.Table:
		t.add(strings.Join(t.rows(n), "\n"))
	case atom.Figure:
		var img, table *html.Node
		caption := ""
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type == html.ElementNode && c.DataAtom == atom.Img:
				img = c
			case c.Type == html.ElementNode && c.DataAtom == atom.Table:
				table = c
			case c.Type == html.ElementNode && c.DataAtom == atom.Figcaption:
				caption = t.inline(c)
			}
		}
		if img != nil {
			t.add(t.image(img, caption))
		}
		if table != nil {
			t.add(strings.TrimSpace(caption) + "\n" + strings.Join(t.rows(table), "\n"))
		}
	default:
		t.add(t.inline(n))
	}
}

// rows is a table as one line per row, its cells joined with " | ".
func (t *textWriter) rows(n *html.Node) []string {
	var out []string
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		if c.DataAtom != atom.Tr { // thead, tbody
			out = append(out, t.rows(c)...)
			continue
		}
		var cells []string
		for d := c.FirstChild; d != nil; d = d.NextSibling {
			if d.Type == html.ElementNode && (d.DataAtom == atom.Td || d.DataAtom == atom.Th) {
				cells = append(cells, t.cell(d))
			}
		}
		out = append(out, strings.TrimSpace(strings.Join(cells, " | ")))
	}
	return out
}

// cell is a table cell on one line; its paragraphs and list items are kept
// apart.
func (t *textWriter) cell(n *html.Node) string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch {
		case c.Type == html.ElementNode && (c.DataAtom == atom.Ul || c.DataAtom == atom.Ol):
			b.WriteString(" " + strings.Join(t.list(c, ""), " ") + " ")
		case c.Type == html.ElementNode && c.DataAtom == atom.P:
			b.WriteString(t.inline(c) + " ")
		default:
			b.WriteString(t.inline(c))
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func (t *textWriter) list(n *html.Node, indent string) []string {
	var lines []string
	i := 0
	for li := n.FirstChild; li != nil; li = li.NextSibling {
		if li.Type != html.ElementNode || li.DataAtom != atom.Li {
			continue
		}
		i++
		marker := "- "
		if n.DataAtom == atom.Ol {
			marker = strconv.Itoa(i) + ". "
		}
		var text strings.Builder
		var nested []string
		for c := li.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && (c.DataAtom == atom.Ul || c.DataAtom == atom.Ol) {
				nested = append(nested, t.list(c, indent+"  ")...)
			} else {
				text.WriteString(t.inline(c))
			}
		}
		lines = append(lines, indent+marker+strings.TrimSpace(text.String()))
		lines = append(lines, nested...)
	}
	return lines
}

func (t *textWriter) inline(n *html.Node) string {
	switch {
	case n.Type == html.TextNode:
		return strings.ReplaceAll(n.Data, " ", " ")
	case n.Type != html.ElementNode:
		return ""
	case n.DataAtom == atom.Br:
		return "\n"
	case n.DataAtom == atom.Img:
		return t.image(n, "")
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(t.inline(c))
	}
	if n.DataAtom == atom.A {
		for _, a := range n.Attr {
			if a.Key == "href" && a.Val != strings.TrimSpace(b.String()) {
				return b.String() + " (" + a.Val + ")"
			}
		}
	}
	return b.String()
}
