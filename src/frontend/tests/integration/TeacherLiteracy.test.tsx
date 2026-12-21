import { describe, it, expect, mock } from "bun:test";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { withQueryClient } from "./testUtils";

mock.module("next/navigation", () => ({
  useRouter: () => ({ push: mock(), replace: mock(), refresh: mock() }),
  usePathname: () => "/literacy/results",
}));
// See AdminUsersScreen.test.tsx: the sidebar is stubbed, not what this is about.
mock.module("@/components/layout/Sidebar", () => ({
  Sidebar: () => null,
}));

const { TeacherLiteracyScreen } = await import("@/components/literacy/TeacherLiteracyScreen");
const { LiteracyAttemptScreen } = await import("@/components/literacy/LiteracyAttemptScreen");

const API = "http://localhost:8000/api/v1";

function row(over: Record<string, unknown> = {}) {
  return {
    attempt_id: "a-1", student_id: "s-1", full_name: "Bima Pratama", id_number: "S-2026-104",
    mc_score: 8, mc_max: 10, essay_score: 7, essay_max: 10, is_final: true, total: 75,
    review_status: "ai_graded", submitted_at: "2026-10-13T07:32:00Z", ...over,
  };
}

function results(over: Record<string, unknown> = {}) {
  return {
    can_grade: true, class: "mine",
    tiles: { submitted: 2, needs_grading: 1, students: 30 },
    classes: [{ id: "k-1", name: "Physics 11-A", students: 28 }, { id: "k-9", name: "History 10-B", students: 25 }],
    items: [row(), row({ attempt_id: "a-2", full_name: "Citra Lestari", total: null, is_final: false, review_status: "needs_manual_grading" })],
    total: 2, skip: 0, limit: 10, ...over,
  };
}

function renderWith(node: React.ReactNode) {
  const Wrapper = withQueryClient();
  return render(<Wrapper>{node}</Wrapper>);
}

describe("TeacherLiteracyScreen (D-013)", () => {
  it("lets a grader review attempts, with PRD statuses and no total until final", async () => {
    server.use(http.get(`${API}/literacy/results`, () => HttpResponse.json(results())));
    renderWith(<TeacherLiteracyScreen />);

    const bima = (await screen.findByText("Bima Pratama")).closest("tr")!;
    expect(within(bima).getByText("8/10 · 7/10")).toBeInTheDocument();
    expect(within(bima).getByText("75%")).toBeInTheDocument();
    expect(within(bima).getByText("AI graded")).toBeInTheDocument();
    expect(within(bima).getByRole("link", { name: "Review Bima Pratama's attempt" })).toHaveAttribute("href", "/literacy/results/a-1");

    const citra = screen.getByText("Citra Lestari").closest("tr")!;
    expect(within(citra).getByText("—")).toBeInTheDocument();
    expect(within(citra).getByText("Needs manual grading")).toBeInTheDocument();

    expect(screen.getByText("Of 30 students in your classes")).toBeInTheDocument();
    expect(screen.getByText("Essays not graded yet")).toBeInTheDocument();
    expect(screen.queryByText(/You are not a grader/)).toBeNull();
    // The design's "Reviewed" is not a PRD status (D-013 point 5).
    expect(screen.queryByText("Reviewed")).toBeNull();
  });

  it("shows a non-grader scores and status with the note, and View instead of Review (D-037)", async () => {
    server.use(http.get(`${API}/literacy/results`, () => HttpResponse.json(results({ can_grade: false }))));
    renderWith(<TeacherLiteracyScreen />);

    expect(await screen.findByText("You are not a grader for the literacy test.")).toBeInTheDocument();
    expect(screen.getByText("Bima Pratama")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /Review/ })).toBeNull();
    expect(screen.getByRole("link", { name: "View Bima Pratama's attempt" })).toHaveAttribute("href", "/literacy/results/a-1");
    expect(screen.getByText("Waiting for a grader")).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "Class: My classes" }));
    expect(screen.queryByRole("option", { name: /All students/ })).toBeNull();
  });

  it("sends the search, class and status filters, and Reset clears them", async () => {
    const seen: URLSearchParams[] = [];
    server.use(http.get(`${API}/literacy/results`, ({ request }) => {
      seen.push(new URL(request.url).searchParams);
      return HttpResponse.json(results());
    }));
    renderWith(<TeacherLiteracyScreen />);
    await screen.findByText("Bima Pratama");

    await userEvent.type(screen.getByLabelText("Search by student name or ID"), "bima");
    await userEvent.click(screen.getByRole("button", { name: "Search" }));
    await waitFor(() => expect(seen.at(-1)?.get("q")).toBe("bima"));

    await userEvent.click(screen.getByRole("button", { name: "Class: My classes" }));
    await userEvent.type(screen.getByLabelText("Search classes"), "hist");
    expect(screen.queryByRole("option", { name: /Physics/ })).toBeNull();
    await userEvent.click(screen.getByRole("option", { name: /History 10-B/ }));
    await waitFor(() => expect(seen.at(-1)?.get("class")).toBe("k-9"));

    await userEvent.click(screen.getByRole("button", { name: "Reset" }));
    await waitFor(() => {
      const last = seen.at(-1)!;
      expect(last.get("q")).toBeNull();
      expect(last.get("class")).toBeNull();
    });
  });

  it("says when nothing is submitted, and when filters match nothing", async () => {
    server.use(http.get(`${API}/literacy/results`, ({ request }) => {
      const q = new URL(request.url).searchParams.get("q");
      return HttpResponse.json(results({ items: [], total: 0, tiles: { submitted: 0, needs_grading: 0, students: 3 }, q }));
    }));
    renderWith(<TeacherLiteracyScreen />);
    expect(await screen.findByText("No literacy tests submitted yet.")).toBeInTheDocument();

    await userEvent.type(screen.getByLabelText("Search by student name or ID"), "zzz");
    await userEvent.click(screen.getByRole("button", { name: "Search" }));
    expect(await screen.findByText("No results match your filters.")).toBeInTheDocument();
  });
});

