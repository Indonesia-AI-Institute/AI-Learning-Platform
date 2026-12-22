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

const { TeacherClassesScreen } = await import("@/components/classes/TeacherClassesScreen");

const API = "http://localhost:8000/api/v1";
const ME = { ...TEST_STUDENT, id: "t-1", full_name: "Hendra Wijaya", role: "teacher" };

function klass(over: Record<string, unknown> = {}) {
  return {
    id: "k-1", code: "CLS-0001", name: "Physics 11-A", description: "Grade 11 physics.", state: "active",
    start_date: "2026-07-13", end_date: "2026-12-18", owner: { id: "t-1", full_name: "Hendra Wijaya" },
    task_count: 3, student_count: 32, material_count: 2, created_at: null, mine: true, ...over,
  };
}

const OTHER = klass({
  id: "k-2", code: "CLS-0007", name: "Math 10-A", owner: { id: "t-2", full_name: "Siti Rahma" },
  task_count: 1, material_count: 0, mine: false,
});

function asTeacher(...handlers: Parameters<typeof server.use>) {
  server.use(
    http.get(`${API}/auth/me`, () => HttpResponse.json(ME)),
    http.get(`${API}/classes/school`, () => HttpResponse.json([klass(), OTHER])),
    ...handlers,
  );
}

function renderScreen() {
  const Wrapper = withQueryClient();
  return render(<Wrapper><TeacherClassesScreen /></Wrapper>);
}

