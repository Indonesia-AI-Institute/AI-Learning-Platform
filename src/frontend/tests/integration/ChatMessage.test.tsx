import { describe, it, expect } from "bun:test";
import { render, screen } from "@testing-library/react";
import { ChatMessage, STOPPED_NOTE } from "@/components/chat/ChatMessage";

const reply = (content: string, extra: Record<string, unknown> = {}) => ({
  role: "assistant" as const, content, created_at: "2026-12-23T09:11:10Z", ...extra,
});

// The bug report of 23 Dec: equations written one per line ran together in
// one paragraph, and a reply cut off by a reload looked whole.
describe("ChatMessage, tutor reply", () => {
  const maths = [
    { name: "consecutive $$ lines: one display block each", content: "Cari $c$!\n$$ c^2 = 3^2 + 4^2 $$\n$$ c^2 = 9 + 16 $$\n$$ c = 5 $$", blocks: 3 },
    { name: "a $$ inside a sentence stays inline", content: "So $$x$$ holds", blocks: 0 },
    { name: "\\[ \\] on its own line: a block", content: "\\[ a^2 + b^2 = c^2 \\]", blocks: 1 },
  ];
  for (const c of maths) {
    it(c.name, () => {
      const { container } = render(<ChatMessage message={reply(c.content)} />);
      expect(container.querySelectorAll(".katex-display").length).toBe(c.blocks);
    });
  }

  const stopped = [
    { name: "a stopped reply says so", stopped: true, note: true },
    { name: "a finished reply has no note", stopped: undefined, note: false },
  ];
  for (const c of stopped) {
    it(c.name, () => {
      render(<ChatMessage message={reply("| 5 - 12 - 13 | 10-2", { stopped: c.stopped })} />);
      expect(screen.queryByText(STOPPED_NOTE) !== null).toBe(c.note);
    });
  }
});
