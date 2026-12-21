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
// See AdminUsersScreen.test.tsx: the sidebar is stubbed, not what this is about.
mock.module("@/components/layout/Sidebar", () => ({
  Sidebar: () => null,
}));
// CKEditor needs a real browser; TaskEditor.test.tsx covers the form itself.
mock.module("@/components/tasks/InstructionsEditor", () => ({
  default: ({ initialHtml, onChange, label }: { initialHtml: string; onChange: (h: string) => void; label: string }) => (
    <textarea aria-label={label} defaultValue={initialHtml} onChange={(e) => onChange(e.target.value)} />
  ),
}));

const { AdminClassesScreen } = await import("@/components/admin/AdminClassesScreen");
const { AdminClassDetailScreen } = await import("@/components/admin/AdminClassDetailScreen");

const API = "http://localhost:8000/api/v1";
const TEST_ADMIN = { ...TEST_STUDENT, id: "admin-1", full_name: "Ada Admin", role: "admin" };
const TEACHER = { ...TEST_STUDENT, id: "t-1", full_name: "Ratna Dewi", role: "teacher", status: "active", class_count: 1, class_names: [], last_active: null };

function klass(over: Record<string, unknown> = {}) {
  return {
    id: "k-1", code: "CLS-0001", name: "Physics 7A", description: null, state: "active",
    start_date: "2026-07-13", end_date: "2026-12-20", owner: { id: "t-1", full_name: "Ratna Dewi" },
    task_count: 3, student_count: 1, material_count: 0, created_at: null, ...over,
  };
}

function asAdmin(...handlers: Parameters<typeof server.use>) {
  server.use(http.get(`${API}/auth/me`, () => HttpResponse.json(TEST_ADMIN)), ...handlers);
}

function renderWith(node: React.ReactNode) {
  const Wrapper = withQueryClient();
  return render(<Wrapper>{node}</Wrapper>);
}

