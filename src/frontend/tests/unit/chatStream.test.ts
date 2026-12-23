import { describe, expect, it } from "bun:test";
import {
  CHAT_IMAGE_SIZE_ERROR, CHAT_IMAGE_TYPE_ERROR, chatImageError, counterText, messageLength, normalizeMaths, readEvents,
  type StreamEvent,
} from "@/lib/chatStream";

describe("counterText (PRD p.24 Message length)", () => {
  const cases = [
    { name: "short: no counter", text: "hi", want: null },
    { name: "3,599: no counter yet", text: "a".repeat(3599), want: null },
    { name: "3,600: shows", text: "a".repeat(3600), want: "3,600 / 4,000" },
    { name: "over the limit", text: "a".repeat(4001), want: "4,001 / 4,000" },
    { name: "surrounding spaces do not count", text: `  ${"a".repeat(3600)}  `, want: "3,600 / 4,000" },
  ];
  for (const c of cases) it(c.name, () => expect(counterText(c.text)).toBe(c.want));
});

describe("messageLength", () => {
  const cases = [
    { name: "ascii", text: "abc", want: 3 },
    { name: "an emoji is one character, as the API counts", text: "😀😀", want: 2 },
    { name: "trimmed", text: "  x \n", want: 1 },
  ];
  for (const c of cases) it(c.name, () => expect(messageLength(c.text)).toBe(c.want));
});

describe("chatImageError (D-031 Q-1)", () => {
  const MB = 1024 * 1024;
  const cases = [
    { name: "png", file: { type: "image/png", size: MB }, want: null },
    { name: "jpg at exactly 5 MB", file: { type: "image/jpeg", size: 5 * MB }, want: null },
    { name: "too big", file: { type: "image/png", size: 5 * MB + 1 }, want: CHAT_IMAGE_SIZE_ERROR },
    { name: "gif", file: { type: "image/gif", size: 10 }, want: CHAT_IMAGE_TYPE_ERROR },
    { name: "pdf", file: { type: "application/pdf", size: 10 }, want: CHAT_IMAGE_TYPE_ERROR },
  ];
  for (const c of cases) it(c.name, () => expect(chatImageError(c.file)).toBe(c.want));
});

describe("normalizeMaths", () => {
  const cases = [
    { name: "inline \\( \\)", in: "So \\(x^2\\) holds", want: "So $x^2$ holds" },
    { name: "display \\[ \\] inside a sentence", in: "So \\[\\frac{a}{b}\\] holds", want: "So $$\\frac{a}{b}$$ holds" },
    { name: "display \\[ \\] on its own line becomes a block", in: "\\[\\frac{a}{b}\\]", want: "\n$$\n\\frac{a}{b}\n$$\n" },
    { name: "dollars inside a sentence untouched", in: "$a$ and $$b$$", want: "$a$ and $$b$$" },
    { name: "inline code untouched", in: "`\\(x\\)` and \\(y\\)", want: "`\\(x\\)` and $y$" },
    { name: "code block untouched", in: "```\n\\[z\\]\n```", want: "```\n\\[z\\]\n```" },
    { name: "a $$ line inside a code block untouched", in: "```\n$$ x $$\n```", want: "```\n$$ x $$\n```" },
    // The reply in the bug report: one equation per line, no blank lines.
    {
      name: "equations on consecutive lines each become a block",
      in: "Cari $c$!\n$$ c^2 = 3^2 + 4^2 $$\n$$ c^2 = 25 $$\n*(3-4-5)*",
      want: "Cari $c$!\n\n$$\nc^2 = 3^2 + 4^2\n$$\n\n\n$$\nc^2 = 25\n$$\n\n*(3-4-5)*",
    },
    { name: "indentation is kept (a list item)", in: "*   x\n    $$ a = 1 $$", want: "*   x\n\n    $$\n    a = 1\n    $$\n" },
    { name: "an already fenced block is left as is", in: "$$\nx\n$$", want: "$$\nx\n$$" },
  ];
  for (const c of cases) it(c.name, () => expect(normalizeMaths(c.in)).toBe(c.want));
});

function body(chunks: string[]): ReadableStream<Uint8Array> {
  return new ReadableStream({
    start(ctrl) {
      for (const c of chunks) ctrl.enqueue(new TextEncoder().encode(c));
      ctrl.close();
    },
  });
}

describe("readEvents", () => {
  const cases: { name: string; chunks: string[]; want: StreamEvent[] }[] = [
    { name: "tokens keep spaces and newlines", chunks: ['data: {"t":" a"}\n\ndata: {"t":"\\n"}\n\n'], want: [{ t: " a" }, { t: "\n" }] },
    { name: "an event split across chunks", chunks: ['data: {"t":"he', 'llo"}\n\ndata: {"done":true}\n\n'], want: [{ t: "hello" }, { done: true }] },
    { name: "error event", chunks: ['data: {"error":"The tutor could not reply. Try again."}\n\n'], want: [{ error: "The tutor could not reply. Try again." }] },
    { name: "malformed and non-data lines skipped", chunks: [": ping\n\ndata: nope\n\ndata: {\"t\":\"x\"}\n\n"], want: [{ t: "x" }] },
  ];
  for (const c of cases) {
    it(c.name, async () => {
      const got: StreamEvent[] = [];
      for await (const ev of readEvents(body(c.chunks))) got.push(ev);
      expect(got).toEqual(c.want);
    });
  }
});
