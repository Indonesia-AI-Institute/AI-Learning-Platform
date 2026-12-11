import { describe, it, expect, mock } from "bun:test";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { withQueryClient } from "./testUtils";

const push = mock();
mock.module("next/navigation", () => ({
  useRouter: () => ({ push, replace: mock(), refresh: mock() }),
}));

const { TaskChatActions, TaskStatusChip } = await import("@/components/tasks/TaskChatActions");

const API = "http://localhost:8000/api/v1";

function task(over: Record<string, unknown> = {}) {
  return {
    id: "t-1", title: "Task 1: Friction", description: null, due_date: null, class_id: "k-1",
    agent_id: "a-1", ended: false, my_status: "not_started", ...over,
  } as Parameters<typeof TaskChatActions>[0]["task"];
}

function chat(over: Record<string, unknown> = {}) {
  return {
    id: "c-1", student_id: "s-1", task_id: "t-1", task_title: "Task 1: Friction", status: "completed",
    completed_at: "2026-12-11T10:00:00Z", completed_by: "student", read_only_reason: "completed",
    read_only_note: "You completed this task. Your chat stays readable but takes no new messages.",
    ends_at: null, created_at: "2026-12-11T09:00:00Z", ...over,
  };
}

function renderActions(t: ReturnType<typeof task>) {
  const Wrapper = withQueryClient();
  return render(
    <Wrapper>
      <TaskStatusChip task={t} />
      <TaskChatActions task={t} />
    </Wrapper>
  );
}

// S-4, S-5: the chip and the actions per status.
describe("TaskChatActions per status", () => {
  const cases = [
    { name: "not started", over: {}, chip: "Not started", action: "Start chat", complete: false },
    { name: "in progress", over: { my_status: "in_progress", my_chat_id: "c-1" }, chip: "In progress", action: "Continue chat", complete: true },
    { name: "completed", over: { my_status: "completed", my_chat_id: "c-1" }, chip: "Completed", action: "View chat", complete: false },
  ];
  for (const c of cases) {
    it(c.name, () => {
      renderActions(task(c.over));
      expect(screen.getByText(c.chip)).toBeInTheDocument();
      expect(screen.getByRole("button", { name: c.action })).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "Complete task" }) !== null).toBe(c.complete);
    });
  }

  it("an ended task the student never started has no chat to open", () => {
    renderActions(task({ ended: true }));
    expect(screen.queryByRole("button", { name: "Start chat" })).toBeNull();
    expect(screen.getByText("This task has ended")).toBeInTheDocument();
  });
});

describe("TaskChatActions flows", () => {
  it("Start chat opens the one chat", async () => {
    push.mockClear();
    server.use(http.post(`${API}/chat/sessions/task/:taskId`, () => HttpResponse.json(chat({ status: "not_started" }), { status: 201 })));
    renderActions(task());
    await userEvent.click(screen.getByRole("button", { name: "Start chat" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/chat/c-1"));
  });

  it("Complete task asks first, then completes", async () => {
    let completed = 0;
    server.use(http.post(`${API}/chat/sessions/:id/complete`, () => {
      completed++;
      return HttpResponse.json(chat());
    }));
    renderActions(task({ my_status: "in_progress", my_chat_id: "c-1" }));
    await userEvent.click(screen.getByRole("button", { name: "Complete task" }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("Complete this task? Your chat stays readable but takes no new messages.");
    expect(completed).toBe(0);
    await userEvent.click(screen.getAllByRole("button", { name: "Complete task" }).at(-1)!);
    await waitFor(() => expect(completed).toBe(1));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("a refused completion shows the API's reason and stays open", async () => {
    server.use(http.post(`${API}/chat/sessions/:id/complete`, () =>
      HttpResponse.json({ detail: "This task is already completed." }, { status: 400 })));
    renderActions(task({ my_status: "in_progress", my_chat_id: "c-1" }));
    await userEvent.click(screen.getByRole("button", { name: "Complete task" }));
    await screen.findByRole("dialog");
    await userEvent.click(screen.getAllByRole("button", { name: "Complete task" }).at(-1)!);
    expect(await screen.findByRole("alert")).toHaveTextContent("This task is already completed.");
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });
});
