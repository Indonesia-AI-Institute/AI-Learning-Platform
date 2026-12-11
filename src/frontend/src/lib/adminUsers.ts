import type { AdminUserLiteracy, AdminUserRow, RoleOption } from "@/types/admin.types";
import type { UserRole, UserStatus } from "@/types/auth.types";

// Wording and rules for the admin's user screens (WP-14, D-021). The API
// sends structured values; what the admin reads is decided here.

export const ROLE_LABEL: Record<UserRole, string> = { student: "Student", teacher: "Teacher", admin: "Admin" };

/** PRD p.4: the state `SUSPENDED` is called Deactivated everywhere the admin reads it. */
export const STATUS_LABEL: Record<UserStatus, string> = {
  pending: "Pending approval",
  active: "Active",
  suspended: "Deactivated",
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
export function literacyResult(l: AdminUserLiteracy | null): { value: string; note: string } {
  if (!l) return { value: "—", note: "No literacy test for this role" };
  switch (l.status) {
    case "not_taken":
      return { value: "—", note: "Not taken yet" };
    case "in_progress":
      return { value: "—", note: "In progress" };
    case "grading":
      return { value: "—", note: "Waiting for essay grading" };
    case "final":
      return l.score !== null && l.max_score !== null
        ? { value: `${l.score} / ${l.max_score}`, note: l.percent !== null ? `${l.percent}%` : "Final" }
        : { value: "—", note: "Final" };
  }
}

/** Why the role select is locked, or null while another role is open. */
export function roleLock(current: UserRole, options: RoleOption[]): string | null {
  const others = options.filter((o) => o.role !== current);
  if (others.length === 0 || others.some((o) => o.allowed)) return null;
  // Every other role is refused; they share a reason in every case the
  // API knows (own account, last admin, class data), so the first says it.
  return others[0].reason;
}

/** A null figure has no data behind it yet (D-021): never shown as 0. */
export function figure(n: number | null | undefined): string {
  return n === null || n === undefined ? "Not available yet" : n.toLocaleString();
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
  return d.toLocaleDateString("en-GB", { timeZone: "Asia/Jakarta", weekday: "short", day: "numeric", month: "short" }).replace(",", "");
}

/** "Requested today, 09:14", "Requested yesterday", "Requested Mon 12 Oct". */
export function requestedLabel(iso: string, now: Date = new Date()): string {
  const w = whenLabel(iso, now);
  return `Requested ${w.startsWith("Today") || w === "Yesterday" ? w.charAt(0).toLowerCase() + w.slice(1) : w}`;
}
