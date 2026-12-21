import { describe, it, expect, mock } from "bun:test";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { withQueryClient } from "./testUtils";

mock.module("next/navigation", () => ({
  usePathname: () => "/classes/k1",
  useRouter: () => ({ push: mock(), replace: mock(), refresh: mock() }),
}));
mock.module("@/components/layout/Sidebar", () => ({ Sidebar: () => null }));

const { StudentClassDetailScreen } = await import("@/components/classes/StudentClassDetailScreen");
const API = "http://localhost:8000/api/v1";

const task = (id: string, title: string, my_status: string, created_at: string, my_chat_id?: string) =>
  ({ id, title, class_id: "k1", agent_id: "g", my_status, created_at, my_chat_id });

const material = (id: string, file_name: string, file_type: string) => ({
  id, class_id: "k1", file_name, file_type, size_bytes: 482304, added_by: "t", added_by_name: "Hendra Wijaya", created_at: "2026-11-02T00:00:00Z",
});

function useApi(opts: { state?: string; start?: string; materials?: unknown[] } = {}) {
  server.use(
    http.get(`${API}/classes/k1`, () => HttpResponse.json({
      id: "k1", code: "CLS-0001", name: "Physics 11-A", description: "Grade 11 physics.", owner_id: "t",
      owner: { id: "t", full_name: "Hendra Wijaya" }, start_date: opts.start ?? "2026-07-13", end_date: "2026-12-18",
      state: opts.state ?? "active", created_at: null,
    })),
    http.get(`${API}/classes/k1/materials`, () => HttpResponse.json(opts.materials ?? [])),
    http.get(`${API}/tasks/class/k1`, () => HttpResponse.json([
      task("t1", "Newton's laws", "completed", "2026-11-01T00:00:00Z", "c1"),
      task("t2", "Inclined planes", "in_progress", "2026-12-01T00:00:00Z", "c2"),
      task("t3", "Momentum", "not_started", "2026-12-05T00:00:00Z"),
    ])),
    http.get(`${API}/chat/sessions/my`, () => HttpResponse.json([
      { id: "c1", student_id: "s", task_id: "t1", task_title: "Newton's laws", status: "completed", completed_at: null, completed_by: null, created_at: "2026-11-02T00:00:00Z", updated_at: "2026-11-03T00:00:00Z" },
      { id: "c2", student_id: "s", task_id: "t2", task_title: "Inclined planes", status: "in_progress", completed_at: null, completed_by: null, created_at: "2026-12-02T00:00:00Z", updated_at: "2026-12-10T03:08:00Z", prompts_count: 12 },
    ])),
  );
}

function renderScreen() {
  const Wrapper = withQueryClient();
  return render(<Wrapper><StudentClassDetailScreen classId="k1" /></Wrapper>);
}

