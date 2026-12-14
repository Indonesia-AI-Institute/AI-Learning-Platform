import { describe, it, expect, mock } from "bun:test";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { withQueryClient } from "./testUtils";
import type { LiteracyTestQuestion, LiteracyTestView } from "@/types/literacy.types";

mock.module("next/navigation", () => ({
  useRouter: () => ({ push: mock(), replace: mock(), refresh: mock() }),
  usePathname: () => "/literacy-test",
}));
// See AdminUsersScreen.test.tsx: the sidebar is stubbed, not what this is about.
mock.module("@/components/layout/Sidebar", () => ({
  Sidebar: () => null,
}));

const { StudentLiteracyTestScreen, GATE_MESSAGE } = await import("@/components/literacy/StudentLiteracyTestScreen");

const API = "http://localhost:8000/api/v1";

function q(position: number, type: "MCQ" | "ESSAY", over: Partial<LiteracyTestQuestion> = {}): LiteracyTestQuestion {
  return {
    position, type, prompt: `<p>Question text ${position}</p>`,
    options: type === "MCQ" ? ["Rare", "Plentiful", "Costly", "Ancient"] : [],
    max_score: type === "MCQ" ? 1 : 5, chosen_index: null, essay_text: null, ...over,
  };
}

const inProgress = (questions = [q(1, "MCQ", { chosen_index: 1 }), q(2, "MCQ"), q(3, "ESSAY")]): LiteracyTestView =>
  ({ state: "in_progress", ready: true, questions, result: null });

const submitted = (final = false): LiteracyTestView => ({
  state: "submitted", ready: true, questions: [],
  result: { mc_score: 1, mc_max: 2, essay_score: final ? 4 : null, essay_max: 5, blank: 1, final, total: final ? 71 : null, submitted_at: "2026-12-11T03:00:00Z" },
});

function renderScreen(view: LiteracyTestView) {
  server.use(http.get(`${API}/literacy/test`, () => HttpResponse.json(view)));
  const Wrapper = withQueryClient();
  return render(<Wrapper><StudentLiteracyTestScreen /></Wrapper>);
}

// An attempt in progress opens on the card; Continue resumes it.
async function resume(view = inProgress()) {
  server.use(http.post(`${API}/literacy/test/start`, () => HttpResponse.json(view)));
  renderScreen(view);
  await userEvent.click(await screen.findByRole("button", { name: "Continue the literacy test" }));
  await screen.findByText(`Question 1 of ${view.questions.length}`);
}

describe("StudentLiteracyTestScreen", () => {
  it("not started: the gate card with the PRD's message, then the test", async () => {
    let started = false;
    server.use(http.post(`${API}/literacy/test/start`, () => {
      started = true;
      return HttpResponse.json(inProgress());
    }));
    renderScreen({ state: "not_started", ready: true, questions: [], result: null });
    expect(await screen.findByText(GATE_MESSAGE)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Start the literacy test" }));
    expect(await screen.findByText("Question 1 of 3")).toBeInTheDocument();
    expect(started).toBe(true);
    expect(screen.queryByRole("timer")).not.toBeInTheDocument();
  });

  it("not ready: no start button", async () => {
    renderScreen({ state: "not_started", ready: false, questions: [], result: null });
    expect(await screen.findByText("The literacy test is not ready yet.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /start/i })).not.toBeInTheDocument();
  });

  it("in progress: opens on the card, Continue shows the saved answers, the grid and its note", async () => {
    await resume();
    expect(screen.getByText("Question text 1")).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: /Plentiful/ })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByText("1 of 3 answered")).toBeInTheDocument();
    expect(screen.getByText("1 and 2 are multiple choice. 3 is an essay.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Question 1, answered" })).toHaveAttribute("aria-current", "step");
    expect(screen.getByRole("button", { name: "Question 2, not answered" })).toBeInTheDocument();
  });

  it("saves a choice at once", async () => {
    const saved: unknown[] = [];
    server.use(http.put(`${API}/literacy/test/answers/:position`, async ({ request, params }) => {
      saved.push([params.position, await request.json()]);
      return HttpResponse.json({ position: Number(params.position), saved_at: "2026-12-11T03:00:00Z" });
    }));
    await resume();
    await userEvent.click(screen.getByRole("button", { name: "Question 2, not answered" }));
    await userEvent.click(screen.getByRole("radio", { name: /Costly/ }));
    expect(await screen.findByText("Saved")).toBeInTheDocument();
    expect(saved).toEqual([["2", { chosen_index: 2 }]]);
    expect(screen.getByText("2 of 3 answered")).toBeInTheDocument();
  });

  it("saves an essay when leaving the question", async () => {
    const saved: unknown[] = [];
    server.use(http.put(`${API}/literacy/test/answers/:position`, async ({ request, params }) => {
      saved.push([params.position, await request.json()]);
      return HttpResponse.json({ position: Number(params.position), saved_at: "2026-12-11T03:00:00Z" });
    }));
    await resume();
    await userEvent.click(screen.getByRole("button", { name: "Question 3, not answered" }));
    await userEvent.type(screen.getByRole("textbox"), "Check two sources");
    expect(screen.getByText("3 words")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Previous" }));
    await waitFor(() => expect(saved).toEqual([["3", { essay_text: "Check two sources" }]]));
  });

  it("says when a save fails", async () => {
    server.use(http.put(`${API}/literacy/test/answers/:position`, () => HttpResponse.json({ detail: "x" }, { status: 500 })));
    await resume();
    await userEvent.click(screen.getByRole("radio", { name: /Rare/ }));
    expect(await screen.findByText("Not saved. Check your connection.")).toBeInTheDocument();
  });

  it("submit names the blanks, then shows the done screen with Grading", async () => {
    server.use(http.post(`${API}/literacy/test/submit`, () => HttpResponse.json(submitted(false))));
    await resume();
    await userEvent.click(within(screen.getByRole("complementary", { name: "Question list" })).getByRole("button", { name: "Submit answers" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText("Not answered: questions 2, 3. These score zero.")).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Submit answers" }));
    expect(await screen.findByText("Test submitted")).toBeInTheDocument();
    expect(screen.getByText("1 / 2")).toBeInTheDocument();
    expect(screen.getByText("Grading")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Go to dashboard" })).toHaveAttribute("href", "/dashboard");
  });

  it("submitted and final: the essay score", async () => {
    renderScreen(submitted(true));
    expect(await screen.findByText("4 / 5")).toBeInTheDocument();
    expect(screen.queryByText("Grading")).not.toBeInTheDocument();
  });

  it("Save and exit goes back to the card, and Continue resumes", async () => {
    await resume();
    await userEvent.click(screen.getByRole("button", { name: "Save and exit" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByText("Your answers are saved. You can come back and finish later.")).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Save and exit" }));
    expect(await screen.findByRole("button", { name: "Continue the literacy test" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Continue the literacy test" }));
    expect(await screen.findByText("Question 1 of 3")).toBeInTheDocument();
  });
});
