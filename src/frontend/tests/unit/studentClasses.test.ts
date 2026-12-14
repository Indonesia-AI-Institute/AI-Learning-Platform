import { describe, expect, it } from "bun:test";
import { countByState, matchesStudentClass, tileOf } from "@/lib/studentClasses";
import type { Class, ClassState } from "@/types/class.types";
import type { ChatStatus } from "@/types/chat.types";

const cls = (over: Partial<Class> = {}): Class => ({
  id: "c-1", code: "CLS-0001", name: "Physics 11-A", description: "Grade 11 physics",
  owner_id: "t-1", owner: { id: "t-1", full_name: "Hendra Wijaya" } as Class["owner"],
  start_date: "2026-07-13", end_date: "2026-12-18", state: "active", created_at: null, ...over,
});

describe("tileOf", () => {
  const cases: { name: string; statuses: (ChatStatus | undefined)[]; want: [number, number, number] }[] = [
    { name: "no tasks", statuses: [], want: [0, 0, 0] },
    { name: "none completed", statuses: ["not_started", "in_progress"], want: [2, 0, 2] },
    { name: "some completed", statuses: ["completed", "in_progress", "completed"], want: [3, 2, 1] },
    { name: "a task without a status counts as open", statuses: [undefined, "completed"], want: [2, 1, 1] },
  ];
  for (const c of cases) {
    it(c.name, () => {
      const t = tileOf(cls(), c.statuses.map((s) => ({ my_status: s })));
      expect([t.tasks, t.completed, t.open]).toEqual(c.want);
    });
  }
});

describe("matchesStudentClass", () => {
  const tile = tileOf(cls(), []);
  const cases = [
    { name: "empty term", term: "  ", want: true },
    { name: "class name", term: "physics 11", want: true },
    { name: "teacher", term: "WIJAYA", want: true },
    { name: "description", term: "grade 11", want: true },
    { name: "no match", term: "chemistry", want: false },
  ];
  for (const c of cases) it(c.name, () => expect(matchesStudentClass(tile, c.term)).toBe(c.want));

  it("a class without owner or description", () => {
    expect(matchesStudentClass(tileOf(cls({ owner: null, description: null }), []), "hendra")).toBe(false);
  });
});

describe("countByState", () => {
  const cases: { name: string; states: ClassState[]; want: Record<string, number> }[] = [
    { name: "none", states: [], want: { all: 0, upcoming: 0, active: 0, ended: 0 } },
    { name: "mixed", states: ["active", "ended", "active", "upcoming"], want: { all: 4, upcoming: 1, active: 2, ended: 1 } },
  ];
  for (const c of cases) {
    it(c.name, () => expect(countByState(c.states.map((s) => tileOf(cls({ state: s }), [])))).toEqual(c.want));
  }
});