describe("StudentClassDetailScreen", () => {
  it("shows the no-access page for a class the student has not joined (403, PRD p.35)", async () => {
    useApi();
    server.use(http.get(`${API}/classes/k1`, () => HttpResponse.json({ detail: "You are not enrolled in this class." }, { status: 403 })));
    renderScreen();
    expect(await screen.findByText("You don't have access to this page.")).toBeInTheDocument();
  });

  it("shows the PRD empty text, with no action, when the class has no tasks (PRD p.34)", async () => {
    useApi();
    server.use(http.get(`${API}/tasks/class/k1`, () => HttpResponse.json([])));
    renderScreen();
    expect(await screen.findByText("Your teacher has not added tasks yet.")).toBeInTheDocument();
  });

  it("shows the class header and tasks newest first with their actions (PRD S-4, S-5)", async () => {
    useApi();
    renderScreen();
    expect(await screen.findByRole("heading", { name: "Physics 11-A", level: 2 })).toBeInTheDocument();
    expect(screen.getByText(/Taught by/)).toHaveTextContent("Taught by Hendra Wijaya. 13 Jul 2026 to 18 Dec 2026.");
    const rows = screen.getAllByRole("article").map((a) => a.getAttribute("aria-label"));
    expect(rows).toEqual(["Momentum", "Inclined planes", "Newton's laws"]);
    expect(within(screen.getByRole("article", { name: "Momentum" })).getByRole("button", { name: "Start chat" })).toBeInTheDocument();
    const inProgress = screen.getByRole("article", { name: "Inclined planes" });
    expect(within(inProgress).getByRole("button", { name: "Complete task" })).toBeInTheDocument();
    expect(within(inProgress).getByRole("button", { name: "Continue chat" })).toBeInTheDocument();
    expect(within(screen.getByRole("article", { name: "Newton's laws" })).getByRole("button", { name: "View chat" })).toBeInTheDocument();
  });

  it("lists my chats with a link to each and searches by task (PRD S-8)", async () => {
    const user = userEvent.setup();
    useApi();
    renderScreen();
    await user.click(await screen.findByRole("tab", { name: /My chats/ }));
    expect(await screen.findByRole("link", { name: "View chat for Inclined planes" })).toHaveAttribute("href", "/chat/c2");
    expect(screen.getByText("Thu 10 Dec, 10:08")).toBeInTheDocument();
    await user.type(screen.getByRole("searchbox", { name: "Search chats" }), "newton");
    await user.click(screen.getByRole("button", { name: "Search" }));
    expect(screen.queryByRole("link", { name: "View chat for Inclined planes" })).toBeNull();
    expect(screen.getByRole("link", { name: "View chat for Newton's laws" })).toBeInTheDocument();
  });

  it("shows the prompts count of each chat (PRD S-8)", async () => {
    const user = userEvent.setup();
    useApi();
    renderScreen();
    await user.click(await screen.findByRole("tab", { name: /My chats/ }));
    await screen.findByRole("link", { name: "View chat for Inclined planes" });
    expect(screen.getByText("12")).toBeInTheDocument();
  });

  it("in an Upcoming class, Start chat is disabled with the opening day (PRD SS-1)", async () => {
    useApi({ state: "upcoming", start: "2027-01-04" });
    renderScreen();
    const row = await screen.findByRole("article", { name: "Momentum" });
    expect(within(row).getByRole("button", { name: "Start chat" })).toBeDisabled();
    expect(within(row).getByText("Chats open on Mon 4 Jan")).toBeInTheDocument();
  });

  it("lists the class files, searches them and downloads one (PRD S-7, SS-5)", async () => {
    const user = userEvent.setup();
    let downloaded = "";
    useApi({ materials: [material("m1", "Newton notes.pdf", "pdf"), material("m2", "Lab sheet.docx", "docx")] });
    server.use(http.get(`${API}/materials/:id/download`, ({ params }) => {
      downloaded = String(params.id);
      return new HttpResponse(new Blob(["x"]), { headers: { "Content-Type": "application/pdf" } });
    }));
    renderScreen();
    await user.click(await screen.findByRole("tab", { name: /Materials/ }));
    expect(await screen.findByText("Newton notes.pdf")).toBeInTheDocument();
    expect(screen.getByText("Lab sheet.docx")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Delete/ })).toBeNull();

    await user.type(screen.getByRole("searchbox", { name: "Search files" }), "lab");
    await user.click(screen.getByRole("button", { name: "Search" }));
    expect(screen.queryByText("Newton notes.pdf")).toBeNull();

    await user.click(screen.getByRole("button", { name: "Download Lab sheet.docx" }));
    await waitFor(() => expect(downloaded).toBe("m2"));

    await user.clear(screen.getByRole("searchbox", { name: "Search files" }));
    await user.type(screen.getByRole("searchbox", { name: "Search files" }), "chemistry");
    await user.click(screen.getByRole("button", { name: "Search" }));
    expect(screen.getByText("No files match your search.")).toBeInTheDocument();
  });

  it("says when the class has no files (PRD S-7)", async () => {
    const user = userEvent.setup();
    useApi();
    renderScreen();
    await user.click(await screen.findByRole("tab", { name: /Materials/ }));
    expect(await screen.findByText("No files yet.")).toBeInTheDocument();
  });
});