function attempt(over: Record<string, unknown> = {}) {
  const base = {
    id: "a-1",
    student: { id: "s-1", full_name: "Bima Pratama", id_number: "S-2026-104" },
    class_names: ["Physics 11-A"], submitted_at: "2026-10-13T07:32:00Z",
    mc_score: 1, mc_max: 2, essay_score: 3, essay_max: 5, is_final: true, total: 57, review_status: "ai_graded", can_revise: true,
    answers: [
      { id: "m-1", position: 1, type: "MCQ", prompt: "<p>Which is an opinion?</p>", options: ["Jakarta is on Java", "Rainy days are boring"],
        correct_index: 1, chosen_index: 0, max_score: 1, auto_score: 0, score: 0, essay_text: null, grading_status: null,
        ai_score: null, ai_feedback: null, revised_score: null, revision_reason: null, revised_by_name: null, revised_at: null },
      { id: "m-2", position: 2, type: "MCQ", prompt: "<p>Strongest password?</p>", options: ["qwerty", "Tr4in!Lamp"],
        correct_index: 1, chosen_index: 1, max_score: 1, auto_score: 1, score: 1, essay_text: null, grading_status: null,
        ai_score: null, ai_feedback: null, revised_score: null, revision_reason: null, revised_by_name: null, revised_at: null },
      { id: "e-1", position: 3, type: "ESSAY", prompt: "<p>How would you check a health claim?</p>", options: [],
        correct_index: null, chosen_index: null, max_score: 5, auto_score: null, score: 3,
        essay_text: "I would look at who wrote it.", grading_status: "AI_GRADED", ai_score: 3,
        ai_feedback: "Names sensible checks.", revised_score: null, revision_reason: null, revised_by_name: null, revised_at: null },
    ],
  };
  return { ...base, ...over };
}

