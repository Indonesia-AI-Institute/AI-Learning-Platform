import { describe, it, expect, mock } from "bun:test";
import { useState } from "react";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { TEST_STUDENT } from "../mocks/handlers";
import { withQueryClient } from "./testUtils";

const replace = mock();
mock.module("next/navigation", () => ({
  useRouter: () => ({ push: mock(), replace, refresh: mock() }),
  usePathname: () => "/literacy/results",
}));
mock.module("@/components/layout/Sidebar", () => ({ Sidebar: () => null }));
// CKEditor needs a real browser; a textarea stands in (see TaskEditor.test.tsx).
mock.module("@/components/tasks/InstructionsEditor", () => ({
  default: function FakeEditor({ initialHtml, onChange, label }: { initialHtml: string; onChange: (h: string) => void; label: string }) {
    const [value, setValue] = useState(initialHtml);
    return <textarea aria-label={label} value={value} onChange={(e) => { setValue(e.target.value); onChange(e.target.value); }} />;
  },
}));

const { TeacherLiteracyScreen } = await import("@/components/literacy/TeacherLiteracyScreen");

const API = "http://localhost:8000/api/v1";
const ADMIN = { ...TEST_STUDENT, id: "admin-1", full_name: "Ada Admin", role: "admin" };

const summary = (over: Record<string, unknown> = {}) => ({
  id: "q-1", code: "Q-1001", title: "Main idea of a news article", type: "MCQ", max_score: 1, image_count: 1,
  updated_at: "2026-12-14T03:00:00Z", ...over,
});
const QUESTIONS = [summary(), summary({ id: "q-2", code: "Q-1002", title: "Check a health claim", type: "ESSAY", max_score: 5, image_count: 0 })];
const TEACHERS = [
  { user_id: "t-1", full_name: "Hendra Wijaya", email: "hendra@school.id", classes: ["Physics 11-A"], revisions: 4, is_grader: true },
  { user_id: "t-2", full_name: "Siti Rahma", email: "siti@school.id", classes: [], revisions: 0, is_grader: false },
];

type Gate = { require_literacy_test: boolean; gate_active: boolean; reason: "off" | "no_questions" | null };
const GATE_ON: Gate = { require_literacy_test: true, gate_active: true, reason: null };

function setup({ items = QUESTIONS, gate = GATE_ON } = {}) {
  const sent: { method: string; path: string; body: unknown }[] = [];
  let bank = [...items];
  server.use(
    http.get(`${API}/auth/me`, () => HttpResponse.json(ADMIN)),
    http.get(`${API}/admin/settings/literacy`, () => HttpResponse.json(gate)),
    http.put(`${API}/admin/settings/literacy`, async ({ request }) => {
      const body = (await request.json()) as { require_literacy_test: boolean };
      sent.push({ method: "PUT", path: "settings/literacy", body });
      const on = body.require_literacy_test;
      return HttpResponse.json({ require_literacy_test: on, gate_active: on, reason: on ? null : "off" });
    }),
    http.get(`${API}/literacy/results`, () => HttpResponse.json({
      can_grade: true, class: "all", tiles: { submitted: 3, needs_grading: 2, students: 40 }, classes: [], items: [], total: 0, skip: 0, limit: 10,
    })),
    http.get(`${API}/admin/literacy/questions`, ({ request }) => {
      const type = new URL(request.url).searchParams.get("type");
      const shown = bank.filter((q) => !type || q.type === type);
      return HttpResponse.json({
        items: shown, total: shown.length, skip: 0, limit: 10,
        mcq_count: bank.filter((q) => q.type === "MCQ").length, essay_count: bank.filter((q) => q.type === "ESSAY").length,
      });
    }),
    http.get(`${API}/admin/literacy/questions/q-1`, () => HttpResponse.json({
      ...summary(), prompt: "<p>What is the main idea?</p>", options: ["One", "Two", "Three", "Four"], correct_index: 2, rubric: null,
    })),
    http.post(`${API}/admin/literacy/questions`, async ({ request }) => {
      const body = await request.json();
      sent.push({ method: "POST", path: "questions", body });
      return HttpResponse.json({ ...summary({ id: "q-9", code: "Q-1003" }), prompt: "", options: [], correct_index: null, rubric: null }, { status: 201 });
    }),
    http.put(`${API}/admin/literacy/questions/q-1`, async ({ request }) => {
      sent.push({ method: "PUT", path: "questions/q-1", body: await request.json() });
      return HttpResponse.json({ ...summary(), prompt: "", options: [], correct_index: 0, rubric: null });
    }),
    http.delete(`${API}/admin/literacy/questions/:id`, ({ params }) => {
      sent.push({ method: "DELETE", path: `questions/${params.id}`, body: null });
      bank = bank.filter((q) => q.id !== params.id);
      return new HttpResponse(null, { status: 204 });
    }),
    http.get(`${API}/admin/literacy/teachers`, () => HttpResponse.json(TEACHERS)),
    http.put(`${API}/admin/literacy/graders`, async ({ request }) => {
      sent.push({ method: "PUT", path: "graders", body: await request.json() });
      return HttpResponse.json([]);
    }),
  );
  const Wrapper = withQueryClient();
  render(<Wrapper><TeacherLiteracyScreen initialTab="bank" /></Wrapper>);
  return { sent };
}

