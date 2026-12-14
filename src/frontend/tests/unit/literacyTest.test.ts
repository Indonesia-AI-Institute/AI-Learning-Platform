import { describe, it, expect } from "bun:test";
import {
  blankListLabel,
  blankPositions,
  isAnswered,
  literacyTile,
  mustTakeLiteracyTest,
  questionGridNote,
  wordLabel,
  type DraftAnswer,
} from "@/lib/literacyTest";
import type { LiteracyTestQuestion, LiteracyTestView } from "@/types/literacy.types";

function q(position: number, type: "MCQ" | "ESSAY"): LiteracyTestQuestion {
  return { position, type, prompt: "<p>Q</p>", options: type === "MCQ" ? ["A", "B"] : [], max_score: 1, chosen_index: null, essay_text: null };
}

const design = [...Array.from({ length: 11 }, (_, i) => q(i + 1, "MCQ")), q(12, "ESSAY"), q(13, "ESSAY")];

describe("isAnswered", () => {
  const cases: { name: string; type: "MCQ" | "ESSAY"; answer: DraftAnswer; want: boolean }[] = [
    { name: "choice 0 counts", type: "MCQ", answer: 0, want: true },
    { name: "no choice", type: "MCQ", answer: null, want: false },
    { name: "essay text", type: "ESSAY", answer: "Two checks.", want: true },
    { name: "blank essay", type: "ESSAY", answer: "   ", want: false },
    { name: "no essay", type: "ESSAY", answer: null, want: false },
  ];
  for (const c of cases) it(c.name, () => expect(isAnswered(q(1, c.type), c.answer)).toBe(c.want));
});

describe("blankPositions and blankListLabel", () => {
  const cases: { name: string; answers: Record<number, DraftAnswer>; blanks: number[]; label: string }[] = [
    { name: "one blank", answers: Object.fromEntries([...Array(11)].map((_, i) => [i + 1, 0]).concat([[12, "x"]])), blanks: [13], label: "question 13" },
    { name: "two blanks", answers: Object.fromEntries([...Array(13)].map((_, i) => [i + 1, i < 11 ? 0 : "x"]).filter(([p]) => p !== 4 && p !== 9)), blanks: [4, 9], label: "questions 4, 9" },
    { name: "more than six is a count", answers: {}, blanks: design.map((x) => x.position), label: "13 questions" },
  ];
  for (const c of cases) {
    it(c.name, () => {
      const blanks = blankPositions(design, c.answers);
      expect(blanks).toEqual(c.blanks);
      expect(blankListLabel(blanks)).toBe(c.label);
    });
  }
});

describe("questionGridNote", () => {
  const cases: { name: string; questions: LiteracyTestQuestion[]; want: string }[] = [
    { name: "the design's test", questions: design, want: "1 to 11 are multiple choice. 12 and 13 are essays." },
    { name: "one of each", questions: [q(1, "MCQ"), q(2, "ESSAY")], want: "1 is multiple choice. 2 is an essay." },
    { name: "choices only", questions: [q(1, "MCQ"), q(2, "MCQ"), q(3, "MCQ")], want: "1 to 3 are multiple choice." },
    { name: "two essays", questions: [q(1, "MCQ"), q(2, "MCQ"), q(3, "ESSAY"), q(4, "ESSAY")], want: "1 and 2 are multiple choice. 3 and 4 are essays." },
    { name: "mixed order", questions: [q(1, "MCQ"), q(2, "ESSAY"), q(3, "MCQ")], want: "1 and 3 are multiple choice. 2 is an essay." },
    { name: "empty", questions: [], want: "" },
  ];
  for (const c of cases) it(c.name, () => expect(questionGridNote(c.questions)).toBe(c.want));
});

describe("wordLabel", () => {
  const cases = [
    { text: "", want: "0 words" },
    { text: "  one  ", want: "1 word" },
    { text: "check two\nsources", want: "3 words" },
  ];
  for (const c of cases) it(JSON.stringify(c.text), () => expect(wordLabel(c.text)).toBe(c.want));
});

describe("literacyTile", () => {
  const view = (state: LiteracyTestView["state"], result: LiteracyTestView["result"] = null): LiteracyTestView =>
    ({ state, ready: true, questions: [], result });
  const result = (final: boolean, total: number | null, essay: number | null = null, essayMax = 10) => ({
    mc_score: 7, mc_max: 10, essay_score: essay, essay_max: essayMax, blank: 0, final, total, submitted_at: "2026-12-11T03:00:00Z",
  });
  const cases: { name: string; view: LiteracyTestView | undefined; want: { value: string; note: string } }[] = [
    { name: "loading", view: undefined, want: { value: "—", note: "" } },
    { name: "not taken", view: view("not_started"), want: { value: "—", note: "Not taken yet" } },
    { name: "in progress", view: view("in_progress"), want: { value: "—", note: "Not taken yet" } },
    { name: "submitted, essays grading (D-019)", view: view("submitted", result(false, null)), want: { value: "Grading", note: "Submitted · essays are being graded" } },
    { name: "final", view: view("submitted", result(true, 70, 7)), want: { value: "70%", note: "Graded · Multiple choice 7/10 · Essay 7/10" } },
    { name: "final, choices only", view: view("submitted", result(true, 70, 0, 0)), want: { value: "70%", note: "Graded · Multiple choice 7/10" } },
  ];
  for (const c of cases) it(c.name, () => expect(literacyTile(c.view)).toEqual(c.want));
});

describe("mustTakeLiteracyTest", () => {
  const cases: { name: string; user: { role: "student" | "teacher" | "admin"; literacy_test_required?: boolean } | undefined; path: string | null; want: boolean }[] = [
    { name: "held student elsewhere", user: { role: "student", literacy_test_required: true }, path: "/classes", want: true },
    { name: "held student on the test", user: { role: "student", literacy_test_required: true }, path: "/literacy-test", want: false },
    { name: "held student, no window yet", user: { role: "student", literacy_test_required: true }, path: null, want: false },
    { name: "student who submitted", user: { role: "student", literacy_test_required: false }, path: "/dashboard", want: false },
    { name: "flag absent", user: { role: "student" }, path: "/dashboard", want: false },
    { name: "teacher never", user: { role: "teacher", literacy_test_required: true }, path: "/classes", want: false },
    { name: "loading user", user: undefined, path: "/dashboard", want: false },
  ];
  for (const c of cases) it(c.name, () => expect(mustTakeLiteracyTest(c.user, c.path)).toBe(c.want));
});
