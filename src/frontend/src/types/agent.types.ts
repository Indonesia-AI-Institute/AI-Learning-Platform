import type { UserRole } from "@/types/auth.types";

/**
 * A tutor agent: a named set of instructions that decides how the AI tutor
 * behaves in a task's chats. `code` is the number as the screen shows it
 * (AGT-0001); an admin types it to confirm a delete. `tasks_count` for the
 * default agent includes the tasks that name no agent, since they use it.
 */
export interface TutorAgent {
  id: string;
  code: string;
  name: string;
  description: string | null;
  persona: string;
  approach: string;
  guardrails: string;
  response_style: string;
  /** The web tools' switches (AGENT-FIELDS, D-035): they work only while Admin Settings has the tool on. */
  web_search: boolean;
  web_fetch: boolean;
  owner_id: string | null;
  owner_name: string | null;
  owner_role: UserRole | null;
  is_shared: boolean;
  is_default: boolean;
  tasks_count: number;
  created_at: string;
  updated_at: string;
}

/** The editable part of an agent, as POST/PUT /admin/agents take it. */
export interface AgentInput {
  name: string;
  description: string | null;
  persona: string;
  approach: string;
  guardrails: string;
  response_style: string;
  web_search: boolean;
  web_fetch: boolean;
}

/** GET /agents/web-tools: whether Admin Settings has each web tool on. */
export interface AgentWebTools {
  search: boolean;
  fetch: boolean;
}
