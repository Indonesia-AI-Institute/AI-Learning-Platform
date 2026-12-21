// Task instructions are sanitised HTML (D-009). The Go API cleans them on
// save; the web app reads them only through this allowlist, into plain
// data that components turn into React elements. Nothing here, or
// anywhere else, puts stored HTML into the DOM as HTML.

/** Tags kept, mirroring the API's allowlist (service/instructions.go). */
const BLOCK_TAGS = ["p", "h2", "h3", "h4", "ul", "ol", "li", "figure", "figcaption"] as const;
const INLINE_TAGS = ["strong", "b", "em", "i", "br", "a"] as const;
/** A literacy question adds quotes and tables (service/literacy_question_html.go). */
const QUESTION_TAGS = ["blockquote", "table", "thead", "tbody", "tr", "th", "td"] as const;
export type RichTag = (typeof BLOCK_TAGS)[number] | (typeof INLINE_TAGS)[number] | (typeof QUESTION_TAGS)[number];

/** Which stored HTML this is: a task's instructions or a literacy
 *  question's text. Each has its own tags and its own image path. */
export type RichVariant = "task" | "literacy";

const UUID = "([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})";
const RULES: Record<RichVariant, { allowed: Set<string>; imageSrc: RegExp }> = {
  task: { allowed: new Set<string>([...BLOCK_TAGS, ...INLINE_TAGS]), imageSrc: new RegExp(`^/task-images/${UUID}$`) },
  literacy: {
    allowed: new Set<string>([...BLOCK_TAGS, ...INLINE_TAGS, ...QUESTION_TAGS]),
    imageSrc: new RegExp(`^/literacy-images/${UUID}$`),
  },
};
const SAFE_HREF = /^(https?:\/\/|mailto:)/i;

export type RichNode =
  | { kind: "text"; text: string }
  | { kind: "image"; id: string; alt: string }
  | { kind: "element"; tag: RichTag; href?: string; children: RichNode[] };

/** The stored path of a task image, as the instructions hold it. */
export const imagePath = (id: string) => `/task-images/${id}`;
/** The stored path of a literacy question's image. */
export const literacyImagePath = (id: string) => `/literacy-images/${id}`;

/** True for instructions written before the editor (no tags). */
const isPlainText = (s: string) => !s.trimStart().startsWith("<");

function parseBody(html: string): HTMLElement {
  return new DOMParser().parseFromString(`<!doctype html><body>${html}</body>`, "text/html").body;
}

function walker(variant: RichVariant) {
  const { allowed, imageSrc } = RULES[variant];
  const walk = (node: Node): RichNode[] => {
    if (node.nodeType === Node.TEXT_NODE) {
      return node.textContent ? [{ kind: "text", text: node.textContent }] : [];
    }
    if (node.nodeType !== Node.ELEMENT_NODE) return [];
    const el = node as Element;
    const tag = el.tagName.toLowerCase();
    const children = () => Array.from(el.childNodes).flatMap(walk);
    if (tag === "img") {
      const m = imageSrc.exec(el.getAttribute("src") ?? "");
      return m ? [{ kind: "image", id: m[1], alt: el.getAttribute("alt") ?? "" }] : [];
    }
    // Content of a tag we do not know is kept as text, like the API does,
    // except where it can only be code or markup.
    if (tag === "script" || tag === "style" || tag === "template") return [];
    if (!allowed.has(tag)) return children();
    if (tag === "a") {
      const href = el.getAttribute("href") ?? "";
      return SAFE_HREF.test(href) ? [{ kind: "element", tag: "a", href, children: children() }] : children();
    }
    return [{ kind: "element", tag: tag as RichTag, children: children() }];
  };
  return walk;
}

/** The instructions as a tree of allowed nodes. Plain text from before the
 *  editor becomes paragraphs. */
export function parseInstructions(stored: string | null | undefined, variant: RichVariant = "task"): RichNode[] {
  if (!stored || !stored.trim()) return [];
  if (isPlainText(stored)) {
    return stored
      .trim()
      .split(/\n\s*\n/)
      .map((block) => ({
        kind: "element" as const,
        tag: "p" as const,
        children: block.split("\n").flatMap((line, i): RichNode[] =>
          i === 0 ? [{ kind: "text", text: line }] : [{ kind: "element", tag: "br", children: [] }, { kind: "text", text: line }],
        ),
      }));
  }
  return Array.from(parseBody(stored).childNodes).flatMap(walker(variant));
}