describe("TeacherClassesScreen", () => {
  it("shows the PRD empty text with New class when there are no classes (PRD p.34)", async () => {
    asTeacher();
    server.use(http.get(`${API}/classes/school`, () => HttpResponse.json([])));
    renderScreen();
    // The header has New class too; this one sits in the empty state.
    expect(await screen.findByText("You have no classes yet.")).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "New class" })).toHaveLength(2);
  });

  // PRD T-1..T-3 and "Other teachers' classes": every school class; actions
  // only on the teacher's own; Copy on all.
  it("shows every school class, with actions only on the teacher's own", async () => {
    asTeacher();
    renderScreen();
    const cases = [
      { name: "Physics 11-A", owner: "Hendra Wijaya", manageable: true },
      { name: "Math 10-A", owner: "Siti Rahma", manageable: false },
    ];
    for (const c of cases) {
      const card = await screen.findByRole("article", { name: c.name });
      expect(within(card).getByText(c.owner)).toBeInTheDocument();
      expect(within(card).getByRole("button", { name: `Copy ${c.name}` })).toBeInTheDocument();
      for (const action of [`Edit ${c.name}`, `Delete ${c.name}`, "Get Invitation Code"]) {
        expect(within(card).queryByRole("button", { name: action }) !== null).toBe(c.manageable);
      }
      expect(within(card).queryByRole("link", { name: "Manage class" }) !== null).toBe(c.manageable);
    }
    const own = screen.getByRole("article", { name: "Physics 11-A" });
    expect(within(own).getByRole("link", { name: "Manage class" })).toHaveAttribute("href", "/classes/k-1");
    expect(screen.getByText(/Copy any class to start your own/)).toBeInTheDocument();
  });

  // PRD TS-2 (D-017): "Copying <class> by <owner>", "Copy of <name>", new
  // dates, the note; the request has no description and no owner.
  it("copies a colleague's class with a new name and dates", async () => {
    const user = userEvent.setup();
    let sent: unknown = null;
    asTeacher(http.post(`${API}/classes/k-2/copy`, async ({ request }) => {
      sent = await request.json();
      return HttpResponse.json(klass({ id: "k-9", name: "Copy of Math 10-A" }), { status: 201 });
    }));
    renderScreen();
    await user.click(await screen.findByRole("button", { name: "Copy Math 10-A" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Math 10-A")).toBeInTheDocument();
    expect(within(dialog).getByText("by Siti Rahma")).toBeInTheDocument();
    expect(within(dialog).getByLabelText("New class name")).toHaveValue("Copy of Math 10-A");
    expect(within(dialog).getByText(/1 task with their tutor agents and 0 files/)).toBeInTheDocument();
    expect(within(dialog).queryByLabelText("Teacher")).toBeNull();

    await user.type(within(dialog).getByLabelText("Start date"), "2027-01-11");
    await user.type(within(dialog).getByLabelText("End date"), "2027-06-25");
    await user.click(within(dialog).getByRole("button", { name: "Copy class" }));
    await waitFor(() => expect(sent).toEqual({ name: "Copy of Math 10-A", start_date: "2027-01-11", end_date: "2027-06-25" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("checks the copy form before sending and shows the API's refusal", async () => {
    const cases: {
      name: string; fill: { name?: string; starts?: string; ends?: string };
      reply?: { status: number; detail: string }; shows: string; sends: boolean;
    }[] = [
      { name: "no dates", fill: {}, shows: "Choose the start date.", sends: false },
      { name: "end before start", fill: { starts: "2027-02-01", ends: "2027-01-01" },
        shows: "End date must be on or after the start date.", sends: false },
      { name: "short name", fill: { name: "ab", starts: "2027-01-11", ends: "2027-06-25" },
        shows: "Name must be 3 to 80 characters.", sends: false },
      { name: "name already used", fill: { starts: "2027-01-11", ends: "2027-06-25" },
        reply: { status: 409, detail: "You already have a class with this name." },
        shows: "You already have a class with this name.", sends: true },
      { name: "storage down", fill: { starts: "2027-01-11", ends: "2027-06-25" },
        reply: { status: 503, detail: "The class could not be copied. Try again." },
        shows: "The class could not be copied. Try again.", sends: true },
    ];
    for (const c of cases) {
      const user = userEvent.setup();
      let calls = 0;
      asTeacher(http.post(`${API}/classes/k-2/copy`, () => {
        calls++;
        return HttpResponse.json({ detail: c.reply?.detail }, { status: c.reply?.status ?? 500 });
      }));
      const { unmount } = renderScreen();
      await user.click(await screen.findByRole("button", { name: "Copy Math 10-A" }));
      const dialog = await screen.findByRole("dialog");
      if (c.fill.name !== undefined) {
        await user.clear(within(dialog).getByLabelText("New class name"));
        await user.type(within(dialog).getByLabelText("New class name"), c.fill.name);
      }
      if (c.fill.starts) await user.type(within(dialog).getByLabelText("Start date"), c.fill.starts);
      if (c.fill.ends) await user.type(within(dialog).getByLabelText("End date"), c.fill.ends);
      await user.click(within(dialog).getByRole("button", { name: "Copy class" }));
      expect(await within(dialog).findByText(c.shows)).toBeInTheDocument();
      expect(calls > 0).toBe(c.sends);
      unmount();
    }
  });

  // PRD T-4, TS-1: New class has no teacher picker; the teacher owns it.
  it("creates a class without a teacher picker", async () => {
    const user = userEvent.setup();
    let sent: unknown = null;
    asTeacher(http.post(`${API}/classes/`, async ({ request }) => {
      sent = await request.json();
      return HttpResponse.json({ id: "k-3" }, { status: 201 });
    }));
    renderScreen();
    await user.click((await screen.findAllByRole("button", { name: "New class" }))[0]);
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).queryByLabelText("Teacher")).toBeNull();
    await user.type(within(dialog).getByLabelText("Class name"), "Physics 11-C");
    await user.type(within(dialog).getByLabelText("Start date"), "2027-01-11");
    await user.type(within(dialog).getByLabelText("End date"), "2027-06-25");
    await user.click(within(dialog).getByRole("button", { name: "Create class" }));
    await waitFor(() => expect(sent).toEqual({
      name: "Physics 11-C", description: null, start_date: "2027-01-11", end_date: "2027-06-25",
    }));
  });

  // PRD T-2, TS-3 (D-018 Q-4): the invitation code of the teacher's own class.
  it("gets the invitation code from the teacher's own route", async () => {
    const user = userEvent.setup();
    const asked: boolean[] = [];
    asTeacher(http.post(`${API}/classes/k-1/invite-code`, async ({ request }) => {
      asked.push(((await request.json()) as { renew: boolean }).renew);
      return HttpResponse.json({ code: "ABCD2345", expires_at: new Date(Date.now() + 10 * 60_000).toISOString() });
    }));
    renderScreen();
    await user.click(await screen.findByRole("button", { name: "Get Invitation Code" }));
    expect(await screen.findByText("ABCD2345")).toBeInTheDocument();
    expect(asked).toEqual([false]);
  });

  it("deletes the teacher's own class through the teacher route", async () => {
    const user = userEvent.setup();
    let deleted = false;
    asTeacher(http.delete(`${API}/classes/k-1`, () => {
      deleted = true;
      return HttpResponse.json({ detail: "deleted" });
    }));
    renderScreen();
    await user.click(await screen.findByRole("button", { name: "Delete Physics 11-A" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByRole("textbox"), "CLS-0001");
    await user.click(within(dialog).getByRole("button", { name: "Delete class" }));
    await waitFor(() => expect(deleted).toBe(true));
  });
});
