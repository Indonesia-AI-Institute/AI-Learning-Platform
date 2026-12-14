import type { User } from "@/types/auth.types";
import type { LiteracyTestQuestion, LiteracyTestView } from "@/types/literacy.types";
import { LITERACY_TEST_PATH } from "@/lib/errors";

// The student's literacy test page and Dashboard tile (D-019, D-020): what
// counts as answered, the question grid's note, the submit dialog's list
// of blanks, and the score the student may see (only when final).

/** A question's answer as the page holds it: a choice index or essay text. */
export type DraftAnswer = number | string | null;

export const ESSAY_MAX_CHARS = 5000;

export function draftOf(q: LiteracyTestQuestion): DraftAnswer {
  return q.type === "MCQ" ? q.chosen_index : q.essay_text;
}

export function isAnswered(q: LiteracyTestQuestion, answer: DraftAnswer): boolean {
  if (q.type === "MCQ") return typeof answer === "number";
  return typeof answer === "string" && answer.trim() !== "";
}

/** Positions with no answer, in order. */
export function blankPositions(questions: LiteracyTestQuestion[], answers: Record<number, DraftAnswer>): number[] {
  return questions.filter((q) => !isAnswered(q, answers[q.position] ?? null)).map((q) => q.position);
}

export function answeredLabel(answered: number, total: number): string {
  return `${answered} of ${total} answered`;
}

/** The submit dialog's list: "question 4", "questions 4, 9", or a count past six. */
export function blankListLabel(positions: number[]): string {
  if (positions.length > 6) return `${positions.length} questions`;
  return `${positions.length === 1 ? "question" : "questions"} ${positions.join(", ")}`;
}

function runs(positions: number[]): number[][] {
  const out: number[][] = [];
  for (const p of positions) {
    const last = out[out.length - 1];
    if (last && p === last[last.length - 1] + 1) last.push(p);
    else out.push([p]);
  }
  return out;
}

function span(run: number[]): string {
  if (run.length === 1) return `${run[0]}`;
  if (run.length === 2) return `${run[0]} and ${run[1]}`;
  return `${run[0]} to ${run[run.length - 1]}`;
}

function sentence(positions: number[], one: string, many: string): string | null {
  if (positions.length === 0) return null;
  const parts = runs(positions).map(span);
  const list = parts.length === 1 ? parts[0] : `${parts.slice(0, -1).join(", ")} and ${parts[parts.length - 1]}`;
  return `${list} ${positions.length === 1 ? one : many}.`;
}

/** The question grid's note, e.g. "1 to 11 are multiple choice. 12 and 13
 *  are essays." Computed, never fixed (the design's text is an example). */
export function questionGridNote(questions: LiteracyTestQuestion[]): string {
  const mcq = questions.filter((q) => q.type === "MCQ").map((q) => q.position);
  const essay = questions.filter((q) => q.type === "ESSAY").map((q) => q.position);
  return [
    sentence(mcq, "is multiple choice", "are multiple choice"),
    sentence(essay, "is an essay", "are essays"),
  ].filter(Boolean).join(" ");
}

export function wordCount(text: string): number {
  const t = text.trim();
  return t ? t.split(/\s+/).length : 0;
}

export function wordLabel(text: string): string {
  const n = wordCount(text);
  return `${n} ${n === 1 ? "word" : "words"}`;
}

export function pointsLabel(points: number): string {
  return `${points} ${points === 1 ? "point" : "points"}`;
}

/** The Dashboard's literacy tile (D-019): the score only when final. */
export function literacyTile(view: LiteracyTestView | undefined): { value: string; note: string } {
  if (!view) return { value: "—", note: "" };
  const r = view.result;
  if (view.state !== "submitted" || !r) return { value: "—", note: "Not taken yet" };
  if (!r.final || r.total === null) return { value: "Grading", note: "Submitted · essays are being graded" };
  const parts = [`Multiple choice ${r.mc_score}/${r.mc_max}`];
  if (r.essay_max > 0) parts.push(`Essay ${r.essay_score ?? 0}/${r.essay_max}`);
  return { value: `${r.total}%`, note: `Graded · ${parts.join(" · ")}` };
}

/** Whether a page must send the user to the literacy test: a student held
 *  at the gate, anywhere but the test (PRD p.21–22). null path: not in a
 *  browser yet. */
export function mustTakeLiteracyTest(user: Pick<User, "role" | "literacy_test_required"> | undefined, path: string | null): boolean {
  return user?.role === "student" && user.literacy_test_required === true && path !== null && path !== LITERACY_TEST_PATH;
}
