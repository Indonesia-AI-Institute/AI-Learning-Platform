import type { User, UserRole, UserStatus } from "./auth.types";
import type { IcapLevel } from "./icap.types";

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
  /** A student's one literacy result (PRD A-4, D-021); null for teachers and admins. */
  literacy: AdminUserLiteracy | null;
  /** A student's newest chats, at most three; empty for everyone else. */
  recent_chats: AdminUserChat[];
  /** Student, Teacher and Admin, each open or blocked with the reason. */
  role_options: RoleOption[];
}

export type LiteracyResultStatus = "not_taken" | "in_progress" | "grading" | "final";

/** Score, max_score and percent are set only once the result is final. */
export interface AdminUserLiteracy {
  status: LiteracyResultStatus;
  score: number | null;
  max_score: number | null;
  percent: number | null;
  submitted_at: string | null;
}

export interface AdminUserChat {
  session_id: string;
  task_title: string;
  class_name: string;
  at: string;
  messages: number;
}

/**
 * Whether the admin may move this account to `role`. The reason is the
 * API's own wording of the refusal (own account, last admin, class data).
 */
export interface RoleOption {
  role: UserRole;
  allowed: boolean;
  reason: string | null;
}

/**
 * GET /admin/dashboard: the PRD's cards (A-1, DASH) and the design's two
 * panels (D-021). A null figure has no data behind it yet and reads "Not
 * available yet", never 0.
 */
export interface AdminDashboardData {
  /** total = every account not rejected; approved = the active ones by role (D-034). */
  people: { total: number; admins: number; teachers: number; students: number; pending: number };
  classes: { active: number; upcoming: number; ended: number };
  activity: { chats_started_7d: number; chats_completed_7d: number };
  icap_mix: AdminIcapMix;
  needs_attention: {
    pending_registrations: number;
    attempts_waiting_grading: number;
    unreachable_providers: number;
    failing_classification_jobs: number;
    /** Scheduler jobs whose last 3 runs failed (SC-5, D-032). */
    failing_scheduler_jobs: number;
  };
  /** The design's literacy cards (D-034); average_score is null with no final attempt. */
  literacy: { attempts_7d: number; average_score: number | null };
  pending_registrations: User[];
  recent_attempts: AdminRecentAttempt[];
}

/**
 * Chats completed in the last 30 days by ICAP level (D-032): counts, and
 * whole percents that add up to 100 when any chat is classified. Chats
 * with no level yet are counted apart.
 */
export interface AdminIcapMix {
  classified: number;
  not_classified: number;
  levels: Record<IcapLevel, number>;
  percent: Record<IcapLevel, number>;
}

/** A submitted literacy attempt; score and percent stay null until final. */
export interface AdminRecentAttempt {
  attempt_id: string;
  student_id: string;
  student_name: string;
  class_names: string[];
  score: number | null;
  max_score: number;
  percent: number | null;
  is_final: boolean;
  submitted_at: string;
}

/** GET/PUT /admin/settings/literacy (P-0). */
export interface LiteracySettings {
  require_literacy_test: boolean;
  /** Whether the gate holds anyone now: the switch is on and the bank has a live question. */
  gate_active: boolean;
  /** Why the gate is not active: "off" or "no_questions"; null while it is. */
  reason: "off" | "no_questions" | null;
}

export interface ChangeRoleRequest {
  role: UserRole;
}

/** An admin's edit of an account's details (A-3, D-043 Q-b). */
export interface EditUserRequest {
  full_name: string;
  email: string;
  id_number: string;
}

export interface CreateUserRequest {
  full_name: string;
  email: string;
  role: UserRole;
  /** Required for new accounts (PRD FIELDS, D-022 Q-3). */
  id_number: string;
  /** Typed by the admin; left out, the API generates one (AS-1, D-021). */
  password?: string;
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
  /** The row brought its own password (the optional column); the password itself is never sent back. */
  password_from_file: boolean;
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
