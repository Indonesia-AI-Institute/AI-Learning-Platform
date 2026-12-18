import type { WebSource } from "@/types/chat.types";
// The Chats tab and the chat review modal (PRD T-12..T-14, I-5..I-10;
// WP-6). Levels arrive in lower case; `lib/icap.ts` names and colours them.

export type IcapLevel = "interactive" | "constructive" | "active" | "passive";

/** What teachers see: a failed job reads Pending (PRD p.27). */
export type IcapStatus = "Pending" | "Ready";

export type Classifier = "AI" | "Teacher";

/** The classifier filter (PRD "Chats tab filters"): a pending chat counts as AI. */
export type ClassifierFilter = "all" | "ai" | "teacher";

export interface ChatListItem {
  chat_id: string;
  student_id: string;
  student_name: string;
  id_number: string | null;
  task_id: string;
  task_title: string;
  prompts: number;
  /** The level shown: the teacher's when revised, else the AI's; null while Pending. */
  level: IcapLevel | null;
  classifier: Classifier;
  ai_status: IcapStatus;
  last_active: string;
}

export interface ChatList {
  items: ChatListItem[];
  total: number;
  skip: number;
  limit: number;
}

export interface ChatListQuery {
  search?: string;
  task_id?: string;
  classifier?: ClassifierFilter;
  skip: number;
  limit: number;
}

export interface ChatReviewMessage {
  role: "user" | "assistant";
  content: string;
  created_at: string;
  /** The student's images, as /chat-images/<id> (D-031 Q-1). */
  images?: string[];
  /** The tutor reply's web sources (D-035). */
  sources?: WebSource[];
}

export interface ChatReview {
  chat_id: string;
  student: { id: string; name: string; id_number: string | null };
  task: { id: string; title: string };
  last_active: string;
  prompts: number;
  messages: ChatReviewMessage[];
  ai: { status: IcapStatus; level: IcapLevel | null; reason: string | null; at: string | null };
  revision: { level: IcapLevel; reason: string; revised_by_name: string | null; revised_at: string | null } | null;
  classifier: Classifier;
}

export interface RevisionInput {
  level: IcapLevel;
  reason: string;
}