function textOf(nodes: RichNode[]): string {
  return nodes
    .map((n) => {
      if (n.kind === "text") return n.text;
      if (n.kind === "image") return "";
      if (n.tag === "br") return " ";
      const inner = textOf(n.children);
      return ["p", "h2", "h3", "h4", "li", "figcaption", "ul", "ol", "figure", "blockquote", "tr", "th", "td"].includes(n.tag)
        ? ` ${inner} `
        : inner;
    })
    .join("");
}

/** The instructions as one line of text, for excerpts and search. */
export function instructionsText(stored: string | null | undefined, variant: RichVariant = "task"): string {
  return textOf(parseInstructions(stored, variant)).replace(/\s+/g, " ").trim();
}

/** The image ids the instructions show, in order. */
export function imageIds(stored: string | null | undefined, variant: RichVariant = "task"): string[] {
  const out: string[] = [];
  const visit = (nodes: RichNode[]) =>
    nodes.forEach((n) => {
      if (n.kind === "image") out.push(n.id);
      else if (n.kind === "element") visit(n.children);
    });
  visit(parseInstructions(stored, variant));
  return out;
}

/** Whether the editor's content counts as instructions: some text, or an
 *  image (PRD p.7: instructions are required). */
export function hasInstructions(html: string): boolean {
  const body = parseBody(html);
  return (body.textContent ?? "").replace(/ /g, " ").trim() !== "" || body.querySelector("img") !== null;
}

/** Rewrites every <img src> through map (unknown sources are left alone).
 *  The editor shows images by blob: URL; the API stores /task-images/<id>. */
export function mapImageSources(html: string, map: (src: string) => string | undefined): string {
  if (!html || isPlainText(html)) return html;
  const body = parseBody(html);
  body.querySelectorAll("img").forEach((img) => {
    const next = map(img.getAttribute("src") ?? "");
    if (next !== undefined) img.setAttribute("src", next);
  });
  return body.innerHTML;
}

/** Plain text from before the editor, as the editor's HTML. */
export function toEditorHtml(stored: string | null | undefined): string {
  if (!stored) return "";
  if (!isPlainText(stored)) return stored;
  const esc = (s: string) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  return stored
    .trim()
    .split(/\n\s*\n/)
    .map((b) => `<p>${b.split("\n").map(esc).join("<br>")}</p>`)
    .join("");
}

export const TASK_IMAGE_TYPES = ["image/png", "image/jpeg", "image/webp"];
export const MAX_TASK_IMAGE_BYTES = 5 * 1024 * 1024;
export const MAX_TASK_IMAGES = 10;
export const MSG_TASK_IMAGE = "Images must be PNG, JPG or WebP.";
// PRD p.35: a file over the limit names it, in the PRD's sentence.
export const MSG_TASK_IMAGE_SIZE = "Images must be 5 MB or smaller.";
export const MSG_TOO_MANY_IMAGES = "A task can have up to 10 images.";
export const MSG_NO_INSTRUCTIONS = "Enter the instructions for students.";

/** The error for an image the editor is about to upload, or null. */
export function checkTaskImage(file: { type: string; size: number }, imagesSoFar: number): string | null {
  if (!TASK_IMAGE_TYPES.includes(file.type) || file.size === 0) return MSG_TASK_IMAGE;
  if (file.size > MAX_TASK_IMAGE_BYTES) return MSG_TASK_IMAGE_SIZE;
  if (imagesSoFar >= MAX_TASK_IMAGES) return MSG_TOO_MANY_IMAGES;
  return null;
}

// A literacy question (A-7, D-026): its rules, as service/literacy_bank.go.
export const MAX_QUESTION_IMAGES = 10;
export const MSG_QUESTION_IMAGES = "A question can have up to 10 images.";

/** The images in the editor's HTML that have no alt text (D-026: alt text
 *  is required on every image of a question). */
export function imagesWithoutAlt(html: string): number {
  if (!html || isPlainText(html)) return 0;
  return Array.from(parseBody(html).querySelectorAll("img")).filter((img) => !(img.getAttribute("alt") ?? "").trim()).length;
}
