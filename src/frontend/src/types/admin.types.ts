import type { User, UserRole, UserStatus } from "./auth.types";

export interface UserFilter {
  status?: UserStatus;
  role?: UserRole;
  q?: string;
}

export interface UserSummary {
  pending: number;
  active: number;
  rejected: number;
  suspended: number;
  /** Active accounts by role. */
  teachers: number;
  students: number;
  admins: number;
  courses: number;
  classes: number;
}

/**
 * One row of GET /admin/users: every `User` field (the API inlines them)
 * plus the two columns only the admin users table shows. The values are
 * structured, not pre-formatted, so the wording stays in the web app.
 */
export interface AdminUserRow extends User {
  /** Classes a teacher teaches. 0 for every other role. */
  class_count: number;
  /** Classes a student is enrolled in. Empty for every other role, never null. */
  class_names: string[];
  /**
   * Most recent chat activity, null when there is none — which is normal
   * for teachers and admins, who never chat.
   */
  last_active: string | null;
}

/** GET /admin/users/:user_id: every `User` field, inlined, plus the detail header. */
export interface AdminUserDetail extends User {
  class_count: number;
  class_names: string[];
  /** The last status change an admin made; null if no admin ever changed it. */
  status_changed_at: string | null;
  /** The admin's name, not their id. Null if their record cannot be read. */
  status_changed_by_name: string | null;
  total_sessions: number;
  total_prompts: number;
  /** Always null today: there is no literacy backend yet, and null is not 0. */
  ai_literacy_score: number | null;
  general_literacy_score: number | null;
}

export interface ChangeRoleRequest {
  role: UserRole;
}

export interface CreateUserRequest {
  full_name: string;
  email: string;
  role: UserRole;
  id_number?: string | null;
}

/** Shown to the admin once, after creating a user or resetting a password. */
export interface UserWithPassword {
  user: User;
  temporary_password: string;
}

/**
 * One line of a CSV user import, as both import endpoints judge it. The
 * same shape is a preview verdict and an outcome: `problem` is the empty
 * string when the row can be created, and otherwise says what is wrong
 * with it in the admin's words.
 */
export interface ImportRow {
  /** 1-based line in the uploaded file, so the admin can find it. */
  line: number;
  full_name: string;
  email: string;
  id_number: string;
  role: string;
  /** "" means the row is importable. */
  problem: string;
}

/** POST /admin/users/import/validate: a dry run, nothing is created. */
export interface ImportPreview {
  rows: ImportRow[];
}

/** One account's temporary password, returned once and never again. */
export interface ImportPassword {
  email: string;
  temporary_password: string;
}

/**
 * POST /admin/users/import. `passwords` is the only copy there will ever
 * be: the API does not store or log them and has no route that re-serves
 * them, so whatever the admin does not save here is lost. The import is
 * not rolled back, so `created` can be non-zero even when some rows were
 * skipped — `rows` says why each one was.
 */
export interface ImportResult {
  created: number;
  skipped: number;
  passwords: ImportPassword[];
  rows: ImportRow[];
}

export interface SetupStatus {
  setup_required: boolean;
}

export interface SetupAdminRequest {
  setup_code: string;
  full_name: string;
  email: string;
  id_number: string;
  password: string;
}
