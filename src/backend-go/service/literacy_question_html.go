package service

import (
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/microcosm-cc/bluemonday"
)

// A literacy question's text is rich text from the A-7 editor (CKEditor 5,
// D-026): the task instructions' allowlist plus block quotes and tables
// (D-019 point 6), and images only as /literacy-images/<uuid>.
const (
	// MaxQuestionImages is the most images one question may hold.
	MaxQuestionImages = 10

	MsgNoQuestionText = "Add some text or an image to the question."
	MsgImageAlt       = "Add alt text to every image."
	MsgQuestionImages = "A question can have up to 10 images."
)

var (
	literacyImageSrc         = regexp.MustCompile(`^/literacy-images/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`)
	literacyImageSrcAnywhere = regexp.MustCompile(`/literacy-images/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`)
)

var questionPolicy = func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("p", "h2", "h3", "h4", "strong", "b", "em", "i", "ul", "ol", "li", "br", "figure", "figcaption",
		"blockquote", "table", "thead", "tbody", "tr", "th", "td")
	p.AllowAttrs("href").Matching(regexp.MustCompile(`^(?i)(https?://|mailto:)`)).OnElements("a")
	p.AllowAttrs("src").Matching(literacyImageSrc).OnElements("img")
	p.AllowAttrs("alt").Matching(altText).OnElements("img")
	p.AllowAttrs("colspan", "rowspan").Matching(regexp.MustCompile(`^[1-9][0-9]?$`)).OnElements("th", "td")
	p.AllowRelativeURLs(true)
	p.AllowURLSchemes("http", "https", "mailto")
	p.RequireParseableURLs(true)
	p.RequireNoReferrerOnLinks(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)
	return p
}()

// LiteracyImageURL is how a question's text refers to one of its images.
func LiteracyImageURL(id uuid.UUID) string { return "/literacy-images/" + id.String() }

// CleanQuestion sanitises a question's text. Images that allowed refuses
// are removed. A question needs some text or an image, alt text on every
// image, and at most MaxQuestionImages images.
func CleanQuestion(raw string, allowed func(uuid.UUID) bool) (string, []uuid.UUID, error) {
	r, err := cleanRich(raw, questionPolicy, literacyImageSrc, allowed)
	if err != nil {
		return "", nil, err
	}
	switch {
	case !r.hasText && len(r.ids) == 0:
		return "", nil, valueErr(MsgNoQuestionText)
	case r.noAlt:
		return "", nil, valueErr(MsgImageAlt)
	case len(r.ids) > MaxQuestionImages:
		return "", nil, valueErr(MsgQuestionImages)
	}
	return r.html, r.ids, nil
}

// QuestionText is a question as plain text for the essay grader (PRD p.17
// Input): InstructionsText's rules, plus each image as "[Image n: caption
// (alt text)]", tables as one line per row and block quotes. The grader
// reads what an image shows only from its caption and alt text.
func QuestionText(s string) string {
	if !strings.HasPrefix(strings.TrimSpace(s), "<") {
		return strings.TrimSpace(s)
	}
	return (&textWriter{src: literacyImageSrc, alt: true}).text(s)
}

// questionImageIDs are the candidate image ids in raw HTML, looked up
// before cleaning.
func questionImageIDs(raw string) []uuid.UUID {
	var out []uuid.UUID
	for _, m := range literacyImageSrcAnywhere.FindAllStringSubmatch(raw, -1) {
		if id, err := uuid.Parse(m[1]); err == nil {
			out = append(out, id)
		}
	}
	return out
}
