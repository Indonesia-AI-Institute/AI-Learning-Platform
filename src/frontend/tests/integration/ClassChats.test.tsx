import { describe, it, expect, mock } from "bun:test";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { TEST_STUDENT } from "../mocks/handlers";
import { withQueryClient } from "./testUtils";

mock.module("next/navigation", () => ({
  useRouter: () => ({ push: mock(), replace: mock(), refresh: mock() }),
}));
mock.module("@/components/layout/Sidebar", () => ({
  Sidebar: () => null,
}));

const { ClassDetailScreen } = await import("@/components/classes/ClassDetailScreen");

const API = "http://localhost:8000/api/v1";
const TEACHER = { ...TEST_STUDENT, id: "t-1", full_name: "Ratna Dewi", role: "teacher" };

const klass = {
  id: "k-1", code: "CLS-0001", name: "Physics 7A", description: null, state: "active",
  start_date: "2026-07-13", end_date: "2026-12-20", owner: { id: "t-1", full_name: "Ratna Dewi" },
  task_count: 2, student_count: 1, material_count: 0, created_at: null,
};
const task = {
  id: "t-1", class_id: "k-1", title: "Inclined planes", description: "<p>Ramps.</p>",
  due_date: null, agent_id: "a-1", agent_name: "Socratic coach", chats_count: 2, created_at: "2026-12-01T00:00:00Z",
};
const rows = [
  {
    chat_id: "c-1", student_id: "s-1", student_name: "Budi Santoso", id_number: "2024-0042", task_id: "t-1",
    task_title: "Inclined planes", prompts: 3, level: "constructive", classifier: "AI", ai_status: "Ready", last_active: "2026-12-14T03:00:00Z",
  },
  {
    chat_id: "c-2", student_id: "s-2", student_name: "Sari Wulan", id_number: null, task_id: "t-1",
    task_title: "Inclined planes", prompts: 1, level: null, classifier: "AI", ai_status: "Pending", last_active: "2026-12-14T04:00:00Z",
  },
];
const review = {
  chat_id: "c-1",
  student: { id: "s-1", name: "Budi Santoso", id_number: "2024-0042" },
  task: { id: "t-1", title: "Inclined planes" },
  last_active: "2026-12-14T03:00:00Z",
  prompts: 2,
  messages: [
    { role: "user", content: "Why does the block slide?", created_at: "2026-12-14T02:00:00Z" },
    { role: "assistant", content: "What forces act on it?", created_at: "2026-12-14T02:00:05Z",
      sources: [{ kind: "search", title: "Inclined plane", url: "https://en.wikipedia.org/wiki/Inclined_plane" }] },
    { role: "user", content: "Gravity and friction, so it slides when gravity wins.", created_at: "2026-12-14T02:01:00Z" },
  ],
  ai: { status: "Ready", level: "constructive", reason: "The student explains in their own words.", at: "2026-12-14T03:01:00Z" },
  revision: null,
  classifier: "AI",
};

// The owner teacher's class detail (WP-8, D-030) on the /classes routes.
function setup(extra: Parameters<typeof server.use> = []) {
  const seen: URLSearchParams[] = [];
  // The first matching handler wins, so a test's own come first.
  server.use(
    ...extra,
    http.get(`${API}/auth/me`, () => HttpResponse.json(TEACHER)),
    http.get(`${API}/classes/k-1/card`, () => HttpResponse.json(klass)),
    http.get(`${API}/classes/k-1/students`, () => HttpResponse.json([])),
    http.get(`${API}/classes/k-1/tasks`, () => HttpResponse.json([task, { ...task, id: "t-2", title: "Free fall", chats_count: 0 }])),
    http.get(`${API}/classes/k-1/materials`, () => HttpResponse.json([])),
    http.get(`${API}/classes/k-1/chats`, ({ request }) => {
      const q = new URL(request.url).searchParams;
      seen.push(q);
      const filtered = q.get("search") === "nobody" ? [] : rows;
      return HttpResponse.json({ items: filtered, total: filtered.length, skip: Number(q.get("skip")), limit: Number(q.get("limit")) });
    }),
  );
  const Wrapper = withQueryClient();
  render(<Wrapper><ClassDetailScreen classId="k-1" scope="teacher" /></Wrapper>);
  return { seen };
}

