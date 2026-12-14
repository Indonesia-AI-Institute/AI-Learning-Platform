import { describe, it, expect } from "bun:test";
import {
  CHAT_ACTION, STATUS_LABEL, canComplete, canOpenChat,
} from "@/lib/taskStatus";
import type { ChatStatus } from "@/types/chat.types";

// PRD S-4, S-5: the chip and the one chat action per status.
describe("status chip and action (S-4, S-5)", () => {
  const cases: { status: ChatStatus; label: string; action: string; complete: boolean }[] = [
    { status: "not_started", label: "Not started", action: "Start chat", complete: false },
    { status: "in_progress", label: "In progress", action: "Continue chat", complete: true },
    { status: "completed", label: "Completed", action: "View chat", complete: false },
  ];
  for (const c of cases) {
    it(c.status, () => {
      expect(STATUS_LABEL[c.status]).toBe(c.label);
      expect(CHAT_ACTION[c.status]).toBe(c.action);
      expect(canComplete(c.status)).toBe(c.complete);
    });
  }
});

// PRD p.7: a student who never started gets no chat once the task ended.
describe("canOpenChat", () => {
  const cases: { name: string; status: ChatStatus; chatId?: string; ended: boolean; want: boolean }[] = [
    { name: "not started, open task", status: "not_started", ended: false, want: true },
    { name: "not started, ended, no chat", status: "not_started", ended: true, want: false },
    { name: "opened but empty, ended: still readable", status: "not_started", chatId: "c-1", ended: true, want: true },
    { name: "completed by the end", status: "completed", chatId: "c-1", ended: true, want: true },
    { name: "in progress", status: "in_progress", chatId: "c-1", ended: false, want: true },
  ];
  for (const c of cases) {
    it(c.name, () => {
      expect(canOpenChat(c.status, c.chatId, c.ended)).toBe(c.want);
    });
  }
});
