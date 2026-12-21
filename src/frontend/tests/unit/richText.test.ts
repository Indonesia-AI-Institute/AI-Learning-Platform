import { describe, it, expect } from "bun:test";
import {
  checkTaskImage, hasInstructions, imageIds, imagesWithoutAlt, instructionsText, mapImageSources, MSG_TASK_IMAGE, MSG_TASK_IMAGE_SIZE, MSG_TOO_MANY_IMAGES,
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
  // What the editor makes is kept; scripts, unsafe links, foreign images
  // and unknown tags are dropped (their text stays); plain text from
  // before the editor becomes paragraphs; nothing is nothing.
  const cases: { name: string; html: string | null; tags: string[]; absent?: string[] }[] = [
    {
      name: "what the editor makes",
      html: `<h2>Ramp</h2><p><strong>a</strong><em>b</em><b>c</b><i>d</i><br>e</p><ul><li>x</li></ul><ol><li>y</li></ol>` +
        `<p><a href="https://example.org">link</a></p><figure><img src="/task-images/${A}" alt="ramp"><figcaption>A ramp</figcaption></figure>`,
      tags: ["h2", "p", "strong", "em", "b", "i", "br", "ul", "li", "ol", "li", "p", "a", "figure", "img", "figcaption"],
    },
    {
      name: "unsafe and unknown markup dropped",
      html: `<p onclick="x()">hi</p><script>alert(1)</script><style>p{}</style>` +
        `<p><a href="javascript:alert(1)">bad</a> <a href="/admin">rel</a></p>` +
        `<img src="https://evil.example/x.png"><img src="data:image/png;base64,AA"><img src="/task-images/../admin">` +
        `<h1>big</h1><table><tr><td>cell</td></tr></table><iframe></iframe>`,
      tags: ["p", "p"],
      absent: ["onclick", "javascript"],
    },
    { name: "plain text as paragraphs", html: "First line\nsecond\n\nNext <b>not a tag</b>", tags: ["p", "br", "p"] },
    { name: "null", html: null, tags: [] },
    { name: "blank", html: "   ", tags: [] },
  ];
  for (const c of cases) {
    it(c.name, () => {
      const nodes = parseInstructions(c.html);
      expect(tags(nodes)).toEqual(c.tags);
      for (const bad of c.absent ?? []) expect(JSON.stringify(nodes)).not.toContain(bad);
    });
  }

  // An image keeps its id and alt text, wherever it sits.
  const images: { name: string; html: string; want: RichNode }[] = [
    { name: "image in a figure", html: `<figure><img src="/task-images/${A}" alt="ramp"></figure>`, want: { kind: "image", id: A, alt: "ramp" } },
    { name: "image in a paragraph", html: `<p><img src="/task-images/${B}" alt="graph"></p>`, want: { kind: "image", id: B, alt: "graph" } },
  ];
  for (const c of images) {
    it(c.name, () => {
      const parent = parseInstructions(c.html)[0] as Extract<RichNode, { kind: "element" }>;
      expect(parent.children[0]).toEqual(c.want);
    });
  }
});

describe("instructionsText", () => {
  const cases: { name: string; html: string | undefined; want: string }[] = [
    {
      name: "text of dropped markup kept",
      html: `<p onclick="x()">hi</p><script>alert(1)</script><p><a href="javascript:a()">bad</a></p><h1>big</h1>`,
      want: "hi bad big",
    },
    { name: "plain text from before the editor", html: "First line\nsecond\n\nNext <b>not a tag</b>", want: "First line second Next <b>not a tag</b>" },
    { name: "nothing", html: undefined, want: "" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(instructionsText(c.html)).toBe(c.want));
  }
});

describe("imageIds", () => {
  const cases: { name: string; html: string; want: string[] }[] = [
    { name: "in order", html: `<figure><img src="/task-images/${A}"></figure><p>x</p><img src="/task-images/${B}">`, want: [A, B] },
    { name: "none", html: "plain text", want: [] },
  ];
  for (const c of cases) {
    it(c.name, () => expect(imageIds(c.html)).toEqual(c.want));
  }
});

// PRD TS-4: instructions need text or an image.
describe("hasInstructions", () => {
  const cases: { name: string; html: string; want: boolean }[] = [
    { name: "non-breaking space", html: "<p>&nbsp;</p>", want: false },
    { name: "blank with a break", html: "<p> <br> </p>", want: false },
    { name: "text", html: "<p>Read</p>", want: true },
    { name: "an image alone", html: `<figure><img src="blob:x"></figure>`, want: true },
  ];
  for (const c of cases) {
    it(c.name, () => expect(hasInstructions(c.html)).toBe(c.want));
  }
});

