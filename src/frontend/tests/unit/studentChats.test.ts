import { describe, expect, it } from "bun:test";
import { chatsOpenOn, formatLastActive, myChatRows } from "@/lib/studentChats";
import type { ChatSession } from "@/types/chat.types";

const session = (id: string, task_id: string, at: string, task_title: string | null = null): ChatSession => ({
  id, student_id: "s", task_id, task_title, status: "in_progress", completed_at: null, completed_by: null,
  created_at: "2026-10-01T00:00:00Z", updated_at: at,
});

describe("formatLastActive", () => {
  const cases = [
    { name: "afternoon in Jakarta", iso: "2026-10-12T09:20:00Z", want: "Mon 12 Oct, 16:20" },
    { name: "crosses midnight into the next day", iso: "2026-10-12T18:05:00Z", want: "Tue 13 Oct, 01:05" },
  ];
  for (const c of cases) it(c.name, () => expect(formatLastActive(c.iso)).toBe(c.want));
});

describe("myChatRows", () => {
  const tasks = [{ id: "t1", title: "Inclined planes" }, { id: "t2", title: "Work and power" }];
  const sessions = [
    session("c1", "t1", "2026-10-12T09:20:00Z"),
    session("c2", "t2", "2026-10-14T09:20:00Z", "Work and power"),
    session("c3", "other-class-task", "2026-10-15T09:20:00Z"),
  ];
  const cases = [
    { name: "only this class's tasks, latest first", term: "", want: ["c2", "c1"] },
    { name: "search by task title", term: "INCLINED", want: ["c1"] },
    { name: "no match", term: "chemistry", want: [] },
  ];
  for (const c of cases) {
    it(c.name, () => expect(myChatRows(sessions, tasks, c.term).map((r) => r.id)).toEqual(c.want));
  }

  it("takes the title from the class's task when the session has none", () => {
    expect(myChatRows(sessions, tasks, "")[1].task).toBe("Inclined planes");
  });

  const promptCases = [
    { name: "the API's count (S-8)", count: 7, want: 7 },
    { name: "0 when the API sends none", count: undefined, want: 0 },
  ];
  for (const c of promptCases) {
    it(`prompts: ${c.name}`, () => {
      const rows = myChatRows([{ ...session("c1", "t1", "2026-10-12T09:20:00Z"), prompts_count: c.count }], tasks, "");
      expect(rows[0].prompts).toBe(c.want);
    });
  }
});

describe("chatsOpenOn (SS-1)", () => {
  const cases = [
    { name: "a Monday", day: "2027-01-04", want: "Chats open on Mon 4 Jan" },
    { name: "a Saturday at month end", day: "2026-10-31", want: "Chats open on Sat 31 Oct" },
  ];
  for (const c of cases) it(c.name, () => expect(chatsOpenOn(c.day)).toBe(c.want));
});
