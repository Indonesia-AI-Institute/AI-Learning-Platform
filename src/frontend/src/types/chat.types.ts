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
  /** How many messages the student has sent (PRD S-8, D-031 Q-4). */
  prompts_count?: number;
  /** The Chat model takes images, so the composer offers Attach (D-031 Q-1). */
  accepts_images?: boolean;
  created_at: string;
  updated_at?: string;
}

/** A web page a tutor reply's tools brought in (D-035). */
export interface WebSource {
  kind: "search" | "fetch";
  title: string;
  url: string;
}

export interface ChatMessage {
  id?: string;
  role: "user" | "assistant" | "system";
  content: string;
  created_at: string;
  /** The student's images: API paths (/chat-images/<id>) or, before the
   *  history comes back, the composer's blob: previews (D-031 Q-1). */
  images?: string[];
  /** The tutor reply's web sources, when it used the web (D-035). */
  sources?: WebSource[];
  /** A tutor reply cut off before it finished (Stop, a reload, a lost
   *  connection): shown as partial. */
  stopped?: boolean;
}

/** An image uploaded for the next message. */
export interface UploadedChatImage {
  id: string;
  url: string;
}

export interface ChatHistoryResponse {
  session_id: string;
  messages: ChatMessage[];
}