describe("mapImageSources", () => {
  const map = (src: string) => (src === "blob:a" ? `/task-images/${A}` : undefined);
  const cases: { name: string; html: string; want: string }[] = [
    { name: "known source mapped, unknown left", html: `<p>x</p><img src="blob:a"><img src="blob:b">`, want: `<p>x</p><img src="/task-images/${A}"><img src="blob:b">` },
    { name: "no images", html: "<p>x</p>", want: "<p>x</p>" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(mapImageSources(c.html, map)).toBe(c.want));
  }
});

// Old plain text becomes editor HTML, escaped; HTML is kept.
describe("toEditorHtml", () => {
  const cases: { name: string; text: string | null; want: string }[] = [
    { name: "plain text escaped into paragraphs", text: "a < b\nc\n\nd", want: "<p>a &lt; b<br>c</p><p>d</p>" },
    { name: "HTML kept", text: "<p>kept</p>", want: "<p>kept</p>" },
    { name: "nothing", text: null, want: "" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(toEditorHtml(c.text)).toBe(c.want));
  }
});

// An image is checked before upload: PNG, JPG or WebP, up to 5 MB, at most
// 10 per task.
describe("checkTaskImage", () => {
  const cases: { name: string; type: string; size: number; count: number; want: string | null }[] = [
    { name: "png", type: "image/png", size: 1000, count: 0, want: null },
    { name: "webp, exactly 5 MB, the 10th", type: "image/webp", size: 5 * 1024 * 1024, count: 9, want: null },
    { name: "gif", type: "image/gif", size: 1000, count: 0, want: MSG_TASK_IMAGE },
    { name: "one byte over 5 MB", type: "image/jpeg", size: 5 * 1024 * 1024 + 1, count: 0, want: MSG_TASK_IMAGE_SIZE },
    { name: "empty", type: "image/png", size: 0, count: 0, want: MSG_TASK_IMAGE },
    { name: "an 11th image", type: "image/png", size: 10, count: 10, want: MSG_TOO_MANY_IMAGES },
  ];
  for (const c of cases) {
    it(c.name, () => expect(checkTaskImage({ type: c.type, size: c.size }, c.count)).toBe(c.want));
  }
});

// D-012: a due day is saved as 23:59 in Asia/Jakarta and read back as the
// Jakarta day.
describe("dueFromDay", () => {
  const cases: { name: string; day: string; want: string | null }[] = [
    { name: "23:59 WIB", day: "2026-12-21", want: "2026-12-21T16:59:00.000Z" },
    { name: "empty", day: "", want: null },
    { name: "not YYYY-MM-DD", day: "21/12/2026", want: null },
  ];
  for (const c of cases) {
    it(c.name, () => expect(dueFromDay(c.day)).toBe(c.want));
  }
});

describe("dayFromDue", () => {
  const cases: { name: string; due: string | null; want: string }[] = [
    { name: "23:59 WIB", due: "2026-12-21T16:59:00Z", want: "2026-12-21" },
    { name: "18:00 UTC is the next day in Jakarta", due: "2026-12-21T18:00:00Z", want: "2026-12-22" },
    { name: "no due date", due: null, want: "" },
    { name: "not a date", due: "nope", want: "" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(dayFromDue(c.due)).toBe(c.want));
  }
});

// A literacy question (D-026): quotes and tables, and its own image path.
// A task keeps neither, and the two image paths never cross.
describe("parseInstructions, literacy variant", () => {
  const html =
    `<blockquote><p>River</p></blockquote><figure class="table"><table><thead><tr><th>Year</th></tr></thead>` +
    `<tbody><tr><td>40</td></tr></tbody></table></figure>` +
    `<figure><img src="/literacy-images/${A}" alt="map"></figure><img src="/task-images/${B}" alt="task">`;
  const cases: { name: string; variant: "task" | "literacy"; tags: string[]; images: string[] }[] = [
    {
      name: "literacy keeps quotes, tables and its images",
      variant: "literacy",
      tags: ["blockquote", "p", "figure", "table", "thead", "tr", "th", "tbody", "tr", "td", "figure", "img"],
      images: [A],
    },
    { name: "a task keeps none of them", variant: "task", tags: ["p", "figure", "figure", "img"], images: [B] },
  ];
  for (const c of cases) {
    it(c.name, () => {
      expect(tags(parseInstructions(html, c.variant))).toEqual(c.tags);
      expect(imageIds(html, c.variant)).toEqual(c.images);
    });
  }
});

describe("imagesWithoutAlt", () => {
  const cases: { name: string; html: string; want: number }[] = [
    { name: "all have alt", html: `<p><img src="/literacy-images/${A}" alt="map"></p>`, want: 0 },
    { name: "missing and blank alt", html: `<img src="x"><img src="y" alt="  "><img src="z" alt="ok">`, want: 2 },
    { name: "plain text", html: "no images", want: 0 },
    { name: "empty", html: "", want: 0 },
  ];
  for (const c of cases) it(c.name, () => expect(imagesWithoutAlt(c.html)).toBe(c.want));
});
