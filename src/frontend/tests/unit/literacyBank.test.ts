import { describe, it, expect } from "bun:test";
import {
  bankNote, checkDraft, defaultPoints, emptyDraft, filterTeachers, literacyTab, MSG, questionMeta, toggleGrader, toInput,
  typeChip, type GraderFilter, type QuestionDraft,
} from "@/lib/literacyBank";

const IMG = "11111111-2222-3333-4444-555555555555";

function mcq(over: Partial<QuestionDraft> = {}): QuestionDraft {
  return { ...emptyDraft("MCQ"), title: "Main idea", prompt: "<p>What is it?</p>", options: ["A", "B", "C", "D"], correct: 1, ...over };
}
function essay(over: Partial<QuestionDraft> = {}): QuestionDraft {
  return { ...emptyDraft("ESSAY"), title: "Check a claim", prompt: "<p>How?</p>", rubric: "Two checks.", ...over };
}

// D-026: the editor's checks, with the design's messages, mirroring the API.
describe("checkDraft", () => {
  const cases: { name: string; draft: QuestionDraft; want: Record<string, string> }[] = [
    { name: "valid choice", draft: mcq(), want: {} },
    { name: "valid essay", draft: essay(), want: {} },
    { name: "no title", draft: mcq({ title: "  " }), want: { title: MSG.title } },
    { name: "short title", draft: mcq({ title: "ab" }), want: { title: MSG.titleLength } },
    { name: "long title", draft: mcq({ title: "a".repeat(121) }), want: { title: MSG.titleLength } },
    { name: "no text", draft: mcq({ prompt: "<p> </p>" }), want: { prompt: MSG.text } },
    { name: "image only", draft: mcq({ prompt: `<figure><img src="/literacy-images/${IMG}" alt="map"></figure>` }), want: {} },
    { name: "image without alt", draft: mcq({ prompt: `<p>See</p><img src="/literacy-images/${IMG}">` }), want: { prompt: MSG.alt } },
    { name: "zero points", draft: mcq({ points: "0" }), want: { points: MSG.points } },
    { name: "fractional points", draft: essay({ points: "2.5" }), want: { points: MSG.points } },
    { name: "101 points", draft: essay({ points: "101" }), want: { points: MSG.points } },
    { name: "100 points", draft: essay({ points: "100" }), want: {} },
    { name: "blank option", draft: mcq({ options: ["A", "", "C", "D"] }), want: { options: MSG.options } },
    { name: "long option", draft: mcq({ options: ["A", "b".repeat(301), "C", "D"] }), want: { options: MSG.optionLength } },
    { name: "no correct answer", draft: mcq({ correct: null }), want: { correct: MSG.correct } },
    { name: "no rubric", draft: essay({ rubric: " " }), want: { rubric: MSG.rubric } },
    { name: "long rubric", draft: essay({ rubric: "r".repeat(2001) }), want: { rubric: MSG.rubricLength } },
    { name: "essay ignores options", draft: essay({ options: ["", "", "", ""], correct: null }), want: {} },
  ];
  for (const c of cases) it(c.name, () => expect(checkDraft(c.draft)).toEqual(c.want));
});

describe("toInput", () => {
  const cases: { name: string; draft: QuestionDraft; want: unknown }[] = [
    {
      name: "choice: trimmed, options and correct index, no rubric",
      draft: mcq({ title: " Main idea ", options: [" A ", "B", "C", "D"], points: " 2 " }),
      want: { title: "Main idea", type: "MCQ", prompt: "<p>What is it?</p>", max_score: 2, options: ["A", "B", "C", "D"], correct_index: 1 },
    },
    {
      name: "essay: rubric, no options",
      draft: essay({ rubric: " Two checks. " }),
      want: { title: "Check a claim", type: "ESSAY", prompt: "<p>How?</p>", max_score: 5, rubric: "Two checks." },
    },
  ];
  for (const c of cases) it(c.name, () => expect(toInput(c.draft)).toEqual(c.want as ReturnType<typeof toInput>));
});

describe("labels", () => {
  const cases: { name: string; got: unknown; want: unknown }[] = [
    { name: "bank note", got: bankNote(11, 2), want: "11 multiple choice questions and 2 essay questions. Every student answers every question in the bank." },
    { name: "bank note, singular", got: bankNote(1, 1), want: "1 multiple choice question and 1 essay question. Every student answers every question in the bank." },
    { name: "meta without images", got: questionMeta("Q-1001", 0), want: "Q-1001" },
    { name: "meta with one image", got: questionMeta("Q-1001", 1), want: "Q-1001 · 1 image" },
    { name: "meta with images", got: questionMeta("Q-1002", 3), want: "Q-1002 · 3 images" },
    { name: "MCQ chip", got: typeChip("MCQ").label, want: "MCQ" },
    { name: "essay chip", got: typeChip("ESSAY").label, want: "Essay" },
    { name: "choice points", got: defaultPoints("MCQ"), want: 1 },
    { name: "essay points", got: defaultPoints("ESSAY"), want: 5 },
    { name: "new essay draft points", got: emptyDraft("ESSAY").points, want: "5" },
  ];
  for (const c of cases) it(c.name, () => expect(c.got).toEqual(c.want));
});

describe("literacyTab", () => {
  const cases: { param: string | null; want: string }[] = [
    { param: "bank", want: "bank" },
    { param: "graders", want: "graders" },
    { param: "results", want: "results" },
    { param: "settings", want: "results" },
    { param: null, want: "results" },
  ];
  for (const c of cases) it(String(c.param), () => expect(literacyTab(c.param)).toBe(c.want));
});

describe("filterTeachers", () => {
  const rows = [
    { full_name: "Hendra Wijaya", email: "hendra@school.id", classes: ["Physics 11-A"], is_grader: true },
    { full_name: "Siti Rahma", email: "siti@school.id", classes: ["History 10-B"], is_grader: false },
  ];
  const cases: { name: string; q: string; filter: GraderFilter; want: string[] }[] = [
    { name: "all", q: "", filter: "all", want: ["Hendra Wijaya", "Siti Rahma"] },
    { name: "can grade", q: "", filter: "grade", want: ["Hendra Wijaya"] },
    { name: "cannot grade", q: "", filter: "view", want: ["Siti Rahma"] },
    { name: "by class", q: "history", filter: "all", want: ["Siti Rahma"] },
    { name: "by email", q: "HENDRA@", filter: "all", want: ["Hendra Wijaya"] },
    { name: "search and filter", q: "siti", filter: "grade", want: [] },
  ];
  for (const c of cases) it(c.name, () => expect(filterTeachers(rows, c.q, c.filter).map((r) => r.full_name)).toEqual(c.want));
});

describe("toggleGrader", () => {
  const cases: { name: string; current: string[]; id: string; on: boolean; want: string[] }[] = [
    { name: "add", current: ["a"], id: "b", on: true, want: ["a", "b"] },
    { name: "remove", current: ["a", "b"], id: "a", on: false, want: ["b"] },
    { name: "add twice", current: ["a"], id: "a", on: true, want: ["a"] },
    { name: "remove absent", current: ["a"], id: "z", on: false, want: ["a"] },
  ];
  for (const c of cases) it(c.name, () => expect(toggleGrader(c.current, c.id, c.on)).toEqual(c.want));
});
