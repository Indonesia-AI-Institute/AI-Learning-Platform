package service

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func allowAll(uuid.UUID) bool { return true }

// D-009: the allowlist keeps what the editor makes and drops the rest,
// keeping the text.
func TestCleanInstructionsKeepsTheAllowlist(t *testing.T) {
	img := uuid.New()
	in := `<h2>Ramp</h2><p>Read <strong>all</strong> of <em>it</em>, <b>b</b> <i>i</i><br>then:</p>` +
		`<ul><li>one</li><li>two<ol><li>nested</li></ol></li></ul>` +
		`<p><a href="https://example.org/x">notes</a> <a href="mailto:t@example.org">mail</a></p>` +
		`<figure class="image"><img src="` + ImageURL(img) + `" alt="a ramp" width="300"><figcaption>A 30° ramp</figcaption></figure>`
	out, ids, err := CleanInstructions(in, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<h2>Ramp</h2>", "<strong>all</strong>", "<em>it</em>", "<b>b</b>", "<i>i</i>", "<br/>",
		"<ul><li>one</li><li>two<ol><li>nested</li></ol></li></ul>",
		`href="https://example.org/x"`, `rel="noreferrer noopener"`, `target="_blank"`, `href="mailto:t@example.org"`,
		`<figure><img src="` + ImageURL(img) + `" alt="a ramp"/><figcaption>A 30° ramp</figcaption></figure>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "width") || strings.Contains(out, "class=") {
		t.Errorf("attributes kept: %s", out)
	}
	if len(ids) != 1 || ids[0] != img {
		t.Errorf("ids %v", ids)
	}
}

func TestCleanInstructionsDropsWhatIsNotAllowed(t *testing.T) {
	cases := map[string]string{
		"script":            `<p>hi</p><script>alert(1)</script>`,
		"event":             `<p onclick="alert(1)">hi</p>`,
		"style":             `<p style="color:red">hi</p><style>p{}</style>`,
		"javascript link":   `<p><a href="javascript:alert(1)">hi</a></p>`,
		"relative link":     `<p><a href="/admin/users">hi</a></p>`,
		"data image":        `<p>hi</p><img src="data:image/png;base64,AAAA">`,
		"foreign image":     `<p>hi</p><img src="https://evil.example/x.png">`,
		"iframe":            `<p>hi</p><iframe src="https://example.org"></iframe>`,
		"h1 becomes text":   `<h1>hi</h1>`,
		"svg":               `<p>hi</p><svg onload="alert(1)"></svg>`,
		"table":             `<table><tr><td>hi</td></tr></table>`,
		"image path escape": `<p>hi</p><img src="/task-images/../admin">`,
	}
	for name, in := range cases {
		out, ids, err := CleanInstructions(in, allowAll)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		low := strings.ToLower(out)
		for _, bad := range []string{"<script", "onclick", "onload", "style", "javascript:", "/admin", "data:", "evil", "<iframe", "<h1", "<svg", "<table"} {
			if strings.Contains(low, bad) {
				t.Errorf("%s: %q kept in %s", name, bad, out)
			}
		}
		if !strings.Contains(out, "hi") || len(ids) != 0 {
			t.Errorf("%s: text lost or image kept: %s %v", name, out, ids)
		}
	}
}

// An image of another class or task is removed with its figure.
func TestCleanInstructionsRemovesImagesItMayNotUse(t *testing.T) {
	mine, theirs := uuid.New(), uuid.New()
	in := `<p>text</p><figure><img src="` + ImageURL(theirs) + `"><figcaption>theirs</figcaption></figure>` +
		`<figure><img src="` + ImageURL(mine) + `"></figure>`
	out, ids, err := CleanInstructions(in, func(id uuid.UUID) bool { return id == mine })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, theirs.String()) || strings.Contains(out, "theirs") || len(ids) != 1 || ids[0] != mine {
		t.Fatalf("out %s ids %v", out, ids)
	}
}

// PRD p.7 and TS-4: instructions are required; images max 10.
func TestCleanInstructionsRequiredAndImageLimit(t *testing.T) {
	for _, empty := range []string{"", "<p></p>", "<p>&nbsp;</p>", "<p> <br> </p>", "<script>x</script>", "<figure></figure>"} {
		if _, _, err := CleanInstructions(empty, allowAll); !isValue(err, MsgNoInstructions) {
			t.Errorf("%q: %v", empty, err)
		}
	}
	img := func() string { return `<figure><img src="` + ImageURL(uuid.New()) + `"></figure>` }
	onlyImage := img()
	if _, ids, err := CleanInstructions(onlyImage, allowAll); err != nil || len(ids) != 1 {
		t.Errorf("an image alone is enough: %v %v", ids, err)
	}
	ten := ""
	for i := 0; i < MaxTaskImages; i++ {
		ten += img()
	}
	if _, ids, err := CleanInstructions(ten, allowAll); err != nil || len(ids) != 10 {
		t.Errorf("10 images: %d %v", len(ids), err)
	}
	if _, _, err := CleanInstructions(ten+img(), allowAll); !isValue(err, MsgTooManyImages) {
		t.Errorf("11 images: %v", err)
	}
}

// PRD p.26: the tutor gets the full instructions; images are numbered in
// the order they are sent.
func TestInstructionsText(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	html := `<h2>Ramp</h2><p>Read &amp; answer:<br>is a &lt; b?</p>` +
		`<ul><li>one</li><li>two<ul><li>deep</li></ul></li></ul><ol><li>first</li><li>second</li></ol>` +
		`<p>See <a href="https://example.org/x">the notes</a> and <a href="https://example.org/y">https://example.org/y</a>.</p>` +
		`<figure><img src="` + ImageURL(a) + `"><figcaption>A 30° ramp</figcaption></figure>` +
		`<figure><img src="` + ImageURL(b) + `"></figure>`
	text, ids := InstructionsText(html)
	want := "Ramp\n\nRead & answer:\nis a < b?\n\n- one\n- two\n  - deep\n\n1. first\n2. second\n\n" +
		"See the notes (https://example.org/x) and https://example.org/y.\n\n[Image 1: A 30° ramp]\n\n[Image 2]"
	if text != want {
		t.Errorf("text:\n%s\nwant:\n%s", text, want)
	}
	if len(ids) != 2 || ids[0] != a || ids[1] != b {
		t.Errorf("ids %v", ids)
	}
	if text, ids := InstructionsText("  Plain text\nfrom before  "); text != "Plain text\nfrom before" || ids != nil {
		t.Errorf("plain: %q %v", text, ids)
	}
}
