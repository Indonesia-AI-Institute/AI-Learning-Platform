import type { ClassState } from "@/types/catalog.types";
import type { GradingStatus, LiteracyAnswer, LiteracyAttempt, ReviewStatus } from "@/types/literacy.types";

type BadgeVariant = "success" | "error" | "warning" | "neutral" | "accent";

// ---- statuses (PRD p.17; D-013 = A: no "Reviewed")

export const REVIEW_STATUSES: { value: ReviewStatus; label: string; variant: BadgeVariant }[] = [
  { value: "needs_manual_grading", label: "Needs manual grading", variant: "error" },
  { value: "grading", label: "Grading", variant: "warning" },
  { value: "ai_graded", label: "AI graded", variant: "neutral" },
  { value: "revised", label: "Revised", variant: "success" },
];

export function reviewStatus(status: ReviewStatus): { label: string; variant: BadgeVariant } {
  return REVIEW_STATUSES.find((s) => s.value === status) ?? { label: status, variant: "neutral" };
}

export function isReviewStatus(v: string): v is ReviewStatus {
  return REVIEW_STATUSES.some((s) => s.value === v);
}

const GRADING: Record<GradingStatus, { label: string; variant: BadgeVariant }> = {
  PENDING: { label: "Pending", variant: "neutral" },
  AI_GRADED: { label: "AI graded", variant: "neutral" },
  REVISED: { label: "Revised", variant: "warning" },
  FAILED: { label: "Needs manual grading", variant: "error" },
};

export function gradingStatus(status: GradingStatus | null): { label: string; variant: BadgeVariant } {
  return GRADING[status ?? "PENDING"];
}

// ---- scores

/** A whole percentage of the maximum, as the API computes it; null for no maximum. */
export function percent(points: number, max: number): number | null {
  return max > 0 ? Math.round((points * 100) / max) : null;
}

/** The total shown in tables: "75%", or "—" until the score is final. */
export function totalLabel(total: number | null): string {
  return total === null ? "—" : `${total}%`;
}

/**
 * The total once one essay's score changes to `score`, for the revise
 * dialog's "Total becomes n%." It is null while another essay is still
 * without a grade, since the total is not final then (flow 8).
 */
export function totalAfterRevision(attempt: LiteracyAttempt, answerId: string, score: number): number | null {
  let points = 0;
  let max = 0;
  for (const a of attempt.answers) {
    max += a.max_score;
    if (a.id === answerId) {
      points += score;
    } else if (a.score === null) {
      return null;
    } else {
      points += a.score;
    }
  }
  return percent(points, max);
}

export const REASON_MIN = 10;
export const REASON_MAX = 500;

/** The revise dialog's checks, with the API's messages (PRD p.17). */
export function revisionErrors(scoreText: string, reason: string, max: number): { score?: string; reason?: string } {
  const out: { score?: string; reason?: string } = {};
  const n = Number(scoreText);
  if (scoreText.trim() === "" || !Number.isInteger(n) || n < 0 || n > max) {
    out.score = `Enter a whole number from 0 to ${max}.`;
  }
  const len = [...reason.trim()].length;
  if (len < REASON_MIN || len > REASON_MAX) {
    out.reason = `Enter a reason of ${REASON_MIN} to ${REASON_MAX} characters.`;
  }
  return out;
}

/** Choice letters: A, B, C, ... */
export function choiceLetter(i: number): string {
  return String.fromCharCode(65 + i);
}

export function isWrongChoice(a: LiteracyAnswer): boolean {
  return a.type === "MCQ" && a.chosen_index !== a.correct_index;
}

// ---- times, in Asia/Jakarta

const TIME = new Intl.DateTimeFormat("en-GB", { hour: "2-digit", minute: "2-digit", hour12: false, timeZone: "Asia/Jakarta" });
const DAY_MONTH = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric", timeZone: "Asia/Jakarta" });
const DAY_MONTH_YEAR = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric", year: "numeric", timeZone: "Asia/Jakarta" });
const YEAR = new Intl.DateTimeFormat("en-US", { year: "numeric", timeZone: "Asia/Jakarta" });
const KEY = new Intl.DateTimeFormat("en-CA", { year: "numeric", month: "2-digit", day: "2-digit", timeZone: "Asia/Jakarta" });

function dayKey(d: Date): string {
  return KEY.format(d);
}

/** "Oct 13, 14:32" (with the year when it is not this year), in Asia/Jakarta. */
export function submittedLabel(iso: string, now = new Date()): string {
  const d = new Date(iso);
  const day = YEAR.format(d) === YEAR.format(now) ? DAY_MONTH.format(d) : DAY_MONTH_YEAR.format(d);
  return `${day}, ${TIME.format(d)}`;
}

/** "Today, 10:08", "Yesterday" or "Dec 3", as the dashboard's chat list shows them. */
export function recentLabel(iso: string, now = new Date()): string {
  const d = new Date(iso);
  if (dayKey(d) === dayKey(now)) return `Today, ${TIME.format(d)}`;
  if (dayKey(d) === dayKey(new Date(now.getTime() - 24 * 60 * 60 * 1000))) return "Yesterday";
  return YEAR.format(d) === YEAR.format(now) ? DAY_MONTH.format(d) : DAY_MONTH_YEAR.format(d);
}

// ---- dashboard

const STATE_ORDER: ClassState[] = ["active", "upcoming", "ended"];

/** "All active", "2 active, 1 upcoming" or "No classes yet". */
export function classesNote(total: number, byState: Partial<Record<ClassState, number>>): string {
  if (total === 0) return "No classes yet";
  if ((byState.active ?? 0) === total) return "All active";
  return STATE_ORDER.filter((s) => (byState[s] ?? 0) > 0).map((s) => `${byState[s]} ${s}`).join(", ");
}

export function plural(n: number, one: string, many = `${one}s`): string {
  return `${n} ${n === 1 ? one : many}`;
}