describe("ClassDetailScreen, teacher scope", () => {
  it("loads the class from the owner routes and offers the PRD empty texts with their actions", async () => {
    const user = userEvent.setup();
    setup();
    expect(await screen.findByText("Physics 7A")).toBeInTheDocument();
    expect(await screen.findByText("No students yet. Share the invitation code to let students join.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Invitation" })).toBeInTheDocument();
    await user.click(screen.getByRole("tab", { name: /Materials/ }));
    expect(await screen.findByText("No files yet.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Upload" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /All classes/ })).toHaveAttribute("href", "/classes");
  });

  it("shows the no-access page for another teacher's class (403, PRD p.35)", async () => {
    setup([http.get(`${API}/classes/k-1/card`, () => HttpResponse.json({ detail: "Access denied." }, { status: 403 }))]);
    expect(await screen.findByText("You don't have access to this page.")).toBeInTheDocument();
    expect(screen.queryByText("Access denied.")).toBeNull();
  });

  it("shows the PRD empty text with New task when the class has no tasks (PRD p.34)", async () => {
    const user = userEvent.setup();
    setup([http.get(`${API}/classes/k-1/tasks`, () => HttpResponse.json([]))]);
    await user.click(await screen.findByRole("tab", { name: /Tasks/ }));
    expect(await screen.findByText("No tasks yet. Add the first task for this class.")).toBeInTheDocument();
    const empty = screen.getByText("No tasks yet. Add the first task for this class.");
    expect(within(empty).getByRole("button", { name: "New task" })).toBeInTheDocument();
  });

  it("lists chats with the PRD columns, Pending while the AI has not finished (T-13, I-4)", async () => {
    const user = userEvent.setup();
    const { seen } = setup();
    await user.click(await screen.findByRole("tab", { name: "Chats 2" }));
    const budi = (await screen.findByText("Budi Santoso")).closest("tr")!;
    expect(screen.getAllByRole("columnheader").map((h) => h.textContent)).toEqual(
      ["Student", "Task", "Total prompts", "ICAP classification", "Classifier", "AI status", "Actions"],
    );
    expect(within(budi).getByText("2024-0042")).toBeInTheDocument();
    expect(within(budi).getByText("Constructive")).toBeInTheDocument();
    expect(within(budi).getByText("Ready")).toBeInTheDocument();
    const sari = screen.getByText("Sari Wulan").closest("tr")!;
    expect(within(sari).getAllByText("Pending")).toHaveLength(2);
    expect(screen.getByText("Showing 1–2 of 2 chats")).toBeInTheDocument();
    expect(seen.at(-1)?.get("skip")).toBe("0");
    expect(seen.at(-1)?.get("limit")).toBe("10");
    expect(seen.at(-1)?.has("classifier")).toBe(false);
  });

  it("sends the filters only on Search, and Reset clears them (T-12)", async () => {
    const user = userEvent.setup();
    const { seen } = setup();
    await user.click(await screen.findByRole("tab", { name: /Chats/ }));
    await screen.findByText("Budi Santoso");
    const before = seen.length;

    await user.type(screen.getByLabelText("Search chats"), "nobody");
    await user.selectOptions(screen.getByLabelText("Classifier"), "teacher");
    await user.click(screen.getByRole("button", { name: "Task: All tasks" }));
    const picker = screen.getByRole("dialog", { name: "Choose task" });
    await user.type(within(picker).getByLabelText("Search tasks"), "zzz");
    expect(within(picker).getByText("No task matches.")).toBeInTheDocument();
    await user.clear(within(picker).getByLabelText("Search tasks"));
    await user.click(within(picker).getByRole("option", { name: /Inclined planes/ }));
    expect(seen.length).toBe(before);

    await user.click(screen.getByRole("button", { name: "Search" }));
    expect(await screen.findByText("No chats match these filters.")).toBeInTheDocument();
    const q = seen.at(-1)!;
    expect([q.get("search"), q.get("task_id"), q.get("classifier")]).toEqual(["nobody", "t-1", "teacher"]);

    await user.click(within(screen.getByText("No chats match these filters.").parentElement!).getByRole("button", { name: "Reset" }));
    expect(await screen.findByText("Budi Santoso")).toBeInTheDocument();
    const r = seen.at(-1)!;
    expect([r.has("search"), r.has("task_id"), r.has("classifier")]).toEqual([false, false, false]);
  });

  it("fetches again on Search with unchanged filters, to show a finished classification", async () => {
    const user = userEvent.setup();
    const { seen } = setup();
    await user.click(await screen.findByRole("tab", { name: /Chats/ }));
    await screen.findByText("Budi Santoso");
    const before = seen.length;
    await user.click(screen.getByRole("button", { name: "Search" }));
    await waitFor(() => expect(seen.length).toBe(before + 1));
  });

  it("opens the Chats tab filtered to a task from Chats (n) (T-9)", async () => {
    const user = userEvent.setup();
    const { seen } = setup();
    await user.click(await screen.findByRole("tab", { name: /Tasks/ }));
    await user.click(await screen.findByRole("button", { name: "Show chats for Inclined planes" }));
    expect(await screen.findByRole("button", { name: "Task: Inclined planes" })).toBeInTheDocument();
    await waitFor(() => expect(seen.at(-1)?.get("task_id")).toBe("t-1"));
  });

  it("says when the class has no chats at all", async () => {
    const user = userEvent.setup();
    setup([http.get(`${API}/classes/k-1/chats`, () => HttpResponse.json({ items: [], total: 0, skip: 0, limit: 10 }))]);
    await user.click(await screen.findByRole("tab", { name: /Chats/ }));
    expect(await screen.findByText("No chats yet. Chats appear here once students start a task.")).toBeInTheDocument();
  });
});

