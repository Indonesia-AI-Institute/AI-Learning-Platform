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

// The screen renders DashboardLayout, whose Sidebar calls usePathname.
// Bun's module mocks are global to the whole run and the namespace is
// created once, so a `usePathname` added here would not exist for the
// other five files that mock "next/navigation" with useRouter alone —
// Sidebar's named import then fails depending on file order. The sidebar
// is not what these tests are about, so it is stubbed out instead.
mock.module("@/components/layout/Sidebar", () => ({
  Sidebar: () => null,
}));

const { AdminUsersScreen } = await import("@/components/admin/AdminUsersScreen");
const { whenLabel } = await import("@/lib/adminUsers");

const API = "http://localhost:8000/api/v1";
const USERS_URL = `${API}/admin/users`;

const TEST_ADMIN = {
  ...TEST_STUDENT,
  id: "admin-1",
  full_name: "Ada Admin",
  email: "admin@example.com",
  role: "admin",
};

const SUMMARY = {
  pending: 0, active: 0, rejected: 0, suspended: 0,
  teachers: 0, students: 0, admins: 0, classes: 0,
};

// One row of GET /admin/users: a user plus the admin-only columns.
function makeRow(overrides: Record<string, unknown>) {
  return {
    ...TEST_STUDENT,
    id: "user-1",
    id_number: "2024-0001",
    class_count: 0,
    class_names: [],
    last_active: null,
    ...overrides,
  };
}

// The screen is admin-gated by useRequireAdmin, which reads /auth/me.
function renderScreen(rows: Record<string, unknown>[], initialStatus: string | null = "all") {
  server.use(
    http.get(`${API}/auth/me`, () => HttpResponse.json(TEST_ADMIN)),
    http.get(`${API}/admin/users/summary`, () => HttpResponse.json(SUMMARY)),
    http.get(USERS_URL, () => HttpResponse.json(rows))
  );
  const Wrapper = withQueryClient();
  return render(
    <Wrapper>
      <AdminUsersScreen initialStatus={initialStatus} />
    </Wrapper>
  );
}

describe("AdminUsersScreen classes and activity columns", () => {
  it("renders a teacher's class count, singular and plural", async () => {
    renderScreen([
      makeRow({ id: "t-1", full_name: "One Class", role: "teacher", class_count: 1 }),
      makeRow({ id: "t-4", full_name: "Four Classes", role: "teacher", class_count: 4 }),
    ]);

    expect(await screen.findByText("1 class")).toBeInTheDocument();
    expect(screen.getByText("4 classes")).toBeInTheDocument();
  });

  it("renders a student's class names, truncated past the first two", async () => {
    renderScreen([
      makeRow({
        id: "s-6",
        full_name: "Many Classes",
        role: "student",
        class_names: ["VII-A", "VII-B", "VII-C", "VII-D", "VII-E", "VII-F"],
      }),
      makeRow({ id: "s-2", full_name: "Two Classes", role: "student", class_names: ["VIII-A", "VIII-B"] }),
    ]);

    expect(await screen.findByText("VII-A, VII-B +4")).toBeInTheDocument();
    // Exactly two fit, so nothing is dropped and there is no remainder.
    expect(screen.getByText("VIII-A, VIII-B")).toBeInTheDocument();
  });

  it("renders 'All classes' for an admin, whose reach comes from the role", async () => {
    renderScreen([makeRow({ id: "a-2", full_name: "Other Admin", role: "admin" })]);

    expect(await screen.findByText("All classes")).toBeInTheDocument();
  });

  it("says there is no chat activity when last_active is null", async () => {
    renderScreen([
      makeRow({ id: "t-1", full_name: "Quiet Teacher", role: "teacher", class_count: 2, last_active: null }),
    ]);

    expect(await screen.findByText(/no chat activity/i)).toBeInTheDocument();
    // Not a bare dash, and never "Never" — nothing was measured.
    expect(screen.queryByText("—")).toBeNull();
    expect(screen.queryByText(/never/i)).toBeNull();
  });

  it("renders a real last_active as a formatted date", async () => {
    const lastActive = "2026-02-17T09:30:00Z";
    renderScreen([
      makeRow({ id: "s-1", full_name: "Busy Student", role: "student", last_active: lastActive }),
    ]);

    expect(await screen.findByText(whenLabel(lastActive))).toBeInTheDocument();
  });

  it("links each row to its user detail page", async () => {
    renderScreen([makeRow({ id: "user-42", full_name: "Linked User", role: "student" })]);

    const link = await screen.findByRole("link", { name: /manage/i });
    expect(link).toHaveAttribute("href", "/admin/users/user-42");
  });
});

