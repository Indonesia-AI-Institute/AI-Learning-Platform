import type { ChatStatus } from "./chat.types";
export interface ClassInfo {
  id: string;
  name: string;
}

export interface Task {
  id: string;
  title: string;
  description: string | null;
  due_date: string | null;
  class_id: string;
  class_info?: ClassInfo | null;
  is_active?: boolean;
  /** The tutor agent its chats use (PRD: required). */
  agent_id: string;
  created_at?: string;
  /** When the task ends (E-1: its due date, else its class end). */
  ends_at?: string | null;
  ended?: boolean;
  /** The student's own status and chat (S-4); absent for teachers. */
  my_status?: ChatStatus;
  my_chat_id?: string;
}

/** A new task (PRD p.6–7): title 3–120, an agent. */
export interface TaskInput {
  title: string;
  description: string | null;
  due_date?: string | null;
  agent_id: string;
}
