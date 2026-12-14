// The literacy question bank an admin authors (PRD A-7, D-026). The rules
// mirror service/literacy_bank.go; the API checks them again and answers
// with the same messages.

import { hasInstructions, imagesWithoutAlt } from "@/lib/richText";
import type { LiteracyQuestionInput, LiteracyQuestionType } from "@/types/literacy.types";

export const OPTION_LETTERS = ["A", "B", "C", "D"] as const;
export const MAX_TITLE = 120;
export const MAX_OPTION = 300;
export const MAX_RUBRIC = 2000;
export const MAX_POINTS = 100;

export const MSG = {
  title: "Add a title so you can find this question in the bank.",
  titleLength: "The title must be 3 to 120 characters.",
  text: "Add some text or an image to the question.",
  alt: "Add alt text to every image.",
  options: "Fill in all four options.",
  optionLength: "An option can be at most 300 characters.",
  correct: "Choose the correct answer.",
  rubric: "Write a grading prompt so the AI can grade fairly.",
  rubricLength: "The grading prompt can be at most 2,000 characters.",
  points: "Points must be a whole number from 1 to 100.",
} as const;

export const LAST_QUESTION_WARNING =
  "This is the last question in the bank. Without questions the literacy test is not required.";
export const DELETE_TEXT =
  "This question will no longer be drawn into new attempts. Past attempts that used it keep their answers and grades.";
export const EDIT_NOTE =
  "Changes apply to tests started from now. Tests already started or submitted keep the question as it was.";

export const QUESTION_TYPES: readonly { value: LiteracyQuestionType; label: string }[] = [
  { value: "MCQ", label: "Multiple choice" },
  { value: "ESSAY", label: "Essay" },
];

/** The type chip in the bank: short label and the design's colours. */
export function typeChip(type: LiteracyQuestionType): { label: string; className: string } {
  return type === "MCQ"
    ? { label: "MCQ", className: "bg-[#F3E6F2] text-[#5A1B57]" }
    : { label: "Essay", className: "bg-[#F6E7BF] text-[#6B4A00]" };
}

/** A new question's points: one for a choice, five for an essay. */
export const defaultPoints = (type: LiteracyQuestionType) => (type === "MCQ" ? 1 : 5);

const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

/** The line above the bank (D-026 Q-2: every student answers every question). */
export function bankNote(mcq: number, essay: number): string {
  return `${plural(mcq, "multiple choice question")} and ${plural(essay, "essay question")}. Every student answers every question in the bank.`;
}

/** Q-1001 · 2 images, under a question's title. */
export function questionMeta(code: string, images: number): string {
  return images > 0 ? `${code} · ${plural(images, "image")}` : code;
}

/** The editor's state, before it becomes a request. */
export interface QuestionDraft {
  title: string;
  type: LiteracyQuestionType;
  /** The editor's HTML with images at their stored path. */
  prompt: string;
  points: string;
  options: string[];
  correct: number | null;
  rubric: string;
}

export function emptyDraft(type: LiteracyQuestionType = "MCQ"): QuestionDraft {
  return { title: "", type, prompt: "", points: String(defaultPoints(type)), options: ["", "", "", ""], correct: null, rubric: "" };
}

/** Field name -> the first problem with it, in the form's order. */
export type DraftErrors = Partial<Record<"title" | "prompt" | "points" | "options" | "correct" | "rubric", string>>;

const len = (s: string) => Array.from(s).length;

export function checkDraft(d: QuestionDraft): DraftErrors {
  const errors: DraftErrors = {};
  const title = d.title.trim();
  if (!title) errors.title = MSG.title;
  else if (len(title) < 3 || len(title) > MAX_TITLE) errors.title = MSG.titleLength;
  if (!hasInstructions(d.prompt)) errors.prompt = MSG.text;
  else if (imagesWithoutAlt(d.prompt) > 0) errors.prompt = MSG.alt;
  if (!/^\d+$/.test(d.points.trim()) || Number(d.points) < 1 || Number(d.points) > MAX_POINTS) errors.points = MSG.points;
  if (d.type === "MCQ") {
    if (d.options.length !== 4 || d.options.some((o) => !o.trim())) errors.options = MSG.options;
    else if (d.options.some((o) => len(o.trim()) > MAX_OPTION)) errors.options = MSG.optionLength;
    if (d.correct === null || d.correct < 0 || d.correct > 3) errors.correct = MSG.correct;
  } else {
    const r = d.rubric.trim();
    if (!r) errors.rubric = MSG.rubric;
    else if (len(r) > MAX_RUBRIC) errors.rubric = MSG.rubricLength;
  }
  return errors;
}

/** The request body: a choice question has no rubric, an essay no options. */
export function toInput(d: QuestionDraft): LiteracyQuestionInput {
  const base = { title: d.title.trim(), type: d.type, prompt: d.prompt, max_score: Number(d.points.trim()) };
  return d.type === "MCQ"
    ? { ...base, options: d.options.map((o) => o.trim()), correct_index: d.correct }
    : { ...base, rubric: d.rubric.trim() };
}

/** The tabs of the admin's Literacy test page (D-026 Q-1, Q-2: no Test
 *  settings tab, the rules are in Admin Settings). */
export const LITERACY_TABS = ["results", "bank", "graders"] as const;
export type LiteracyTab = (typeof LITERACY_TABS)[number];

export function literacyTab(param: string | null | undefined): LiteracyTab {
  return LITERACY_TABS.includes(param as LiteracyTab) ? (param as LiteracyTab) : "results";
}

export type GraderFilter = "all" | "grade" | "view";

/** The Graders tab's search and filter, over name, email and classes. */
export function filterTeachers<T extends { full_name: string; email: string; classes: string[]; is_grader: boolean }>(
  rows: T[],
  q: string,
  filter: GraderFilter,
): T[] {
  const needle = q.trim().toLowerCase();
  return rows.filter(
    (r) =>
      (filter === "all" || (filter === "grade") === r.is_grader) &&
      (!needle || [r.full_name, r.email, ...r.classes].some((s) => s.toLowerCase().includes(needle))),
  );
}

/** The grader set after one switch: the full set goes to PUT /graders. */
export function toggleGrader(current: string[], userId: string, on: boolean): string[] {
  const rest = current.filter((id) => id !== userId);
  return on ? [...rest, userId] : rest;
}
