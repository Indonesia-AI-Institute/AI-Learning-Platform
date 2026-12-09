export interface TeacherInfo {
  id: string;
  full_name: string;
}

/** Derived from the dates in Asia/Jakarta (PRD p.6). */
export type ClassState = "upcoming" | "active" | "ended";

export interface Class {
  id: string;
  /** CLS-0001 */
  code: string;
  name: string;
  description: string | null;
  owner_id: string;
  owner: TeacherInfo | null;
  /** YYYY-MM-DD */
  start_date: string;
  /** YYYY-MM-DD, on or after start_date */
  end_date: string;
  state: ClassState;
  created_at: string | null;
}

/** A class's fields (PRD p.6): name 3–80, description up to 300. */
export interface ClassInput {
  name: string;
  description: string | null;
  start_date: string;
  end_date: string;
  /** Admin only: the owning teacher. */
  owner_id?: string;
}
