import type { AgentInput, TutorAgent } from "@/types/agent.types";

export type AgentSection = "persona" | "approach" | "guardrails" | "response_style";

/** The four sections, in prompt order, with the screen's wording. */
export const AGENT_SECTIONS: { key: AgentSection; heading: string; title: string; hint: string }[] = [
  { key: "persona", heading: "Persona", title: "1. Persona", hint: "Who the tutor is and how it sounds" },
  { key: "approach", heading: "Teaching approach", title: "2. Teaching approach", hint: "How it helps: hints, questions, steps" },
  { key: "guardrails", heading: "Guardrails", title: "3. Guardrails", hint: "What it must never do" },
  { key: "response_style", heading: "Response style", title: "4. Response style", hint: "Length, language and format" },
];

/** Placeholders the API fills in when a chat starts. */
export const AGENT_VARIABLES = ["{course_name}", "{task_title}", "{task_instructions}", "{student_name}"] as const;

/**
 * The prompt the tutor receives, as the API assembles it
 * (service.AssemblePrompt in src/backend-go), with the chat's details left
 * as placeholders. Empty sections are left out, as the API leaves them out.
 */
export function previewPrompt(agent: Pick<AgentInput, AgentSection>): string {
  let out =
    'Context\nYou are tutoring a student in the course "{course_name}" on the task "{task_title}". ' +
    "Task instructions: {task_instructions}";
  for (const s of AGENT_SECTIONS) {
    const text = agent[s.key].trim();
    if (text) out += `\n\n## ${s.heading}\n${text}`;
  }
  return out;
}

/**
 * Inserts `text` into `value` at the selection, replacing what is selected.
 * Returns the new value and where the caret goes.
 */
export function insertAt(value: string, text: string, start: number, end: number): { value: string; caret: number } {
  const from = Math.max(0, Math.min(start, value.length));
  const to = Math.max(from, Math.min(end, value.length));
  return { value: value.slice(0, from) + text + value.slice(to), caret: from + text.length };
}

/** Search by name, description or any prompt section, case ignored. */
export function matchesAgent(agent: TutorAgent, query: string): boolean {
  const q = query.trim().toLowerCase();
  if (!q) return true;
  return [agent.name, agent.description ?? "", agent.persona, agent.approach, agent.guardrails, agent.response_style]
    .some((field) => field.toLowerCase().includes(q));
}

/** "1 task uses this agent" / "3 tasks use this agent" / "No task uses this agent". */
export function tasksLabel(n: number): string {
  if (n === 0) return "No task uses this agent";
  return n === 1 ? "1 task uses this agent" : `${n} tasks use this agent`;
}