// The row's status actions live in a per-row menu rather than as buttons, so
// the Actions column stays one narrow width whatever the account's status:
// two stacked buttons per row pushed it out of the table's visible area at
// 1280px (measured in a real browser; happy-dom has no layout to catch it).
describe("AdminUsersScreen row actions menu", () => {
  async function openMenu(name: string) {
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: `Actions for ${name}` }));
    return { user, menu: await screen.findByRole("menu") };
  }

  // Pending accounts are on their own tab (AS-2), with Approve and Reject
  // buttons; D-038 B: "Suspend account".
  const cases: [string, string[]][] = [
    ["active", ["Suspend account", "Reset password"]],
    ["suspended", ["Reactivate account", "Reset password"]],
    ["rejected", ["Approve"]],
  ];

  for (const [status, expected] of cases) {
    it(`offers ${expected.join(" and ")} for a ${status} account`, async () => {
      renderScreen([makeRow({ full_name: "Row User", status })]);
      const { menu } = await openMenu("Row User");
      const items = within(menu).getAllByRole("menuitem").map((el) => el.textContent?.trim());
      expect(items).toEqual(expected);
    });
  }

  it("keeps the status actions out of the row itself", async () => {
    renderScreen([makeRow({ full_name: "Row User", status: "active" })]);
    await screen.findByRole("button", { name: "Actions for Row User" });
    expect(screen.queryByRole("button", { name: /suspend account/i })).toBeNull();
    expect(screen.queryByRole("button", { name: /reset password/i })).toBeNull();
  });

  it("approves a rejected account through the role dialog (AS-2)", async () => {
    let body: unknown = "none";
    server.use(
      http.post(`${USERS_URL}/user-7/approve`, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(makeRow({ id: "user-7", status: "active" }));
      })
    );
    renderScreen([makeRow({ id: "user-7", full_name: "Rejected Rex", status: "rejected" })]);
    const { user, menu } = await openMenu("Rejected Rex");
    await user.click(within(menu).getByRole("menuitem", { name: "Approve" }));
    const dialog = await screen.findByRole("dialog");
    expect(body).toBe("none");
    await user.click(within(dialog).getByRole("button", { name: "Approve as student" }));
    await waitFor(() => expect(body).toEqual({ role: "student" }));
  });

  it("asks before suspending, then suspends (AS-3, D-038)", async () => {
    let calls = 0;
    server.use(
      http.post(`${USERS_URL}/user-8/suspend`, () => {
        calls += 1;
        return HttpResponse.json(makeRow({ id: "user-8", status: "suspended" }));
      })
    );
    renderScreen([makeRow({ id: "user-8", full_name: "Active Ann", status: "active" })]);
    const { user, menu } = await openMenu("Active Ann");
    await user.click(within(menu).getByRole("menuitem", { name: "Suspend account" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent("Suspend Active Ann?");
    expect(dialog).toHaveTextContent(/signed out/i);
    expect(dialog).toHaveTextContent(/data is kept/i);
    expect(calls).toBe(0);
    await user.click(within(dialog).getByRole("button", { name: "Suspend account" }));
    await waitFor(() => expect(calls).toBe(1));
  });

  it("asks before reactivating, then reactivates (A-3, WP-17)", async () => {
    let calls = 0;
    server.use(
      http.post(`${USERS_URL}/user-9/reactivate`, () => {
        calls += 1;
        return HttpResponse.json(makeRow({ id: "user-9", status: "active" }));
      })
    );
    renderScreen([makeRow({ id: "user-9", full_name: "Paused Pia", status: "suspended" })]);
    const { user, menu } = await openMenu("Paused Pia");
    await user.click(within(menu).getByRole("menuitem", { name: "Reactivate account" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent("Reactivate Paused Pia?");
    expect(calls).toBe(0);
    await user.click(within(dialog).getByRole("button", { name: "Reactivate account" }));
    await waitFor(() => expect(calls).toBe(1));
  });

  // PRD AS-3 (R-3): "the modal lists them" and the suspend cannot go ahead.
  const teacherCases = [
    { name: "a teacher who owns classes: listed, confirm disabled", owned: ["Physics 11-A", "Biology 10-B"], enabled: false },
    { name: "a teacher with no classes: confirm enabled", owned: [], enabled: true },
  ];
  for (const c of teacherCases) {
    it(`suspending ${c.name}`, async () => {
      const klass = (name: string, ownerId: string) => ({ id: name, name, owner: { id: ownerId, full_name: "x" } });
      server.use(http.get(`${API}/admin/classes`, () =>
        HttpResponse.json([...c.owned.map((n) => klass(n, "t-7")), klass("Someone else's", "t-other")])));
      renderScreen([makeRow({ id: "t-7", full_name: "Teacher Tia", role: "teacher", status: "active", class_count: c.owned.length })]);
      const { user, menu } = await openMenu("Teacher Tia");
      await user.click(within(menu).getByRole("menuitem", { name: "Suspend account" }));
      const dialog = await screen.findByRole("alertdialog");
      const confirm = within(dialog).getByRole("button", { name: "Suspend account" });
      if (c.enabled) {
        await waitFor(() => expect(confirm).toBeEnabled());
        expect(within(dialog).queryByRole("list", { name: "Classes owned" })).toBeNull();
      } else {
        const list = await within(dialog).findByRole("list", { name: "Classes owned" });
        expect(within(list).getAllByRole("listitem").map((li) => li.textContent)).toEqual(c.owned);
        expect(dialog).toHaveTextContent(/Reassign them/);
        expect(confirm).toBeDisabled();
      }
    });
  }

  it("offers no actions on the admin's own row", async () => {
    renderScreen([makeRow({ id: TEST_ADMIN.id, full_name: TEST_ADMIN.full_name, role: "admin", status: "active" })]);
    expect(await screen.findByText("You")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: `Actions for ${TEST_ADMIN.full_name}` })).toBeNull();
    expect(screen.getByRole("link", { name: /manage/i })).toBeInTheDocument();
  });
});

// D-021 points 2–4: two tabs, role chips, the status filter, Suspended (D-038)
// and the must-change tag, the pending cards with the personal-email hint.
describe("AdminUsersScreen tabs and filters", () => {
  it("shows the PRD empty text with Reset when nothing matches (PRD p.34)", async () => {
    renderScreen(ROWS);
    server.use(http.get(USERS_URL, ({ request }) =>
      HttpResponse.json(new URL(request.url).searchParams.get("q") ? [] : ROWS)));
    const user = userEvent.setup();
    await screen.findByText("Active Teacher");
    await user.type(screen.getByRole("searchbox", { name: "Search users" }), "nobody");
    expect(await screen.findByText("No users match your filters.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Reset" }));
    expect(await screen.findByText("Active Teacher")).toBeInTheDocument();
    expect(screen.getByRole("searchbox", { name: "Search users" })).toHaveValue("");
  });

  const ROWS = [
    makeRow({ id: "a-1", full_name: "Active Teacher", role: "teacher", status: "active", must_change_password: true }),
    makeRow({ id: "s-1", full_name: "Gone Student", role: "student", status: "suspended" }),
    makeRow({ id: "p-1", full_name: "Waiting Wati", role: "teacher", status: "pending", email: "wati@gmail.com" }),
    makeRow({ id: "p-2", full_name: "Waiting Wira", role: "student", status: "pending", email: "wira@school.sch.id" }),
  ];

  it("counts decided accounts on All users and pending ones on the other tab", async () => {
    renderScreen(ROWS);
    expect(await screen.findByText("Active Teacher")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /all users/i })).toHaveTextContent("All users2");
    expect(screen.getByRole("button", { name: /waiting for approval/i })).toHaveTextContent("Waiting for approval2");
    expect(screen.queryByText("Waiting Wati")).toBeNull();
  });

  it("labels suspended Suspended and tags must change password", async () => {
    renderScreen(ROWS);
    expect(await screen.findByText("Suspended")).toBeInTheDocument();
    expect(screen.getByText("Must change password")).toBeInTheDocument();
    expect(screen.queryByText("Deactivated")).toBeNull();
  });

  const chipCases: { name: string; chip: RegExp; shows: string; hides: string }[] = [
    { name: "teachers", chip: /^Teachers 1$/, shows: "Active Teacher", hides: "Gone Student" },
    { name: "students", chip: /^Students 1$/, shows: "Gone Student", hides: "Active Teacher" },
  ];
  for (const c of chipCases) {
    it(`filters by the ${c.name} chip`, async () => {
      renderScreen(ROWS);
      const user = userEvent.setup();
      await screen.findByText("Active Teacher");
      const chip = within(screen.getByRole("group", { name: "Filter by role" })).getByRole("button", { name: c.chip });
      await user.click(chip);
      expect(chip).toHaveAttribute("aria-pressed", "true");
      expect(screen.getByText(c.shows)).toBeInTheDocument();
      expect(screen.queryByText(c.hides)).toBeNull();
    });
  }

  it("opens on Waiting for approval from ?status=pending, with cards and the hint", async () => {
    renderScreen(ROWS, "pending");
    const list = await screen.findByRole("list", { name: "Waiting for approval" });
    expect(within(list).getByText("Waiting Wati")).toBeInTheDocument();
    expect(within(list).getByText("Waiting Wira")).toBeInTheDocument();
    expect(within(list).getAllByText("Personal email, verify the ID")).toHaveLength(1);
    expect(within(list).getByRole("button", { name: "Approve Waiting Wati" })).toBeInTheDocument();
    expect(within(list).getByRole("button", { name: "Reject Waiting Wati" })).toBeInTheDocument();
  });

  it("approves a pending teacher as a student when the admin changes the role (R-7)", async () => {
    let body: unknown = null;
    server.use(
      http.post(`${USERS_URL}/p-1/approve`, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(makeRow({ id: "p-1", status: "active", role: "student" }));
      })
    );
    renderScreen(ROWS, "pending");
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Approve Waiting Wati" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByRole("button", { name: "Teacher" })).toHaveAttribute("aria-pressed", "true");
    await user.click(within(dialog).getByRole("button", { name: "Student" }));
    await user.click(within(dialog).getByRole("button", { name: "Approve as student" }));
    await waitFor(() => expect(body).toEqual({ role: "student" }));
  });

  it("keeps the dialog open with the API's reason when approval is refused", async () => {
    const message = "Cannot approve a user who is active.";
    server.use(
      http.post(`${USERS_URL}/p-2/approve`, () => HttpResponse.json({ detail: message }, { status: 409 }))
    );
    renderScreen(ROWS, "pending");
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Approve Waiting Wira" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Approve as student" }));
    expect(await within(dialog).findByText(message)).toBeInTheDocument();
  });

  it("says nothing is waiting when the pending tab is empty", async () => {
    renderScreen([ROWS[0]], "pending");
    expect(await screen.findByText("Nothing waiting for approval")).toBeInTheDocument();
  });
});
