import { describe, it, expect } from "bun:test";
import { insertAt, matchesAgent, previewPrompt, tasksLabel } from "@/lib/agents";
import type { TutorAgent } from "@/types/agent.types";

const agent = (over: Partial<TutorAgent> = {}): TutorAgent => ({
  id: "a1", code: "AGT-0001", name: "Socratic tutor", description: "Asks, never tells.",
  persona: "You are patient.", approach: "", guardrails: "Never give answers.", response_style: "",
  owner_id: null, owner_name: null, owner_role: null, is_shared: true, is_default: false,
  tasks_count: 0, created_at: "", updated_at: "", ...over,
});

describe("previewPrompt", () => {
  // Same shape as the API's service.AssemblePrompt, which its own tests pin.
  it("adds the context and only the sections that have text", () => {
    expect(previewPrompt({ persona: " You are patient. ", approach: "  ", guardrails: "Never give answers.", response_style: "" }))
      .toBe(
        'Context\nYou are tutoring a student in the course "{course_name}" on the task "{task_title}". ' +
        "Task instructions: {task_instructions}" +
        "\n\n## Persona\nYou are patient." +
        "\n\n## Guardrails\nNever give answers.",
      );
  });

  it("keeps the section order whatever is filled", () => {
    const p = previewPrompt({ persona: "P", approach: "A", guardrails: "G", response_style: "R" });
    const order = ["## Persona", "## Teaching approach", "## Guardrails", "## Response style"].map((h) => p.indexOf(h));
    expect(order).toEqual([...order].sort((a, b) => a - b));
    expect(order.every((i) => i > 0)).toBe(true);
  });
});

describe("insertAt", () => {
  it("inserts at the caret", () => {
    expect(insertAt("Hello world", "{x} ", 6, 6)).toEqual({ value: "Hello {x} world", caret: 10 });
  });
  it("replaces the selection", () => {
    expect(insertAt("Hello world", "{x}", 6, 11)).toEqual({ value: "Hello {x}", caret: 9 });
  });
  it("clamps a stale selection to the text", () => {
    expect(insertAt("abc", "!", 10, 20)).toEqual({ value: "abc!", caret: 4 });
    expect(insertAt("abc", "!", 2, 1)).toEqual({ value: "ab!c", caret: 3 });
  });
});

describe("matchesAgent", () => {
  it("matches name, description and prompt text, ignoring case", () => {
    expect(matchesAgent(agent(), "socratic")).toBe(true);
    expect(matchesAgent(agent(), "NEVER TELLS")).toBe(true);
    expect(matchesAgent(agent(), "give answers")).toBe(true);
    expect(matchesAgent(agent(), "  ")).toBe(true);
    expect(matchesAgent(agent(), "chemistry")).toBe(false);
  });
  it("handles an agent without a description", () => {
    expect(matchesAgent(agent({ description: null }), "asks")).toBe(false);
  });
});

describe("tasksLabel", () => {
  it("counts in words", () => {
    expect(tasksLabel(0)).toBe("No task uses this agent");
    expect(tasksLabel(1)).toBe("1 task uses this agent");
    expect(tasksLabel(4)).toBe("4 tasks use this agent");
  });
});