describe("LiteracyAttemptScreen (AS-6)", () => {
  it("shows choices with the right answer, and the essay's AI grade and feedback", async () => {
    server.use(http.get(`${API}/literacy/attempts/a-1`, () => HttpResponse.json(attempt())));
    renderWith(<LiteracyAttemptScreen attemptId="a-1" />);

    expect(await screen.findByRole("heading", { name: "Bima Pratama" })).toBeInTheDocument();
    expect(screen.getByText("57%")).toBeInTheDocument();
    const q1 = screen.getByRole("article", { name: "Question 1" });
    expect(within(q1).getByText("Incorrect")).toBeInTheDocument();
    expect(within(q1).getByText("A. Jakarta is on Java")).toBeInTheDocument();
    expect(within(q1).getByText("B. Rainy days are boring")).toBeInTheDocument();
    const q3 = screen.getByRole("article", { name: "Question 3" });
    expect(within(q3).getByText("AI grade 3 / 5")).toBeInTheDocument();
    expect(within(q3).getByText("Names sensible checks.")).toBeInTheDocument();
    expect(within(q3).queryByRole("button", { name: "Restore AI grade" })).toBeNull();

    await userEvent.click(screen.getByRole("button", { name: /Incorrect answers/ }));
    expect(screen.getAllByRole("article")).toHaveLength(1);
  });

  it("revises a grade with the PRD's checks, and shows the new total", async () => {
    let sent: unknown = null;
    server.use(
      http.get(`${API}/literacy/attempts/a-1`, () => HttpResponse.json(attempt())),
      http.put(`${API}/literacy/attempts/a-1/answers/e-1/revision`, async ({ request }) => {
        sent = await request.json();
        const a = attempt();
        a.answers[2] = { ...a.answers[2], score: 5, grading_status: "REVISED", revised_score: 5,
          revision_reason: "Credits the second source.", revised_by_name: "Hendra Wijaya" };
        return HttpResponse.json({ ...a, essay_score: 5, total: 86, review_status: "revised" });
      }),
    );
    renderWith(<LiteracyAttemptScreen attemptId="a-1" />);
    await userEvent.click(await screen.findByRole("button", { name: "Revise grade" }));

    const dialog = await screen.findByRole("dialog");
    const score = within(dialog).getByLabelText("New score");
    await userEvent.clear(score);
    await userEvent.type(score, "6");
    expect(within(dialog).getByText("Enter a whole number from 0 to 5.")).toBeInTheDocument();
    await userEvent.clear(score);
    await userEvent.type(score, "5");
    expect(within(dialog).getByText("Essay changes from 3 to 5. Total becomes 86%.")).toBeInTheDocument();

    await userEvent.type(within(dialog).getByLabelText("Reason for the change"), "short");
    await userEvent.click(within(dialog).getByRole("button", { name: "Save revised grade" }));
    expect(within(dialog).getByText("Enter a reason of 10 to 500 characters.")).toBeInTheDocument();
    expect(sent).toBeNull();

    await userEvent.type(within(dialog).getByLabelText("Reason for the change"), " but it credits the second source.");
    await userEvent.click(within(dialog).getByRole("button", { name: "Save revised grade" }));
    await waitFor(() => expect(sent).toEqual({ score: 5, reason: "short but it credits the second source." }));
    expect(await screen.findByText("Revised by Hendra Wijaya from 3 to 5. Reason: Credits the second source.")).toBeInTheDocument();
    expect(screen.getByText("86%")).toBeInTheDocument();
    expect(screen.getByText("1 essay grade revised. Totals above already include the changes.")).toBeInTheDocument();
  });

  it("restores the AI grade after confirming", async () => {
    const revised = attempt();
    revised.answers[2] = { ...revised.answers[2], score: 5, grading_status: "REVISED", revised_score: 5,
      revision_reason: "Credits the second source.", revised_by_name: "Hendra Wijaya" };
    let restored = false;
    server.use(
      http.get(`${API}/literacy/attempts/a-1`, () => HttpResponse.json(revised)),
      http.delete(`${API}/literacy/attempts/a-1/answers/e-1/revision`, () => {
        restored = true;
        return HttpResponse.json(attempt());
      }),
    );
    renderWith(<LiteracyAttemptScreen attemptId="a-1" />);
    await userEvent.click(await screen.findByRole("button", { name: "Restore AI grade" }));
    const confirm = await screen.findByRole("alertdialog");
    expect(within(confirm).getByText(/goes back to what the AI gave \(3 out of 5\) instead of your revised 5/)).toBeInTheDocument();
    await userEvent.click(within(confirm).getByRole("button", { name: "Restore AI grade" }));
    await waitFor(() => expect(restored).toBe(true));
    await waitFor(() => expect(screen.queryByText(/Revised by/)).toBeNull());
  });

  it("shows a Failed essay as needing manual grading, and a refused page's message", async () => {
    const failed = attempt({ is_final: false, total: null });
    failed.answers[2] = { ...failed.answers[2], score: null, grading_status: "FAILED", ai_score: null, ai_feedback: null };
    server.use(http.get(`${API}/literacy/attempts/a-1`, () => HttpResponse.json(failed)));
    const { unmount } = renderWith(<LiteracyAttemptScreen attemptId="a-1" />);
    const q3 = await screen.findByRole("article", { name: "Question 3" });
    expect(within(q3).getByText("Needs manual grading")).toBeInTheDocument();
    expect(within(q3).getByText("AI grading failed")).toBeInTheDocument();
    expect(screen.getByText("Final once every essay is graded")).toBeInTheDocument();
    unmount();

    server.use(http.get(`${API}/literacy/attempts/a-1`, () =>
      HttpResponse.json({ detail: "Literacy test attempt not found" }, { status: 404 })));
    renderWith(<LiteracyAttemptScreen attemptId="a-1" />);
    expect(await screen.findByText("Literacy test attempt not found")).toBeInTheDocument();
  });

  // PRD p.35 (WP-13): a 403 is the shared no-access page with a way home.
  it("shows the no-access page on a 403", async () => {
    server.use(http.get(`${API}/literacy/attempts/a-1`, () =>
      HttpResponse.json({ detail: "You don't have access to this page." }, { status: 403 })));
    renderWith(<LiteracyAttemptScreen attemptId="a-1" />);
    expect(await screen.findByText("You don't have access to this page.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Go to dashboard" })).toHaveAttribute("href", "/dashboard");
  });

  // Teacher-LiteracyView, D-037: a teacher who is not a grader reads every
  // answer, with the lock note and no Revise or Restore.
  it("is read only for a teacher who is not a grader", async () => {
    const view = attempt({ can_revise: false });
    view.answers[2] = { ...view.answers[2], grading_status: "REVISED", revised_score: 4,
      revision_reason: "Credits the second source.", revised_by_name: "Hendra Wijaya" };
    server.use(http.get(`${API}/literacy/attempts/a-1`, () => HttpResponse.json(view)));
    renderWith(<LiteracyAttemptScreen attemptId="a-1" />);
    expect(await screen.findByText(/you are not a grader for the literacy test/)).toBeInTheDocument();
    const q3 = screen.getByRole("article", { name: "Question 3" });
    expect(within(q3).getByText("I would look at who wrote it.")).toBeInTheDocument();
    expect(within(q3).getByText("View only. Only graders can revise this grade.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Revise grade" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Restore AI grade" })).toBeNull();
  });

  // The 21 Dec bug: a grader's score on an essay the AI failed read
  // "AI grading in progress".
  it("does not call a manually graded failed essay in progress", async () => {
    const manual = attempt();
    manual.answers[2] = { ...manual.answers[2], score: 4, grading_status: "REVISED", ai_score: null, ai_feedback: null,
      revised_score: 4, revision_reason: "Graded by hand after the AI failed.", revised_by_name: "Hendra Wijaya" };
    server.use(http.get(`${API}/literacy/attempts/a-1`, () => HttpResponse.json(manual)));
    renderWith(<LiteracyAttemptScreen attemptId="a-1" />);
    const q3 = await screen.findByRole("article", { name: "Question 3" });
    expect(within(q3).getByText("No AI grade")).toBeInTheDocument();
    expect(within(q3).queryByText(/in progress/i)).toBeNull();
  });
});
