import { describe, it, expect } from "bun:test";
import { insertAt, matchesAgent, previewPrompt, tasksLabel } from "@/lib/agents";
import type { TutorAgent } from "@/types/agent.types";

const agent = (over: Partial<TutorAgent> = {}): TutorAgent => ({
  id: "a1", code: "AGT-0001", name: "Socratic tutor", description: "Asks, never tells.",
  persona: "You are patient.", approach: "", guardrails: "Never give answers.", response_style: "",
  owner_id: null, owner_name: null, owner_role: null, is_shared: true, is_default: false,
  tasks_count: 0, created_at: "", updated_at: "", ...over,
});

// Same shape as the API's service.AssemblePrompt, which its own tests pin:
// the context, then only the sections that have text, in a fixed order.
describe("previewPrompt", () => {
  const CONTEXT = 'Context\nYou are tutoring a student in the class "{class_name}" on the task "{task_title}". ' +
    "Task instructions: {task_instructions}";
  const cases: { name: string; sections: Parameters<typeof previewPrompt>[0]; want: string }[] = [
    {
      name: "only the sections that have text, trimmed",
      sections: { persona: " You are patient. ", approach: "  ", guardrails: "Never give answers.", response_style: "" },
      want: CONTEXT + "\n\n## Persona\nYou are patient." + "\n\n## Guardrails\nNever give answers.",
    },
    {
      name: "every section, in order",
      sections: { persona: "P", approach: "A", guardrails: "G", response_style: "R" },
      want: CONTEXT + "\n\n## Persona\nP\n\n## Teaching approach\nA\n\n## Guardrails\nG\n\n## Response style\nR",
    },
    {
      name: "nothing filled",
      sections: { persona: "", approach: "", guardrails: "", response_style: "" },
      want: CONTEXT,
    },
  ];
  for (const c of cases) {
    it(c.name, () => expect(previewPrompt(c.sections)).toBe(c.want));
  }
});

describe("insertAt", () => {
  const cases: { name: string; text: string; insert: string; start: number; end: number; want: { value: string; caret: number } }[] = [
    { name: "at the caret", text: "Hello world", insert: "{x} ", start: 6, end: 6, want: { value: "Hello {x} world", caret: 10 } },
    { name: "replaces the selection", text: "Hello world", insert: "{x}", start: 6, end: 11, want: { value: "Hello {x}", caret: 9 } },
    { name: "stale selection past the end", text: "abc", insert: "!", start: 10, end: 20, want: { value: "abc!", caret: 4 } },
    { name: "reversed selection", text: "abc", insert: "!", start: 2, end: 1, want: { value: "ab!c", caret: 3 } },
  ];
  for (const c of cases) {
    it(c.name, () => expect(insertAt(c.text, c.insert, c.start, c.end)).toEqual(c.want));
  }
});

// Name, description and prompt text, ignoring case.
describe("matchesAgent", () => {
  const cases: { name: string; over?: Partial<TutorAgent>; query: string; want: boolean }[] = [
    { name: "name", query: "socratic", want: true },
    { name: "description, upper case", query: "NEVER TELLS", want: true },
    { name: "prompt text", query: "give answers", want: true },
    { name: "blank query matches all", query: "  ", want: true },
    { name: "no match", query: "chemistry", want: false },
    { name: "no description", over: { description: null }, query: "asks", want: false },
  ];
  for (const c of cases) {
    it(c.name, () => expect(matchesAgent(agent(c.over), c.query)).toBe(c.want));
  }
});

describe("tasksLabel", () => {
  const cases: { count: number; want: string }[] = [
    { count: 0, want: "No task uses this agent" },
    { count: 1, want: "1 task uses this agent" },
    { count: 4, want: "4 tasks use this agent" },
  ];
  for (const c of cases) {
    it(String(c.count), () => expect(tasksLabel(c.count)).toBe(c.want));
  }
});
