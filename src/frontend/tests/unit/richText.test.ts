import { describe, it, expect } from "bun:test";
import {
  checkTaskImage, hasInstructions, imageIds, instructionsText, mapImageSources, MSG_TASK_IMAGE, MSG_TOO_MANY_IMAGES,
  parseInstructions, toEditorHtml, type RichNode,
} from "@/lib/richText";
import { dayFromDue, dueFromDay } from "@/lib/catalog";

const A = "11111111-2222-3333-4444-555555555555";
const B = "66666666-7777-8888-9999-aaaaaaaaaaaa";

/** Every tag in the tree, for asserting what survived. */
function tags(nodes: RichNode[]): string[] {
  return nodes.flatMap((n) => (n.kind === "element" ? [n.tag, ...tags(n.children)] : n.kind === "image" ? ["img"] : []));
}

describe("parseInstructions (D-009 allowlist)", () => {
  it("keeps what the editor makes", () => {
    const nodes = parseInstructions(
      `<h2>Ramp</h2><p><strong>a</strong><em>b</em><b>c</b><i>d</i><br>e</p><ul><li>x</li></ul><ol><li>y</li></ol>` +
        `<p><a href="https://example.org">link</a></p><figure><img src="/task-images/${A}" alt="ramp"><figcaption>A ramp</figcaption></figure>`,
    );
    expect(tags(nodes)).toEqual(["h2", "p", "strong", "em", "b", "i", "br", "ul", "li", "ol", "li", "p", "a", "figure", "img", "figcaption"]);
    const fig = nodes.at(-1) as Extract<RichNode, { kind: "element" }>;
    expect(fig.children[0]).toEqual({ kind: "image", id: A, alt: "ramp" });
  });

  it("drops scripts, unsafe links, foreign images and unknown tags but keeps their text", () => {
    const nodes = parseInstructions(
      `<p onclick="x()">hi</p><script>alert(1)</script><style>p{}</style>` +
        `<p><a href="javascript:alert(1)">bad</a> <a href="/admin">rel</a></p>` +
        `<img src="https://evil.example/x.png"><img src="data:image/png;base64,AA"><img src="/task-images/../admin">` +
        `<h1>big</h1><table><tr><td>cell</td></tr></table><iframe></iframe>`,
    );
    expect(tags(nodes)).toEqual(["p", "p"]);
    const text = instructionsText(`<p onclick="x()">hi</p><script>alert(1)</script><p><a href="javascript:a()">bad</a></p><h1>big</h1>`);
    expect(text).toBe("hi bad big");
    expect(JSON.stringify(nodes)).not.toContain("onclick");
    expect(JSON.stringify(nodes)).not.toContain("javascript");
  });

  it("reads plain text from before the editor as paragraphs", () => {
    const nodes = parseInstructions("First line\nsecond\n\nNext <b>not a tag</b>");
    expect(tags(nodes)).toEqual(["p", "br", "p"]);
    expect(instructionsText("First line\nsecond\n\nNext <b>not a tag</b>")).toBe("First line second Next <b>not a tag</b>");
  });

  it("is empty for nothing", () => {
    expect(parseInstructions(null)).toEqual([]);
    expect(parseInstructions("   ")).toEqual([]);
    expect(instructionsText(undefined)).toBe("");
  });
});

describe("helpers", () => {
  it("lists image ids in order", () => {
    expect(imageIds(`<figure><img src="/task-images/${A}"></figure><p>x</p><img src="/task-images/${B}">`)).toEqual([A, B]);
    expect(imageIds("plain text")).toEqual([]);
  });

  it("needs text or an image (PRD TS-4)", () => {
    expect(hasInstructions("<p>&nbsp;</p>")).toBe(false);
    expect(hasInstructions("<p> <br> </p>")).toBe(false);
    expect(hasInstructions("<p>Read</p>")).toBe(true);
    expect(hasInstructions(`<figure><img src="blob:x"></figure>`)).toBe(true);
  });

  it("maps image sources and leaves unknown ones", () => {
    const out = mapImageSources(`<p>x</p><img src="blob:a"><img src="blob:b">`, (s) => (s === "blob:a" ? `/task-images/${A}` : undefined));
    expect(out).toBe(`<p>x</p><img src="/task-images/${A}"><img src="blob:b">`);
  });

  it("turns old plain text into editor HTML, escaped", () => {
    expect(toEditorHtml("a < b\nc\n\nd")).toBe("<p>a &lt; b<br>c</p><p>d</p>");
    expect(toEditorHtml("<p>kept</p>")).toBe("<p>kept</p>");
    expect(toEditorHtml(null)).toBe("");
  });

  it("checks an image before upload: type, 5 MB, 10 images", () => {
    expect(checkTaskImage({ type: "image/png", size: 1000 }, 0)).toBeNull();
    expect(checkTaskImage({ type: "image/webp", size: 5 * 1024 * 1024 }, 9)).toBeNull();
    expect(checkTaskImage({ type: "image/gif", size: 1000 }, 0)).toBe(MSG_TASK_IMAGE);
    expect(checkTaskImage({ type: "image/jpeg", size: 5 * 1024 * 1024 + 1 }, 0)).toBe(MSG_TASK_IMAGE);
    expect(checkTaskImage({ type: "image/png", size: 0 }, 0)).toBe(MSG_TASK_IMAGE);
    expect(checkTaskImage({ type: "image/png", size: 10 }, 10)).toBe(MSG_TOO_MANY_IMAGES);
  });
});

describe("due dates (D-012: 23:59 Asia/Jakarta)", () => {
  it("saves a day as 23:59 WIB", () => {
    expect(dueFromDay("2026-12-21")).toBe("2026-12-21T16:59:00.000Z");
    expect(dueFromDay("")).toBeNull();
    expect(dueFromDay("21/12/2026")).toBeNull();
  });

  it("reads the Jakarta day back", () => {
    expect(dayFromDue("2026-12-21T16:59:00Z")).toBe("2026-12-21");
    // 18:00 UTC is already the next day in Jakarta.
    expect(dayFromDue("2026-12-21T18:00:00Z")).toBe("2026-12-22");
    expect(dayFromDue(null)).toBe("");
    expect(dayFromDue("nope")).toBe("");
  });
});
