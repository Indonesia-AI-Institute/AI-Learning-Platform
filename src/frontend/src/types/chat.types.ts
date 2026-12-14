/** A student's status on a task (PRD p.7), derived by the API. */
export type ChatStatus = "not_started" | "in_progress" | "completed";

/** Why a chat takes no new messages (PRD p.26). */
export type ReadOnlyReason = "completed" | "task_ended" | "class_ended";

/** A student's one chat on a task (PRD p.6, D-024). */
export interface ChatSession {
  id: string;
  student_id: string;
  task_id: string;
  task_title: string | null;
  status: ChatStatus;
  completed_at: string | null;
  completed_by: "student" | "task_end" | null;
  /** Set when the chat takes no messages, with the note to show. */
  read_only_reason?: ReadOnlyReason | null;
  read_only_note?: string | null;
  ends_at?: string | null;
  created_at: string;
  updated_at?: string;
}

export interface ChatMessage {
  role: "user" | "assistant" | "system";
  content: string;
  created_at: string;
}

export interface ChatHistoryResponse {
  session_id: string;
  messages: ChatMessage[];
}