describe("ChatReviewDialog", () => {
  async function openReview(extra: Parameters<typeof server.use> = []) {
    const user = userEvent.setup();
    setup(extra);
    await user.click(await screen.findByRole("tab", { name: /Chats/ }));
    await user.click(await screen.findByRole("button", { name: "Show chat of Budi Santoso for Inclined planes" }));
    return { user, dialog: await screen.findByRole("dialog") };
  }

  it("shows prompts, the full chat, and the AI classification with its reasoning (I-5..I-7)", async () => {
    const { user, dialog } = await openReview([http.get(`${API}/chats/c-1/review`, () => HttpResponse.json(review))]);
    expect(await within(dialog).findByText(/· Prompt 2$/)).toBeInTheDocument();
    expect(within(dialog).queryByText("What forces act on it?")).toBeNull();
    await user.click(within(dialog).getByRole("tab", { name: "Chats" }));
    expect(within(dialog).getByText("What forces act on it?")).toBeInTheDocument();
    // The reply's web sources (D-035) open in a new tab.
    const source = within(within(dialog).getByRole("navigation", { name: "Sources" })).getByRole("link", { name: /Inclined plane/ });
    expect(source).toHaveAttribute("href", "https://en.wikipedia.org/wiki/Inclined_plane");
    expect(source).toHaveAttribute("rel", "noopener noreferrer");
    expect(within(dialog).getByText("AI tutor")).toBeInTheDocument();
    const ai = within(dialog).getByRole("region", { name: "AI classification" });
    expect(within(ai).getByText("Constructive")).toBeInTheDocument();
    expect(within(ai).getByText("The student explains in their own words.")).toBeInTheDocument();
    expect(within(dialog).getByText("Not revised. The AI classification stands.")).toBeInTheDocument();
  });

  it("checks the reason, then saves a revision and keeps the AI result (I-9, I-10)", async () => {
    let body: unknown = null;
    const { user, dialog } = await openReview([
      http.get(`${API}/chats/c-1/review`, () => HttpResponse.json(review)),
      http.put(`${API}/chats/c-1/revision`, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json({
          ...review, classifier: "Teacher",
          revision: { level: "interactive", reason: "They argue with the tutor.", revised_by_name: "Ratna Dewi", revised_at: "2026-12-15T01:00:00Z" },
        });
      }),
    ]);
    await user.click(await within(dialog).findByRole("button", { name: "Revise classification" }));
    expect(within(dialog).getAllByRole("radio").map((r) => r.textContent)).toEqual(["Interactive", "Constructive", "Active", "Passive"]);
    await user.click(within(dialog).getByRole("radio", { name: "Interactive" }));
    await user.type(within(dialog).getByLabelText("Reason"), "too short");
    await user.click(within(dialog).getByRole("button", { name: "Save revision" }));
    expect(within(dialog).getByRole("alert")).toHaveTextContent("Enter a reason of 10 to 500 characters.");
    expect(body).toBeNull();

    await user.clear(within(dialog).getByLabelText("Reason"));
    await user.type(within(dialog).getByLabelText("Reason"), "They argue with the tutor.");
    await user.click(within(dialog).getByRole("button", { name: "Save revision" }));
    await waitFor(() => expect(body).toEqual({ level: "interactive", reason: "They argue with the tutor." }));
    const revision = await within(dialog).findByRole("region", { name: "Teacher revision" });
    expect(await within(revision).findByText("Interactive")).toBeInTheDocument();
    expect(within(revision).getByRole("button", { name: "Edit revision" })).toBeInTheDocument();
    expect(within(within(dialog).getByRole("region", { name: "AI classification" })).getByText("Constructive")).toBeInTheDocument();
  });

  it("offers a revision while Pending and says the job is running (Flow 7)", async () => {
    const pending = { ...review, ai: { status: "Pending", level: null, reason: null, at: null } };
    const { dialog } = await openReview([http.get(`${API}/chats/c-1/review`, () => HttpResponse.json(pending))]);
    expect(await within(dialog).findByText("Classification is running in the background.")).toBeInTheDocument();
    expect(within(dialog).getByText(/has not finished classifying this chat yet/)).toBeInTheDocument();
    expect(within(dialog).getByRole("button", { name: "Revise classification" })).toBeInTheDocument();
  });

  it("shows the API's refusal when the class is not the teacher's", async () => {
    const { dialog } = await openReview([
      http.get(`${API}/chats/c-1/review`, () => HttpResponse.json({ detail: "Access denied." }, { status: 403 })),
    ]);
    expect(await within(dialog).findByText("Access denied.")).toBeInTheDocument();
  });
});

