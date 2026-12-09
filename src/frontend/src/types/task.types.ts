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
}

/** A new task (PRD p.6–7): title 3–120, an agent. */
export interface TaskInput {
  title: string;
  description: string | null;
  due_date?: string | null;
  agent_id: string;
}
