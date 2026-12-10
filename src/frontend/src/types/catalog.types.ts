import type { ClassState, TeacherInfo } from "@/types/class.types";

export type { ClassState };

/**
 * The admin classes screens (Go API only). `code` is the class number as the
 * screens show it (CLS-0001); an admin types it back to confirm a delete.
 */
export interface AdminClass {
  id: string;
  code: string;
  name: string;
  description: string | null;
  state: ClassState;
  /** YYYY-MM-DD */
  start_date: string;
  end_date: string;
  owner: TeacherInfo;
  task_count: number;
  student_count: number;
  material_count: number;
  created_at: string | null;
}

/** A card on the teacher's Classes page (PRD T-1): every school class;
 *  `mine` is whether the viewer manages it (T-2). */
export interface SchoolClass extends AdminClass {
  mine: boolean;
}

/** A class copy (PRD p.6, D-018). Without `description` the copy keeps
 *  the source's; an admin names the teacher who owns it. */
export interface ClassCopyInput {
  name: string;
  description?: string | null;
  start_date: string;
  end_date: string;
  owner_id?: string;
}

/** Which routes a class screen uses: the admin's or the teacher's own. */
export type ClassScope = "admin" | "teacher";

export interface AdminClassInput {
  name: string;
  description: string | null;
  start_date: string;
  end_date: string;
  /** Required for an admin; a teacher's own classes are theirs. */
  owner_id?: string;
}

/** A row of a class's Tasks tab, newest first. */
export interface AdminTask {
  id: string;
  class_id: string;
  title: string;
  description: string | null;
  due_date: string | null;
  agent_id: string;
  agent_name: string;
  chats_count: number;
  created_at: string;
}

export interface AdminTaskInput {
  title: string;
  description: string | null;
  due_date?: string | null;
  agent_id: string;
}

/** A class file: download only, the tutor does not read it (PRD T-11). */
export interface ClassMaterial {
  id: string;
  class_id: string;
  file_name: string;
  file_type: string;
  size_bytes: number;
  added_by: string | null;
  added_by_name: string | null;
  created_at: string;
}

export interface InviteCode {
  code: string;
  expires_at: string;
}

/** Share of classified prompts at each ICAP level. Nothing classifies ICAP yet: always null. */
export interface IcapShares {
  interactive: number;
  constructive: number;
  active: number;
  passive: number;
}

export interface ClassStudent {
  student_id: string;
  full_name: string;
  email: string;
  id_number: string | null;
  status: string;
  enrolled_at: string | null;
  /** Tasks of the class the student has chatted on. */
  chats_count: number;
  /** Final literacy percentage (PRD T-5); null when not taken or still grading. */
  literacy_score: number | null;
  /** Submitted, but an essay is still Pending or Failed. */
  literacy_grading: boolean;
  icap: IcapShares | null;
}

/** One student's chats on one task, every session taken together. */
export interface ClassChat {
  student_id: string;
  student_name: string;
  id_number: string | null;
  task_id: string;
  task_title: string;
  sessions: number;
  prompts: number;
  last_at: string | null;
  icap: IcapShares | null;
}

export interface TranscriptMessage {
  session_id: string;
  role: "user" | "assistant";
  content: string;
  created_at: string;
  /** A reply cut off part way: the stream failed or the student left. */
  interrupted: boolean;
  icap_level: string | null;
}

export interface ClassChatTranscript {
  chat: ClassChat;
  class_name: string;
  messages: TranscriptMessage[];
}