// CLS-STATE (WP-17): an Ended class is read only for its teacher, who can
// still review chats and extend the end date; admins keep every control.
describe("ClassDetailScreen, ended class", () => {
  const NOTE = "This class has ended. You can read it, review chats and revise ICAP levels, and extend the end date.";
  const student = {
    student_id: "s-1", full_name: "Budi Santoso", email: "b@x.id", id_number: "2024-0042", status: "suspended",
    enrolled_at: null, chats_count: 1, literacy_score: null, literacy_grading: false,
  };
  const cases = [
    { name: "teacher, ended: locked with the note", scope: "teacher" as const, state: "ended", locked: true },
    { name: "teacher, active: open", scope: "teacher" as const, state: "active", locked: false },
    { name: "admin, ended: open", scope: "admin" as const, state: "ended", locked: false },
  ];
  for (const c of cases) {
    it(c.name, async () => {
      const base = c.scope === "admin" ? `${API}/admin/classes/k-1` : `${API}/classes/k-1`;
      const me = c.scope === "admin" ? { ...TEACHER, id: "a-1", role: "admin" } : TEACHER;
      server.use(
        http.get(`${API}/auth/me`, () => HttpResponse.json(me)),
        http.get(c.scope === "admin" ? base : `${base}/card`, () => HttpResponse.json({ ...klass, state: c.state })),
        http.get(`${base}/students`, () => HttpResponse.json([student])),
        http.get(`${base}/tasks`, () => HttpResponse.json([task])),
        http.get(`${base}/materials`, () => HttpResponse.json([])),
      );
      const Wrapper = withQueryClient();
      render(<Wrapper><ClassDetailScreen classId="k-1" scope={c.scope} /></Wrapper>);
      expect(await screen.findByText("Budi Santoso")).toBeInTheDocument();
      // A suspended student is marked on every scope (D-038 B).
      expect(screen.getByText("Suspended")).toBeInTheDocument();

      const controls = [
        screen.getByRole("button", { name: "Delete class" }),
        screen.getByRole("button", { name: "Remove Budi Santoso from class" }),
      ];
      const user = userEvent.setup();
      await user.click(screen.getByRole("tab", { name: /Tasks/ }));
      await screen.findByText("Inclined planes");
      controls.push(
        screen.getByRole("button", { name: "New task" }),
        screen.getByRole("button", { name: "Edit Inclined planes" }),
        screen.getByRole("button", { name: "Delete Inclined planes" }),
      );
      await user.click(screen.getByRole("tab", { name: /Materials/ }));
      controls.push(await screen.findByRole("button", { name: "Upload materials" }));
      for (const el of controls) {
        if (c.locked) expect(el).toBeDisabled();
        else expect(el).toBeEnabled();
      }
      if (c.locked) expect(screen.getByText(NOTE)).toBeInTheDocument();
      else expect(screen.queryByText(NOTE)).toBeNull();
      // Chats and Edit class (to extend the end date) stay open.
      expect(screen.getByRole("tab", { name: /Chats/ })).toBeEnabled();
      expect(screen.getByRole("button", { name: "Edit class" })).toBeEnabled();
    });
  }

  it("lets the teacher only extend the end date", async () => {
    let sent: unknown = null;
    server.use(
      http.get(`${API}/auth/me`, () => HttpResponse.json(TEACHER)),
      http.get(`${API}/classes/k-1/card`, () => HttpResponse.json({ ...klass, state: "ended" })),
      http.get(`${API}/classes/k-1/students`, () => HttpResponse.json([])),
      http.get(`${API}/classes/k-1/tasks`, () => HttpResponse.json([])),
      http.get(`${API}/classes/k-1/materials`, () => HttpResponse.json([])),
      http.put(`${API}/classes/k-1`, async ({ request }) => { sent = await request.json(); return HttpResponse.json({ ...klass, end_date: "2027-01-31" }); }),
      http.patch(`${API}/classes/k-1`, async ({ request }) => { sent = await request.json(); return HttpResponse.json({ ...klass, end_date: "2027-01-31" }); }),
    );
    const Wrapper = withQueryClient();
    render(<Wrapper><ClassDetailScreen classId="k-1" scope="teacher" /></Wrapper>);
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Edit class" }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("You can only extend its end date.");
    expect(within(dialog).getByLabelText("Class name")).toBeDisabled();
    expect(within(dialog).getByLabelText("Description")).toBeDisabled();
    expect(within(dialog).getByLabelText("Start date")).toBeDisabled();
    const end = within(dialog).getByLabelText("End date");
    expect(end).toBeEnabled();
    // The same end date is not an extension.
    await user.click(within(dialog).getByRole("button", { name: "Save changes" }));
    expect(dialog).toHaveTextContent("Choose an end date after the current one.");
    expect(sent).toBeNull();
    await user.clear(end);
    await user.type(end, "2027-01-31");
    await user.click(within(dialog).getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(sent).toMatchObject({ name: "Physics 7A", start_date: "2026-07-13", end_date: "2027-01-31" }));
  });
});
