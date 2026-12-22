import axios from "axios";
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
export const AGENT_VARIABLES = ["{class_name}", "{task_title}", "{task_instructions}", "{student_name}"] as const;

/**
 * The prompt the tutor receives, as the API assembles it
 * (service.AssemblePrompt in src/backend-go), with the chat's details left
 * as placeholders. Empty sections are left out, as the API leaves them out.
 */
export function previewPrompt(agent: Pick<AgentInput, AgentSection>): string {
  let out =
    'Context\nYou are tutoring a student in the class "{class_name}" on the task "{task_title}". ' +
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

/** Which agents page: the admin's (every agent, Shared ones they write) or
 *  a teacher's (Shared ones to view, their own Private ones to write). */
export type AgentScope = "admin" | "teacher";

export interface AgentActions {
  edit: boolean;
  /** Shown; may still be disabled (the default agent). */
  delete: boolean;
  makeDefault: boolean;
  /** The task count on the card. A teacher sees it only on their own (D-025 Q-3). */
  taskCount: boolean;
}

/**
 * What a card offers. A teacher's list holds Shared agents and their own
 * Private ones only (the API's `GET /agents`), so Private means theirs
 * (PRD T-15, D-025). View and Duplicate are always offered.
 */
export function agentActions(agent: Pick<TutorAgent, "is_shared" | "is_default">, scope: AgentScope): AgentActions {
  if (scope === "admin") return { edit: true, delete: true, makeDefault: !agent.is_default, taskCount: true };
  const mine = !agent.is_shared;
  return { edit: mine, delete: mine, makeDefault: false, taskCount: mine };
}

/** Why an agent cannot be deleted now, or null (PRD p.8: blocked while any task uses it). */
export function deleteBlocker(agent: Pick<TutorAgent, "is_default" | "tasks_count">): string | null {
  if (agent.is_default) return "Make another agent the default before deleting this one.";
  const n = agent.tasks_count;
  if (n > 0) return `${n} ${n === 1 ? "task uses" : "tasks use"} it. Give ${n === 1 ? "that task" : "those tasks"} another agent first.`;
  return null;
}

/** The note under the agent form about who can see and change the agent. */
export function visibilityNote(agent: Pick<TutorAgent, "is_shared" | "owner_name"> | null, scope: AgentScope): string {
  if (scope === "admin") {
    return !agent || agent.is_shared
      ? "Agents you create are shared: all teachers can see and use them, but only admins can edit them."
      : `Created by ${agent.owner_name ?? "a teacher"} and private to them. As an admin you can edit or delete it, or make it the default from its card to share it with all teachers.`;
  }
  return agent?.is_shared
    ? "This agent is shared by an admin. You can use it but not edit it. Use Duplicate to get your own copy you can change."
    : "Agents you create are private: only you can edit and use them.";
}

/** The API's 409 words when a name is already used in its scope (WP-17). */
export const AGENT_NAME_TAKEN = [
  "An agent with this name already exists.",
  "You already have an agent with this name.",
] as const;

/** The name-taken message of a refused save, to show under Name; null otherwise. */
export function agentNameTaken(error: unknown): string | null {
  if (!axios.isAxiosError(error) || error.response?.status !== 409) return null;
  const detail = error.response.data?.detail;
  return typeof detail === "string" && (AGENT_NAME_TAKEN as readonly string[]).includes(detail) ? detail : null;
}