describe("AdminClassesScreen", () => {
  it("shows each class's teacher, dates and counts, and filters by state", async () => {
    const user = userEvent.setup();
    asAdmin(http.get(`${API}/admin/classes`, () => HttpResponse.json([
      klass(),
      klass({ id: "k-2", code: "CLS-0002", name: "Physics 7B", state: "upcoming", start_date: "2027-01-05" }),
      klass({ id: "k-3", code: "CLS-0003", name: "Physics 6A", state: "ended" }),
    ])));
    renderWith(<AdminClassesScreen />);
    const card = await screen.findByRole("article", { name: "Physics 7A" });
    expect(within(card).getByText("Ratna Dewi")).toBeInTheDocument();
    expect(within(card).getByText("13 Jul 2026")).toBeInTheDocument();
    expect(within(card).getByText("20 Dec 2026")).toBeInTheDocument();
    expect(within(card).getByText("Active")).toBeInTheDocument();
    expect(within(card).getByText("ID CLS-0001")).toBeInTheDocument();
    expect(screen.queryByText("Course")).toBeNull();
    // PRD A-12: a copy icon on every card (WP-2, D-018).
    expect(within(card).getByRole("button", { name: "Copy Physics 7A" })).toBeInTheDocument();
    expect(screen.getByText("Showing 1–3 of 3 classes")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Upcoming/ }));
    expect(screen.getAllByRole("article").map((a) => a.getAttribute("aria-label"))).toEqual(["Physics 7B"]);
    await user.click(screen.getByRole("button", { name: /Ended/ }));
    expect(screen.getAllByRole("article").map((a) => a.getAttribute("aria-label"))).toEqual(["Physics 6A"]);
  });

  // PRD A-12, AS-5: the copy icon opens the class form prefilled with
  // "Copy of <name>" and the source's description, with a teacher picker,
  // and saves through the copy route.
  it("copies a class for a chosen teacher from the prefilled form", async () => {
    const user = userEvent.setup();
    let sent: unknown = null;
    asAdmin(
      http.get(`${API}/admin/classes`, () => HttpResponse.json([klass({ description: "Mechanics", material_count: 2 })])),
      http.get(`${API}/admin/users`, () => HttpResponse.json([TEACHER])),
      http.post(`${API}/classes/k-1/copy`, async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json(klass({ id: "k-9", name: "Copy of Physics 7A" }), { status: 201 });
      }),
    );
    renderWith(<AdminClassesScreen />);
    await user.click(await screen.findByRole("button", { name: "Copy Physics 7A" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByRole("heading", { name: "Copy class" })).toBeInTheDocument();
    expect(within(dialog).getByText(/Copying Physics 7A by Ratna Dewi/)).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Class name")).toHaveValue("Copy of Physics 7A");
    expect(within(dialog).getByLabelText("Description")).toHaveValue("Mechanics");
    expect(within(dialog).getByText(/3 tasks with their tutor agents and 2 files.*ICAP results are not copied/)).toBeInTheDocument();

    await user.click(within(dialog).getByRole("button", { name: "Copy class" }));
    expect(within(dialog).getByText("Choose an active teacher.")).toBeInTheDocument();
    expect(sent).toBeNull();

    await user.selectOptions(within(dialog).getByLabelText("Teacher"), "t-1");
    await user.type(within(dialog).getByLabelText("Start date"), "2027-01-11");
    await user.type(within(dialog).getByLabelText("End date"), "2027-06-25");
    await user.click(within(dialog).getByRole("button", { name: "Copy class" }));
    await waitFor(() => expect(sent).toEqual({
      name: "Copy of Physics 7A", description: "Mechanics", start_date: "2027-01-11", end_date: "2027-06-25", owner_id: "t-1",
    }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("shows the 8-character invitation code and makes a new one on request", async () => {
    const user = userEvent.setup();
    const asked: boolean[] = [];
    asAdmin(
      http.get(`${API}/admin/classes`, () => HttpResponse.json([klass()])),
      http.post(`${API}/admin/classes/k-1/invite-code`, async ({ request }) => {
        const { renew } = (await request.json()) as { renew: boolean };
        asked.push(renew);
        const expires = new Date(Date.now() + 10 * 60_000).toISOString();
        return HttpResponse.json({ code: renew ? "XYZW7892" : "ABCD2345", expires_at: expires });
      }),
    );
    renderWith(<AdminClassesScreen />);
    await user.click(await screen.findByRole("button", { name: "Get Invitation Code" }));
    expect(await screen.findByText("ABCD2345")).toBeInTheDocument();
    expect(screen.getByText("Valid for 10 more minutes")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "New code" }));
    expect(await screen.findByText("XYZW7892")).toBeInTheDocument();
    expect(asked).toEqual([false, true]);
  });

  it("checks the class form's name, teacher and dates before sending", async () => {
    const user = userEvent.setup();
    let sent: unknown = null;
    asAdmin(
      http.get(`${API}/admin/classes`, () => HttpResponse.json([])),
      http.get(`${API}/admin/users`, () => HttpResponse.json([TEACHER])),
      http.post(`${API}/admin/classes`, async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json(klass(), { status: 201 });
      }),
    );
    renderWith(<AdminClassesScreen />);
    await user.click((await screen.findAllByRole("button", { name: "New class" }))[0]);
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Class name"), "7C");
    await user.type(within(dialog).getByLabelText("Start date"), "2026-09-01");
    await user.type(within(dialog).getByLabelText("End date"), "2026-08-01");
    await user.click(within(dialog).getByRole("button", { name: "Create class" }));
    expect(within(dialog).getByText("Name must be 3 to 80 characters.")).toBeInTheDocument();
    expect(within(dialog).getByText("Choose an active teacher.")).toBeInTheDocument();
    expect(within(dialog).getByText("End date must be on or after the start date.")).toBeInTheDocument();
    expect(sent).toBeNull();

    await user.type(within(dialog).getByLabelText("Class name"), " Physics");
    await user.selectOptions(within(dialog).getByLabelText("Teacher"), await within(dialog).findByRole("option", { name: "Ratna Dewi" }));
    await user.clear(within(dialog).getByLabelText("End date"));
    await user.type(within(dialog).getByLabelText("End date"), "2026-12-20");
    await user.click(within(dialog).getByRole("button", { name: "Create class" }));
    await waitFor(() => expect(sent).toEqual({
      name: "7C Physics", description: null, owner_id: "t-1", start_date: "2026-09-01", end_date: "2026-12-20",
    }));
  });
});

