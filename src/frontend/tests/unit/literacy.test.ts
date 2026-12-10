import { describe, it, expect } from "bun:test";
import {
  classesNote, percent, recentLabel, reviewStatus, revisionErrors, submittedLabel, totalAfterRevision, totalLabel,
} from "@/lib/literacy";
import type { LiteracyAnswer, LiteracyAttempt, ReviewStatus } from "@/types/literacy.types";

function answer(over: Partial<LiteracyAnswer>): LiteracyAnswer {
  return {
    id: "x", position: 1, type: "ESSAY", prompt: "", options: [], correct_index: null, chosen_index: null,
    max_score: 5, auto_score: null, score: null, essay_text: null, grading_status: null, ai_score: null,
    ai_feedback: null, revised_score: null, revision_reason: null, revised_by_name: null, revised_at: null, ...over,
  };
}

function attempt(answers: LiteracyAnswer[]): LiteracyAttempt {
  return {
    id: "a", student: { id: "s", full_name: "S", id_number: null }, class_names: [], submitted_at: null,
    mc_score: 0, mc_max: 0, essay_score: 0, essay_max: 0, is_final: false, total: null, review_status: "grading", answers,
  };
}

// Flow 8: a whole percentage, as the API rounds it.
describe("percent and totalLabel", () => {
  it.each([
    ["three quarters", 15, 20, 75],
    ["rounds down", 1, 3, 33],
    ["rounds up", 2, 3, 67],
    ["no maximum", 1, 0, null],
  ])("%s: %d of %d", (_name, points, max, want) => {
    expect(percent(points, max)).toBe(want);
  });

  it.each([
    ["no total yet", null, "—"],
    ["a total", 75, "75%"],
  ])("%s", (_name, total, want) => {
    expect(totalLabel(total)).toBe(want);
  });
});

describe("totalAfterRevision", () => {
  const graded = attempt([
    answer({ id: "m", type: "MCQ", max_score: 1, score: 1 }),
    answer({ id: "e1", score: 3 }),
    answer({ id: "e2", score: 2 }),
  ]);
  const pending = attempt([answer({ id: "e1", score: 3 }), answer({ id: "e2", score: null })]);
  it.each([
    ["every essay graded", graded, "e1", 5, percent(8, 11)],
    ["another essay still ungraded", pending, "e1", 4, null],
    ["revising the one ungraded essay makes it final", pending, "e2", 4, 70],
  ])("%s", (_name, a, id, score, want) => {
    expect(totalAfterRevision(a, id, score)).toBe(want);
  });
});

// PRD p.17: a whole number from 0 to the maximum, and a reason of 10 to
// 500 characters (trimmed).
describe("revisionErrors", () => {
  const ok = "A clear reason here.";
  const scoreMsg = "Enter a whole number from 0 to 5.";
  const reasonMsg = "Enter a reason of 10 to 500 characters.";
  it.each([
    ["zero", "0", ok, {}],
    ["the maximum", "5", ok, {}],
    ["empty score", "", ok, { score: scoreMsg }],
    ["below zero", "-1", ok, { score: scoreMsg }],
    ["above the maximum", "6", ok, { score: scoreMsg }],
    ["a fraction", "2.5", ok, { score: scoreMsg }],
    ["not a number", "abc", ok, { score: scoreMsg }],
    ["reason short once trimmed", "3", "   nine 9 9   ", { reason: reasonMsg }],
    ["reason of 10", "3", "x".repeat(10), {}],
    ["reason of 500", "3", "x".repeat(500), {}],
    ["reason of 501", "3", "x".repeat(501), { reason: reasonMsg }],
    ["both wrong", "9", "short", { score: scoreMsg, reason: reasonMsg }],
  ])("%s", (_name, score, reason, want) => {
    expect(revisionErrors(score, reason, 5)).toEqual(want);
  });
});

// D-013: the PRD's statuses, never the design's "Reviewed".
describe("reviewStatus", () => {
  it.each([
    ["needs_manual_grading", "Needs manual grading", "error"],
    ["grading", "Grading", "warning"],
    ["ai_graded", "AI graded", "neutral"],
    ["revised", "Revised", "success"],
  ] as [ReviewStatus, string, string][])("%s", (status, label, variant) => {
    expect(reviewStatus(status)).toMatchObject({ label, variant });
  });
});

// Dates in Asia/Jakarta; now is 9 Dec 10:00 WIB.
describe("date labels", () => {
  const now = new Date("2026-12-09T03:00:00Z");
  it.each([
    ["earlier today", "2026-12-09T01:08:00Z", "Today, 08:08"],
    ["already today in Jakarta", "2026-12-08T18:00:00Z", "Today, 01:00"],
    ["yesterday", "2026-12-08T10:00:00Z", "Yesterday"],
    ["older", "2026-12-01T10:00:00Z", "Dec 1"],
  ])("recentLabel: %s", (_name, iso, want) => {
    expect(recentLabel(iso, now)).toBe(want);
  });

  it.each([
    ["this year", "2026-10-13T07:32:00Z", "Oct 13, 14:32"],
    ["another year", "2025-10-13T07:32:00Z", "Oct 13, 2025, 14:32"],
  ])("submittedLabel: %s", (_name, iso, want) => {
    expect(submittedLabel(iso, now)).toBe(want);
  });
});

describe("classesNote", () => {
  it.each([
    ["all active", 3, { active: 3 }, "All active"],
    ["mixed", 3, { active: 2, ended: 1 }, "2 active, 1 ended"],
    ["none", 0, {}, "No classes yet"],
  ])("%s", (_name, n, byState, want) => {
    expect(classesNote(n, byState as Record<string, number>)).toBe(want);
  });
});