describe("Admin literacy test: question bank and graders (A-7, A-8, D-026)", () => {
  it("shows the tabs with counts and the bank, newest first, with type chips and image counts", async () => {
    setup();
    expect(await screen.findByText("Main idea of a news article")).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: /Results\s*2 to review/ })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: /Question bank\s*2/ })).toHaveAttribute("aria-selected", "true");
    expect(await screen.findByRole("tab", { name: /Graders\s*1 of 2/ })).toBeInTheDocument();
    expect(screen.queryByRole("tab", { name: /Test settings/ })).toBeNull();
    expect(screen.getByText("1 multiple choice question and 1 essay question. Every student answers every question in the bank.")).toBeInTheDocument();
    expect(screen.getByText("Q-1001 · 1 image")).toBeInTheDocument();
    const essay = screen.getByText("Check a health claim").closest("tr")!;
    expect(within(essay).getByText("Essay")).toBeInTheDocument();
    expect(within(essay).getByText("5")).toBeInTheDocument();
  });

  it("refuses an incomplete question with the design's messages, then sends a choice question", async () => {
    const { sent } = setup();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "New question" }));
    const dialog = await screen.findByRole("dialog", { name: "New question" });
    await user.click(within(dialog).getByRole("button", { name: "Add question" }));
    expect(await within(dialog).findByText("Add a title so you can find this question in the bank.")).toBeInTheDocument();
    expect(within(dialog).getByText("Add some text or an image to the question.")).toBeInTheDocument();
    expect(within(dialog).getByText("Fill in all four options.")).toBeInTheDocument();
    expect(sent).toHaveLength(0);

    await user.type(within(dialog).getByLabelText("Title"), "Author's purpose");
    await user.type(within(dialog).getByRole("textbox", { name: "Question" }), "<p>Why was it written?</p>");
    for (const [i, letter] of ["A", "B", "C", "D"].entries()) {
      await user.type(within(dialog).getByRole("textbox", { name: `Option ${letter}` }), `Answer ${i + 1}`);
    }
    await user.click(within(dialog).getByRole("radio", { name: "Option C is correct" }));
    await user.click(within(dialog).getByRole("button", { name: "Add question" }));
    await waitFor(() => expect(sent).toHaveLength(1));
    expect(sent[0].body).toEqual({
      title: "Author's purpose", type: "MCQ", prompt: "<p>Why was it written?</p>", max_score: 1,
      options: ["Answer 1", "Answer 2", "Answer 3", "Answer 4"], correct_index: 2,
    });
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "New question" })).toBeNull());
  });

  it("switches to an essay with five points and a grading prompt", async () => {
    const { sent } = setup();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "New question" }));
    const dialog = await screen.findByRole("dialog", { name: "New question" });
    await user.click(within(dialog).getByRole("button", { name: "Essay" }));
    expect(within(dialog).getByLabelText("Points")).toHaveValue("5");
    await user.type(within(dialog).getByLabelText("Title"), "Check a claim");
    await user.type(within(dialog).getByRole("textbox", { name: "Question" }), "<p>How?</p>");
    await user.click(within(dialog).getByRole("button", { name: "Add question" }));
    expect(await within(dialog).findByText("Write a grading prompt so the AI can grade fairly.")).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText("AI grading prompt"), "Two checks and a conclusion.");
    await user.click(within(dialog).getByRole("button", { name: "Add question" }));
    await waitFor(() => expect(sent).toHaveLength(1));
    expect(sent[0].body).toMatchObject({ type: "ESSAY", max_score: 5, rubric: "Two checks and a conclusion." });
  });

  it("edits a question with its type locked and the snapshot note", async () => {
    const { sent } = setup();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Edit Main idea of a news article" }));
    const dialog = await screen.findByRole("dialog", { name: "Edit question" });
    expect(await within(dialog).findByDisplayValue("Main idea of a news article")).toBeInTheDocument();
    expect(within(dialog).getByRole("button", { name: "Essay" })).toBeDisabled();
    expect(within(dialog).getByRole("radio", { name: "Option C is correct" })).toBeChecked();
    expect(within(dialog).getByText(/Changes apply to tests started from now/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole("radio", { name: "Option A is correct" }));
    await user.click(within(dialog).getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(sent).toHaveLength(1));
    expect(sent[0]).toMatchObject({ method: "PUT", body: { correct_index: 0, options: ["One", "Two", "Three", "Four"] } });
  });

  it("asks before closing a changed question", async () => {
    setup();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "New question" }));
    const dialog = await screen.findByRole("dialog", { name: "New question" });
    await user.type(within(dialog).getByLabelText("Title"), "Draft");
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(await screen.findByText("Discard changes?")).toBeInTheDocument();
  });

  it("deletes with confirm typed, warning on the last question", async () => {
    const { sent } = setup({ items: [QUESTIONS[0]] });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Delete Main idea of a news article" }));
    const dialog = await screen.findByRole("dialog", { name: "Delete question?" });
    expect(within(dialog).getByText(/no longer be drawn into new attempts/)).toBeInTheDocument();
    expect(within(dialog).getByText(/This is the last question in the bank/)).toBeInTheDocument();
    const button = within(dialog).getByRole("button", { name: "Delete question" });
    expect(button).toBeDisabled();
    await user.type(within(dialog).getByLabelText(/to confirm/), "confirm");
    await user.click(button);
    await waitFor(() => expect(sent).toEqual([{ method: "DELETE", path: "questions/q-1", body: null }]));
    expect(await screen.findByText("No questions yet. Add the first question to start the literacy test.")).toBeInTheDocument();
  });

  it("lists teachers and saves the whole grader set from a switch", async () => {
    const { sent } = setup();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("tab", { name: /Graders/ }));
    expect(replace).toHaveBeenCalledWith("/literacy/results?tab=graders", { scroll: false });
    expect(await screen.findByText("Hendra Wijaya")).toBeInTheDocument();
    expect(screen.getByText(/teachers can review and grade the literacy test/)).toHaveTextContent("1 of 2 teachers can review");
    expect(screen.getByText("Physics 11-A")).toBeInTheDocument();
    expect(screen.getByText("View only")).toBeInTheDocument();
    await user.click(screen.getByRole("switch", { name: "Siti Rahma can grade" }));
    await waitFor(() => expect(sent).toEqual([{ method: "PUT", path: "graders", body: { user_ids: ["t-1", "t-2"] } }]));
  });

  it("keeps a teacher on their results, without tabs", async () => {
    server.use(
      http.get(`${API}/auth/me`, () => HttpResponse.json({ ...ADMIN, role: "teacher" })),
      http.get(`${API}/literacy/results`, () => HttpResponse.json({
        can_grade: false, class: "mine", tiles: { submitted: 0, needs_grading: 0, students: 0 }, classes: [], items: [], total: 0, skip: 0, limit: 10,
      })),
    );
    const Wrapper = withQueryClient();
    render(<Wrapper><TeacherLiteracyScreen initialTab="bank" /></Wrapper>);
    expect(await screen.findByText("No literacy tests submitted yet.")).toBeInTheDocument();
    expect(screen.queryByRole("tab")).toBeNull();
  });

  // P-0 on this page (D-035): saved as it is switched, with what the gate does now.
  const gates = [
    { name: "on and holding", gate: GATE_ON, note: "On now: students who have not submitted the test can only open the test." },
    { name: "on with no questions", gate: { require_literacy_test: true, gate_active: false, reason: "no_questions" as const },
      note: "Not holding anyone yet: the question bank has no questions, so students are let through." },
    { name: "off", gate: { require_literacy_test: false, gate_active: false, reason: "off" as const },
      note: "Off: students can use the app without taking the test." },
  ];
  for (const c of gates) {
    it(`explains the literacy gate when ${c.name}`, async () => {
      setup({ gate: c.gate });
      expect(await screen.findByText(c.note)).toBeInTheDocument();
      expect(screen.getByRole("switch", { name: "Require the literacy test" })).toHaveAttribute(
        "aria-checked", String(c.gate.require_literacy_test),
      );
    });
  }

  it("saves the literacy requirement as it is switched", async () => {
    const { sent } = setup();
    const user = userEvent.setup();
    const toggle = await screen.findByRole("switch", { name: "Require the literacy test" });
    await waitFor(() => expect(toggle).toBeEnabled());
    await user.click(toggle);
    await waitFor(() => expect(sent).toEqual([{ method: "PUT", path: "settings/literacy", body: { require_literacy_test: false } }]));
    expect(await screen.findByText("Off: students can use the app without taking the test.")).toBeInTheDocument();
  });
});
