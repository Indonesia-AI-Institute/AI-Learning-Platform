package service

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func allowAll(uuid.UUID) bool { return true }

// D-009: the allowlist keeps what the editor makes, without extra
// attributes.
func TestCleanInstructionsKeepsTheAllowlist(t *testing.T) {
	img := uuid.New()
	in := `<h2>Ramp</h2><p>Read <strong>all</strong> of <em>it</em>, <b>b</b> <i>i</i><br>then:</p>` +
		`<ul><li>one</li><li>two<ol><li>nested</li></ol></li></ul>` +
		`<p><a href="https://example.org/x">notes</a> <a href="mailto:t@example.org">mail</a></p>` +
		`<figure class="image"><img src="` + ImageURL(img) + `" alt="Ramp: 30°" width="300"><figcaption>A 30° ramp</figcaption></figure>`
	out, ids, err := CleanInstructions(in, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, part string
		kept       bool
	}{
		{"heading", "<h2>Ramp</h2>", true},
		{"strong", "<strong>all</strong>", true},
		{"em", "<em>it</em>", true},
		{"b", "<b>b</b>", true},
		{"i", "<i>i</i>", true},
		{"line break", "<br/>", true},
		{"nested lists", "<ul><li>one</li><li>two<ol><li>nested</li></ol></li></ul>", true},
		{"https link", `href="https://example.org/x"`, true},
		{"link rel", `rel="noreferrer noopener"`, true},
		{"link target", `target="_blank"`, true},
		{"mailto link", `href="mailto:t@example.org"`, true},
		{"figure with image and caption, alt with a colon", `<figure><img src="` + ImageURL(img) + `" alt="Ramp: 30°"/><figcaption>A 30° ramp</figcaption></figure>`, true},
		{"width dropped", "width", false},
		{"class dropped", "class=", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if strings.Contains(out, c.part) != c.kept {
				t.Fatalf("%q kept = %v in\n%s", c.part, !c.kept, out)
			}
		})
	}
	t.Run("image id returned", func(t *testing.T) {
		if len(ids) != 1 || ids[0] != img {
			t.Fatalf("ids %v", ids)
		}
	})
}

// D-009: what is not allowed is dropped and the text kept.
func TestCleanInstructionsDropsWhatIsNotAllowed(t *testing.T) {
	cases := []struct {
		name, in string
	}{
		{"script", `<p>hi</p><script>alert(1)</script>`},
		{"event", `<p onclick="alert(1)">hi</p>`},
		{"style", `<p style="color:red">hi</p><style>p{}</style>`},
		{"javascript link", `<p><a href="javascript:alert(1)">hi</a></p>`},
		{"relative link", `<p><a href="/admin/users">hi</a></p>`},
		{"data image", `<p>hi</p><img src="data:image/png;base64,AAAA">`},
		{"foreign image", `<p>hi</p><img src="https://evil.example/x.png">`},
		{"iframe", `<p>hi</p><iframe src="https://example.org"></iframe>`},
		{"h1 becomes text", `<h1>hi</h1>`},
		{"svg", `<p>hi</p><svg onload="alert(1)"></svg>`},
		{"table", `<table><tr><td>hi</td></tr></table>`},
		{"table figure", `<p>hi</p><figure class="table"><table><tr><td>x</td></tr></table></figure>`},
		{"image path escape", `<p>hi</p><img src="/task-images/../admin">`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, ids, err := CleanInstructions(c.in, allowAll)
			if err != nil {
				t.Fatal(err)
			}
			low := strings.ToLower(out)
			for _, bad := range []string{"<script", "onclick", "onload", "style", "javascript:", "/admin", "data:", "evil", "<iframe", "<h1", "<svg", "<table"} {
				if strings.Contains(low, bad) {
					t.Fatalf("%q kept in %s", bad, out)
				}
			}
			if !strings.Contains(out, "hi") || len(ids) != 0 {
				t.Fatalf("text lost or image kept: %s %v", out, ids)
			}
		})
	}
}