describe("AdminClassDetailScreen", () => {
  const student = {
    student_id: "s-1", full_name: "Budi Santoso", email: "budi@example.com", id_number: "2024-0042", status: "active",
    enrolled_at: "2026-07-14T00:00:00Z", chats_count: 1, literacy_score: null, literacy_grading: false,
  };
  const task = {
    id: "t-1", class_id: "k-1", title: "Inclined planes", description: "<h2>Ramps</h2><p>Work through the <strong>ramp</strong> problems.</p>",
    due_date: "2026-12-21T16:59:00Z", agent_id: "a-1", agent_name: "Socratic coach", chats_count: 4, created_at: "2026-12-01T00:00:00Z",
    updated_at: "2026-12-02T00:00:00.123456Z",
  };
  const file = {
    id: "m-1", class_id: "k-1", file_name: "Forces.pdf", file_type: "pdf", size_bytes: 482_000,
    added_by: "t-1", added_by_name: "Ratna Dewi", created_at: "2026-07-14T03:00:00Z",
  };

  function setup(extra: Parameters<typeof server.use> = []) {
    asAdmin(
      http.get(`${API}/admin/classes/k-1`, () => HttpResponse.json(klass())),
      http.get(`${API}/admin/classes/k-1/students`, () => HttpResponse.json([student])),
      http.get(`${API}/admin/classes/k-1/tasks`, () => HttpResponse.json([task, { ...task, id: "t-2", title: "Free fall", due_date: null, chats_count: 0 }])),
      http.get(`${API}/admin/classes/k-1/materials`, () => HttpResponse.json([file])),
      ...extra,
    );
    return renderWith(<AdminClassDetailScreen classId="k-1" />);
  }

  it("shows the owner and dates, with Students, Tasks, Materials and Chats tabs (WP-6)", async () => {
    setup();
    expect(await screen.findByText("13 Jul 2026 to 20 Dec 2026")).toBeInTheDocument();
    expect(screen.getAllByText("Ratna Dewi").length).toBeGreaterThan(0);
    expect(screen.getByRole("tab", { name: /Students/ })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: /Tasks/ })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: /Materials/ })).toBeInTheDocument();
    // The Chats count is the tasks' chats_count summed (4 + 0).
    expect(await screen.findByRole("tab", { name: "Chats 4" })).toBeInTheDocument();
    expect(screen.queryByRole("tab", { name: /Course/ })).toBeNull();
  });

  it("lists students as PRD T-5 has them, and removes one after typing confirm", async () => {
    const user = userEvent.setup();
    let removed = false;
    setup([http.delete(`${API}/admin/classes/k-1/students/s-1`, () => { removed = true; return new HttpResponse(null, { status: 204 }); })]);
    const row = (await screen.findByText("Budi Santoso")).closest("tr")!;
    expect(screen.getAllByRole("columnheader").map((h) => h.textContent)).toEqual(["Student ID", "Student", "Literacy Score", "Actions"]);
    expect(within(row).getByText("2024-0042")).toBeInTheDocument();
    expect(within(row).getByText("Literacy test not taken")).toBeInTheDocument();
    await user.click(within(row).getByRole("button", { name: "Remove Budi Santoso from class" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/Their past chats and literacy results are kept/)).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText(/to confirm/), "confirm");
    await user.click(within(dialog).getByRole("button", { name: "Remove student" }));
    await waitFor(() => expect(removed).toBe(true));
  });

  it("lists tasks with their agent and due day, and says how many chats a delete takes (PRD TS-5)", async () => {
    const user = userEvent.setup();
    let deleted = "";
    setup([http.delete(`${API}/admin/tasks/:id`, ({ params }) => { deleted = String(params.id); return new HttpResponse(null, { status: 204 }); })]);
    await user.click(await screen.findByRole("tab", { name: /Tasks/ }));
    const row = (await screen.findByText("Inclined planes")).closest("tr")!;
    expect(within(row).getByText("Socratic coach")).toBeInTheDocument();
    expect(within(row).getByText(/^Mon 21 Dec/)).toBeInTheDocument();
    expect(within(screen.getByText("Free fall").closest("tr")!).getByText("No due date")).toBeInTheDocument();
    // The excerpt is the instructions' text, never their HTML.
    expect(within(row).getByText("Ramps Work through the ramp problems.")).toBeInTheDocument();
    // PRD T-9: each task shows its chat count.
    expect(within(row).getByRole("button", { name: "Show chats for Inclined planes" })).toHaveTextContent("Chats (4)");

    await user.click(within(row).getByRole("button", { name: "Delete Inclined planes" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/4 student chats about it will be deleted/)).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText(/to confirm/), "confirm");
    await user.click(within(dialog).getByRole("button", { name: "Delete task" }));
    await waitFor(() => expect(deleted).toBe("t-1"));
  });

  it("creates a task and edits one in the task editor (D-009)", async () => {
    const user = userEvent.setup();
    const sent: { method: string; url: string; body: Record<string, unknown> }[] = [];
    const record = async ({ request }: { request: Request }) => {
      sent.push({ method: request.method, url: new URL(request.url).pathname, body: (await request.json()) as Record<string, unknown> });
      return HttpResponse.json(task);
    };
    setup([
      http.get(`${API}/agents`, () => HttpResponse.json([{ id: "a-1", name: "Socratic coach", description: null, is_default: true }])),
      http.post(`${API}/admin/classes/k-1/tasks`, record),
      http.put(`${API}/admin/tasks/:id`, record),
    ]);
    await user.click(await screen.findByRole("tab", { name: /Tasks/ }));
    await user.click(await screen.findByRole("button", { name: "New task" }));
    let dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("New task")).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText("Title"), "Pulleys");
    await user.type(await within(dialog).findByLabelText("Instructions for students"), "<p>Lift it.</p>");
    await waitFor(() => expect(within(dialog).getByRole("radio", { name: /Socratic coach/ })).toHaveAttribute("aria-checked", "true"));
    await user.click(within(dialog).getByRole("button", { name: "Create task" }));
    await waitFor(() => expect(sent).toHaveLength(1));
    expect(sent[0]).toEqual({ method: "POST", url: "/api/v1/admin/classes/k-1/tasks",
      body: { title: "Pulleys", description: "<p>Lift it.</p>", due_date: null, agent_id: "a-1" } });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    await user.click(within((await screen.findByText("Inclined planes")).closest("tr")!).getByRole("button", { name: "Edit Inclined planes" }));
    dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Edit task")).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Title")).toHaveValue("Inclined planes");
    expect(within(dialog).getByLabelText("Due date (optional)")).toHaveValue("2026-12-21");
    await user.type(within(dialog).getByLabelText("Title"), " (part 1)");
    await user.click(within(dialog).getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(sent).toHaveLength(2));
    expect(sent[1].method).toBe("PUT");
    expect(sent[1].url).toBe("/api/v1/admin/tasks/t-1");
    expect(sent[1].body).toMatchObject({ title: "Inclined planes (part 1)", description: task.description, due_date: "2026-12-21T16:59:00.000Z",
      expected_updated_at: task.updated_at });
  });

  // PRD p.35 edit conflict (WP-13): the later save is told, keeps its text,
  // and Reload brings the other person's version.
  it("warns when the task changed since it was opened, and Reload loads the new version", async () => {
    const user = userEvent.setup();
    let version = task;
    setup([
      http.get(`${API}/agents`, () => HttpResponse.json([{ id: "a-1", name: "Socratic coach", description: null, is_default: true }])),
      http.put(`${API}/admin/tasks/:id`, () =>
        HttpResponse.json({ detail: "This task was changed by someone else." }, { status: 409 })),
    ]);
    // A later server.use wins over setup's own task list.
    server.use(http.get(`${API}/admin/classes/k-1/tasks`, () => HttpResponse.json([version])));
    await user.click(await screen.findByRole("tab", { name: /Tasks/ }));
    await user.click(within((await screen.findByText("Inclined planes")).closest("tr")!).getByRole("button", { name: "Edit Inclined planes" }));
    let dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Title"), " (mine)");
    // Someone else saves first.
    version = { ...task, title: "Inclined planes (theirs)", updated_at: "2026-12-03T00:00:00Z" };
    await user.click(within(dialog).getByRole("button", { name: "Save changes" }));

    expect(await within(dialog).findByText(/This task was changed by someone else\./)).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Title")).toHaveValue("Inclined planes (mine)");

    await user.click(within(dialog).getByRole("button", { name: "Reload" }));
    dialog = await screen.findByRole("dialog");
    await waitFor(() => expect(within(dialog).getByLabelText("Title")).toHaveValue("Inclined planes (theirs)"));
    expect(within(dialog).queryByText(/changed by someone else/)).toBeNull();
  });

  it("lists files and uploads only the PRD's types, without mentioning the tutor", async () => {
    // A dropped file skips the input's accept filter, so the screen checks types itself.
    const user = userEvent.setup({ applyAccept: false });
    const uploaded: string[] = [];
    setup([http.post(`${API}/admin/classes/k-1/materials`, async ({ request }) => {
      const f = (await request.formData()).get("file") as File;
      uploaded.push(f.name);
      return HttpResponse.json({ ...file, id: "m-2", file_name: f.name }, { status: 201 });
    })]);
    await user.click(await screen.findByRole("tab", { name: /Materials/ }));
    const row = (await screen.findByText("Forces.pdf")).closest("tr")!;
    expect(within(row).getByText("471 KB")).toBeInTheDocument();
    expect(within(row).getByText("Ratna Dewi")).toBeInTheDocument();
    expect(screen.getByText(/Excel \(\.xlsx\)/)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Upload materials" }));
    const dialog = await screen.findByRole("dialog");
    await user.upload(within(dialog).getByLabelText("Choose files to upload"), [
      new File(["a"], "grades.xlsx"), new File(["b"], "old.doc"),
    ]);
    expect(within(dialog).getByText("Ready")).toBeInTheDocument();
    expect(within(dialog).getByText("Skipped")).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Add file" }));
    await waitFor(() => expect(uploaded).toEqual(["grades.xlsx"]));
  });

  it("deletes a file after typing confirm, telling only that students lose it (PRD T-11)", async () => {
    const user = userEvent.setup();
    let deleted = false;
    setup([http.delete(`${API}/admin/materials/m-1`, () => { deleted = true; return new HttpResponse(null, { status: 204 }); })]);
    await user.click(await screen.findByRole("tab", { name: /Materials/ }));
    await user.click(await screen.findByRole("button", { name: "Delete Forces.pdf" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/will no longer be available to students/)).toBeInTheDocument();
    expect(within(dialog).queryByText(/tutor/i)).toBeNull();
    await user.type(within(dialog).getByLabelText(/to confirm/), "confirm");
    await user.click(within(dialog).getByRole("button", { name: "Delete file" }));
    await waitFor(() => expect(deleted).toBe(true));
  });
});
