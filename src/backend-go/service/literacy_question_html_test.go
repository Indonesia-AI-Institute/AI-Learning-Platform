package service

import (
	"testing"

	"github.com/google/uuid"
)

// PRD p.17 Input: the essay grader reads the question as text, with
// nothing of it lost.
func TestQuestionText(t *testing.T) {
	img := func(alt string) string { return `<img src="` + LiteracyImageURL(uuid.New()) + `" alt="` + alt + `">` }
	for _, tc := range []struct {
		name string
		html string
		want string
	}{
		{"paragraphs and lists as in task instructions", `<p>Read <strong>this</strong>.</p><ul><li>one</li><li>two</li></ul>`,
			"Read this.\n\n- one\n- two"},
		{"text without tags", "  Why?  ", "Why?"},
		{"an image with its caption and alt text", `<figure class="image">` + img("Bars rising") + `<figcaption>Rainfall</figcaption></figure>`,
			"[Image 1: Rainfall (Bars rising)]"},
		{"an image with alt text only", `<figure class="image">` + img("Bars rising") + `</figure>`, "[Image 1: Bars rising]"},
		{"a caption equal to the alt text is written once", `<figure class="image">` + img("Rainfall") + `<figcaption>Rainfall</figcaption></figure>`,
			"[Image 1: Rainfall]"},
		{"images inside a paragraph are numbered", `<p>Compare ` + img("Map A") + ` and ` + img("Map B") + `</p>`,
			"Compare [Image 1: Map A] and [Image 2: Map B]"},
		{"a CKEditor table with its caption",
			`<figure class="table"><table><thead><tr><th>Month</th><th>Rain</th></tr></thead><tbody><tr><td>Jan</td><td>10</td></tr>` +
				`<tr><td>Feb</td><td>&nbsp;</td></tr></tbody></table><figcaption>Rain in mm</figcaption></figure>`,
			"Rain in mm\nMonth | Rain\nJan | 10\nFeb |"},
		{"a bare table with paragraphs and an image in its cells",
			`<table><tbody><tr><td><p>one</p><p>two</p></td><td>` + img("Cloud") + `</td></tr></tbody></table>`,
			"one two | [Image 1: Cloud]"},
		{"a quote keeps its paragraphs apart", `<blockquote><p>First.</p><p>Second.</p></blockquote><p>Who said it?</p>`,
			"First.\n\nSecond.\n\nWho said it?"},
		{"a list in a cell stays on the row's line", `<table><tbody><tr><td><ul><li>a</li><li>b</li></ul></td><td>1</td></tr></tbody></table>`,
			"- a - b | 1"},
		{"a list in a quote", `<blockquote><ul><li>a</li><li>b</li></ul></blockquote>`, "- a\n- b"},
		{"a quote without paragraphs", `<blockquote>All <em>in</em> one.</blockquote>`, "All in one."},
		{"a task image is not a question image", `<p>x</p><figure><img src="` + ImageURL(uuid.New()) + `" alt="no"></figure>`, "x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := QuestionText(tc.html); got != tc.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, tc.want)
			}
		})
	}
}