// An image of another class or task is removed with its figure.
func TestCleanInstructionsRemovesImagesItMayNotUse(t *testing.T) {
	mine, theirs := uuid.New(), uuid.New()
	fig := func(id uuid.UUID, caption string) string {
		return `<figure><img src="` + ImageURL(id) + `"><figcaption>` + caption + `</figcaption></figure>`
	}
	cases := []struct {
		name    string
		in      string
		gone    []string
		wantIDs []uuid.UUID
	}{
		{"theirs removed, mine kept", `<p>text</p>` + fig(theirs, "theirs") + fig(mine, "mine"), []string{theirs.String(), "theirs"}, []uuid.UUID{mine}},
		{"only theirs", `<p>text</p>` + fig(theirs, "theirs"), []string{theirs.String(), "theirs", "<figure"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, ids, err := CleanInstructions(c.in, func(id uuid.UUID) bool { return id == mine })
			if err != nil {
				t.Fatal(err)
			}
			for _, g := range c.gone {
				if strings.Contains(out, g) {
					t.Fatalf("%q kept in %s", g, out)
				}
			}
			if len(ids) != len(c.wantIDs) || (len(ids) == 1 && ids[0] != c.wantIDs[0]) {
				t.Fatalf("ids %v, want %v", ids, c.wantIDs)
			}
		})
	}
}

// PRD p.7 and TS-4: instructions are required; images max 10.
func TestCleanInstructionsRequiredAndImageLimit(t *testing.T) {
	img := func(n int) string {
		out := ""
		for range n {
			out += `<figure><img src="` + ImageURL(uuid.New()) + `"></figure>`
		}
		return out
	}
	cases := []struct {
		name     string
		in       string
		wantErr  string
		wantImgs int
	}{
		{"empty", "", MsgNoInstructions, 0},
		{"empty paragraph", "<p></p>", MsgNoInstructions, 0},
		{"non-breaking space", "<p>&nbsp;</p>", MsgNoInstructions, 0},
		{"blank with a break", "<p> <br> </p>", MsgNoInstructions, 0},
		{"only a script", "<script>x</script>", MsgNoInstructions, 0},
		{"empty figure", "<figure></figure>", MsgNoInstructions, 0},
		{"an image alone is enough", img(1), "", 1},
		{"10 images", img(MaxTaskImages), "", MaxTaskImages},
		{"11 images", img(MaxTaskImages + 1), MsgTooManyImages, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, ids, err := CleanInstructions(c.in, allowAll)
			if c.wantErr != "" {
				if !isValue(err, c.wantErr) {
					t.Fatalf("err %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil || len(ids) != c.wantImgs {
				t.Fatalf("%d images, err %v", len(ids), err)
			}
		})
	}
}

// PRD p.26: the tutor gets the full instructions as text; images are
// numbered in the order they are sent.
func TestInstructionsText(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	cases := []struct {
		name    string
		html    string
		want    string
		wantIDs []uuid.UUID
	}{
		{
			name: "rich instructions",
			html: `<h2>Ramp</h2><p>Read &amp; answer:<br>is a &lt; b?</p>` +
				`<ul><li>one</li><li>two<ul><li>deep</li></ul></li></ul><ol><li>first</li><li>second</li></ol>` +
				`<p>See <a href="https://example.org/x">the notes</a> and <a href="https://example.org/y">https://example.org/y</a>.</p>` +
				`<figure><img src="` + ImageURL(a) + `"><figcaption>A 30° ramp</figcaption></figure>` +
				`<figure><img src="` + ImageURL(b) + `"></figure>`,
			want: "Ramp\n\nRead & answer:\nis a < b?\n\n- one\n- two\n  - deep\n\n1. first\n2. second\n\n" +
				"See the notes (https://example.org/x) and https://example.org/y.\n\n[Image 1: A 30° ramp]\n\n[Image 2]",
			wantIDs: []uuid.UUID{a, b},
		},
		{name: "plain text from before", html: "  Plain text\nfrom before  ", want: "Plain text\nfrom before"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text, ids := InstructionsText(c.html)
			if text != c.want {
				t.Fatalf("text:\n%s\nwant:\n%s", text, c.want)
			}
			if len(ids) != len(c.wantIDs) {
				t.Fatalf("ids %v, want %v", ids, c.wantIDs)
			}
			for i := range ids {
				if ids[i] != c.wantIDs[i] {
					t.Fatalf("ids %v, want %v", ids, c.wantIDs)
				}
			}
		})
	}
}
