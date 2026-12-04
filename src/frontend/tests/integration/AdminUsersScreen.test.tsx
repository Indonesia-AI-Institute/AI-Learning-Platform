import { describe, it, expect, mock } from "bun:test";
import { render, screen, within } from "@testing-library/react";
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
  teachers: 0, students: 0, admins: 0, courses: 0, classes: 0,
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
function renderScreen(rows: Record<string, unknown>[]) {
  server.use(
    http.get(`${API}/auth/me`, () => HttpResponse.json(TEST_ADMIN)),
    http.get(`${API}/admin/users/summary`, () => HttpResponse.json(SUMMARY)),
    http.get(USERS_URL, () => HttpResponse.json(rows))
  );
  const Wrapper = withQueryClient();
  return render(
    <Wrapper>
      <AdminUsersScreen initialStatus="all" />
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

    const expected = new Date(lastActive).toLocaleDateString();
    expect(await screen.findByText(expected)).toBeInTheDocument();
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

  const cases: [string, string[]][] = [
    ["pending", ["Approve", "Reject"]],
    ["active", ["Suspend", "Reset password"]],
    ["suspended", ["Reactivate", "Reset password"]],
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
    expect(screen.queryByRole("button", { name: /suspend/i })).toBeNull();
    expect(screen.queryByRole("button", { name: /reset password/i })).toBeNull();
  });

  it("approves straight from the menu", async () => {
    let called = "";
    server.use(
      http.post(`${USERS_URL}/user-7/approve`, ({ request }) => {
        called = new URL(request.url).pathname;
        return HttpResponse.json(makeRow({ id: "user-7", status: "active" }));
      })
    );
    renderScreen([makeRow({ id: "user-7", full_name: "Pending Pat", status: "pending" })]);
    const { user, menu } = await openMenu("Pending Pat");
    await user.click(within(menu).getByRole("menuitem", { name: "Approve" }));
    await screen.findByText("Pending Pat");
    await new Promise((r) => setTimeout(r, 50));
    expect(called).toBe("/api/v1/admin/users/user-7/approve");
  });

  it("asks before suspending, then suspends", async () => {
    let calls = 0;
    server.use(
      http.post(`${USERS_URL}/user-8/suspend`, () => {
        calls += 1;
        return HttpResponse.json(makeRow({ id: "user-8", status: "suspended" }));
      })
    );
    renderScreen([makeRow({ id: "user-8", full_name: "Active Ann", status: "active" })]);
    const { user, menu } = await openMenu("Active Ann");
    await user.click(within(menu).getByRole("menuitem", { name: "Suspend" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(calls).toBe(0);
    await user.click(within(dialog).getByRole("button", { name: "Suspend" }));
    await new Promise((r) => setTimeout(r, 50));
    expect(calls).toBe(1);
  });

  it("offers no actions on the admin's own row", async () => {
    renderScreen([makeRow({ id: TEST_ADMIN.id, full_name: TEST_ADMIN.full_name, role: "admin", status: "active" })]);
    expect(await screen.findByText("You")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: `Actions for ${TEST_ADMIN.full_name}` })).toBeNull();
    expect(screen.getByRole("link", { name: /manage/i })).toBeInTheDocument();
  });
});
