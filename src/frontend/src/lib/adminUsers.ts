import type { AdminUserDetail, AdminUserLiteracy, AdminUserRow } from "@/types/admin.types";
import type { UserRole, UserStatus } from "@/types/auth.types";

// Wording and rules for the admin's user screens (WP-14, D-021). The API
// sends structured values; what the admin reads is decided here.

export const ROLE_LABEL: Record<UserRole, string> = { student: "Student", teacher: "Teacher", admin: "Admin" };

/** The state `SUSPENDED` reads "Suspended" on every screen (D-038 B; the PRD says Deactivated). */
export const STATUS_LABEL: Record<UserStatus, string> = {
  pending: "Pending approval",
  active: "Active",
  suspended: "Suspended",
  rejected: "Rejected",
};

// D-021 point 4: a hint only, from a fixed list. A school address is the
// norm; a personal one is allowed but worth checking the ID against.
const PERSONAL_DOMAINS = new Set([
  "gmail.com", "yahoo.com", "yahoo.co.id", "ymail.com", "outlook.com",
  "hotmail.com", "live.com", "icloud.com", "me.com", "aol.com", "proton.me", "protonmail.com",
]);

export function isPersonalEmail(email: string): boolean {
  const at = email.lastIndexOf("@");
  if (at < 0) return false;
  return PERSONAL_DOMAINS.has(email.slice(at + 1).trim().toLowerCase());
}

/** The class column: an admin reaches every class; a student's list is cut after two. */
export function classesLabel(u: Pick<AdminUserRow, "role" | "class_count" | "class_names">): string {
  if (u.role === "admin") return "All classes";
  if (u.role === "teacher") {
    return u.class_count > 0 ? `${u.class_count} ${u.class_count === 1 ? "class" : "classes"}` : "—";
  }
  const [first, second, ...rest] = u.class_names;
  if (!first) return "—";
  const shown = second ? `${first}, ${second}` : first;
  return rest.length > 0 ? `${shown} +${rest.length}` : shown;
}

/**
 * PRD p.4 FIELDS, and the API's `utils.PasswordFits`: at least 8
 * characters, with a letter and a digit. Checked here only to say so
 * before the request; the API checks again.
 */
export const PASSWORD_RULE = "Password needs at least 8 characters, with letters and digits.";

export function passwordFits(p: string): boolean {
  return [...p].length >= 8 && /\p{L}/u.test(p) && /\p{N}/u.test(p);
}

/** One literacy result (A-4): a score only once it is final. */
// The audit row records a status change, not the word for it: the verb has
// to come from the status the change left behind.
const STATUS_VERB: Record<UserStatus, string> = {
  active: "Approved",
  suspended: "Suspended",
  rejected: "Rejected",
  pending: "Returned to pending",
};

// Month and weekday names are spelled here, not by the locale: ICU versions
// differ ("Sep" on macOS, "Sept" in en-GB on CI's Linux), so a locale name
// would make the same date read two ways.
const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const WEEKDAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const JAKARTA_DAY = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta", year: "numeric", month: "numeric", day: "numeric" });

/** The school's calendar day (Asia/Jakarta) of a moment. */
function jakartaDay(d: Date): { year: number; month: number; day: number; weekday: string } {
  const p = Object.fromEntries(JAKARTA_DAY.formatToParts(d).map((x) => [x.type, x.value]));
  const year = Number(p.year), month = Number(p.month), day = Number(p.day);
  return { year, month, day, weekday: WEEKDAYS[new Date(Date.UTC(year, month - 1, day)).getUTCDay()] };
}

/** "3 Sep" this year, "3 Sep 2025" before it, in the school's day (Asia/Jakarta). */
export function shortDate(iso: string, now = new Date()): string {
  const d = jakartaDay(new Date(iso));
  const label = `${d.day} ${MONTHS[d.month - 1]}`;
  return d.year === jakartaDay(now).year ? label : `${label} ${d.year}`;
}

/**
 * The Created row: "Approved by Ratna Dewi, 3 Sep" when an admin's change is
 * on record, else the day the account was created. Accounts older than the
 * audit columns have no record, and a half-line would only look broken.
 */
export function createdLine(user: AdminUserDetail): string {
  if (user.status_changed_at && user.status_changed_by_name) {
    return `${STATUS_VERB[user.status]} by ${user.status_changed_by_name}, ${shortDate(user.status_changed_at)}`;
  }
  return shortDate(user.created_at);
}

/** The design's one status pill: a pending password change is a status here. */
export function detailStatus(user: Pick<AdminUserDetail, "status" | "must_change_password">): {
  label: string;
  variant: "success" | "warning" | "error";
} {
  switch (user.status) {
    case "suspended":
      return { label: "Suspended", variant: "error" };
    case "rejected":
      return { label: "Rejected", variant: "error" };
    case "pending":
      return { label: "Pending approval", variant: "warning" };
    case "active":
      return user.must_change_password ? { label: "Must reset password", variant: "warning" } : { label: "Active", variant: "success" };
  }
}

/** The design's AI literacy figure: the literacy test as N / 100 once final (D-036). */
export function aiLiteracy(l: AdminUserLiteracy | null): { value: string | null; note: string | null } {
  if (!l || l.status === "not_taken") return { value: null, note: "Not taken yet" };
  if (l.status === "in_progress") return { value: null, note: "In progress" };
  if (l.status === "grading") return { value: null, note: "Waiting for essay grading" };
  return l.percent === null ? { value: null, note: "Final" } : { value: String(Math.round(l.percent)), note: null };
}

/** "Today, 09:14", "Yesterday", or "Mon 12 Oct", in the school's day (Asia/Jakarta). */
export function whenLabel(iso: string, now: Date = new Date()): string {
  const day = (d: Date) => d.toLocaleDateString("en-CA", { timeZone: "Asia/Jakarta" });
  const d = new Date(iso);
  const today = day(now);
  const yesterday = day(new Date(now.getTime() - 86_400_000));
  if (day(d) === today) {
    return `Today, ${d.toLocaleTimeString("en-GB", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit" })}`;
  }
  if (day(d) === yesterday) return "Yesterday";
  const j = jakartaDay(d);
  return `${j.weekday} ${j.day} ${MONTHS[j.month - 1]}`;
}

/** "Requested today, 09:14", "Requested yesterday", "Requested Mon 12 Oct". */
export function requestedLabel(iso: string, now: Date = new Date()): string {
  const w = whenLabel(iso, now);
  return `Requested ${w.startsWith("Today") || w === "Yesterday" ? w.charAt(0).toLowerCase() + w.slice(1) : w}`;
}
