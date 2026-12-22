import { describe, it, expect, mock } from "bun:test";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { TEST_STUDENT } from "../mocks/handlers";
import { withQueryClient } from "./testUtils";

mock.module("next/navigation", () => ({
  useRouter: () => ({ push: mock(), replace: mock(), refresh: mock() }),
}));

// Same reason as AdminUsersScreen.test.tsx: the screen renders
// DashboardLayout, whose Sidebar calls usePathname, but bun's module mocks
// are global to the whole run and the "next/navigation" namespace is built
// once — adding usePathname here would break the five files that mock it
// with useRouter alone. The sidebar is stubbed instead, and the user id
// arrives as a prop from the server page rather than through useParams, so
// nothing on this screen needs more of next/navigation than the others do.
mock.module("@/components/layout/Sidebar", () => ({
  Sidebar: () => null,
}));

const { AdminUserDetailScreen } = await import("@/components/admin/AdminUserDetailScreen");

const API = "http://localhost:8000/api/v1";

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

const ALL_ROLES_OPEN = ["student", "teacher", "admin"].map((role) => ({ role, allowed: true, reason: null }));

// GET /admin/users/:user_id — every User field inlined, plus the detail
// header, the student's literacy result and chats, and the role options.
function makeDetail(overrides: Record<string, unknown> = {}) {
  return {
    ...TEST_STUDENT,
    id: "user-7",
    full_name: "Budi Santoso",
    email: "budi@example.com",
    role: "student",
    status: "active",
    id_number: "2024-0007",
    class_count: 0,
    class_names: ["VII-A"],
    status_changed_at: null,
    status_changed_by_name: null,
    total_sessions: 12,
    total_prompts: 48,
    literacy: { status: "not_taken", score: null, max_score: null, percent: null, submitted_at: null },
    recent_chats: [],
    role_options: ALL_ROLES_OPEN,
    ...overrides,
  };
}

function renderDetail(detail: Record<string, unknown>, extra: Parameters<typeof server.use> = []) {
  server.use(
    http.get(`${API}/auth/me`, () => HttpResponse.json(TEST_ADMIN)),
    http.get(`${API}/admin/users/summary`, () => HttpResponse.json(SUMMARY)),
    http.get(`${API}/admin/users/${detail.id}`, () => HttpResponse.json(detail)),
    ...extra
  );
  const Wrapper = withQueryClient();
  return render(
    <Wrapper>
      <AdminUserDetailScreen userId={String(detail.id)} />
    </Wrapper>
  );
}

const year = new Date().getFullYear();

// The Admin-UserDetail design as drawn (D-036).
describe("AdminUserDetailScreen account card", () => {
  it("renders the email, the school ID and the status", async () => {
    renderDetail(makeDetail());

    expect(await screen.findByText("budi@example.com")).toBeInTheDocument();
    expect(screen.getByText("2024-0007")).toBeInTheDocument();
    expect(screen.getByText("Active")).toBeInTheDocument();
  });

  // D-022 Q-3: accounts from before the ID was required say so.
  it("says No ID, not an empty cell, when there is no school ID", async () => {
    renderDetail(makeDetail({ id_number: null }));

    expect(await screen.findByText("budi@example.com")).toBeInTheDocument();
    expect(screen.getByText("No ID")).toBeInTheDocument();
  });

  const pills = [
    { name: "suspended reads Suspended", over: { status: "suspended" }, want: "Suspended" },
    { name: "a pending password change is the status", over: { must_change_password: true }, want: "Must reset password" },
  ];
  for (const c of pills) {
    it(c.name, async () => {
      renderDetail(makeDetail(c.over));
      expect(await screen.findByText(c.want)).toBeInTheDocument();
      expect(screen.queryByText("Deactivated")).toBeNull();
    });
  }
});

describe("AdminUserDetailScreen Created row", () => {
  const cases = [
    {
      name: "credits the admin who approved an active account",
      over: { status_changed_by_name: "Ratna Dewi", status_changed_at: `${year}-09-03T04:15:00Z` },
      want: "Approved by Ratna Dewi, 3 Sep",
    },
    {
      name: "uses the verb of the status the change left",
      over: { status: "suspended", status_changed_by_name: "Ratna Dewi", status_changed_at: `${year}-09-03T04:15:00Z` },
      want: "Suspended by Ratna Dewi, 3 Sep",
    },
    { name: "shows the created day when no change was recorded", over: { created_at: `${year}-09-01T04:15:00Z` }, want: "1 Sep" },
  ];
  for (const c of cases) {
    it(c.name, async () => {
      renderDetail(makeDetail(c.over));
      expect(await screen.findByText(c.want)).toBeInTheDocument();
    });
  }
});

describe("AdminUserDetailScreen role select", () => {
  it("saves the new role as soon as it is chosen, without asking", async () => {
    let sent: unknown = null;
    renderDetail(makeDetail(), [
      http.patch(`${API}/admin/users/user-7/role`, async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json({ ...makeDetail(), role: "teacher" });
      }),
    ]);
    const user = userEvent.setup();
    await user.selectOptions(await screen.findByRole("combobox", { name: "Role" }), "Teacher");
    await waitFor(() => expect(sent).toEqual({ role: "teacher" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(screen.queryByRole("button", { name: /^change role$/i })).toBeNull();
  });

  // The API keeps its rules (R-1, R-3); its refusal names the fix, and the
  // select goes back to the role the account really has.
  it("shows the API's refusal verbatim and puts the select back", async () => {
    const message = "This user is still enrolled in 2 classes. Remove the enrollments before changing the role.";
    renderDetail(makeDetail(), [
      http.patch(`${API}/admin/users/user-7/role`, () => HttpResponse.json({ detail: message }, { status: 409 })),
    ]);
    const user = userEvent.setup();
    const select = await screen.findByRole("combobox", { name: "Role" });
    await user.selectOptions(select, "Teacher");
    expect(await screen.findByText(message)).toBeInTheDocument();
    await waitFor(() => expect(select).toHaveValue("student"));
  });
});

describe("AdminUserDetailScreen password and access", () => {
  it("resets the password and shows it once on the page", async () => {
    renderDetail(makeDetail(), [
      http.post(`${API}/admin/users/user-7/reset-password`, () =>
        HttpResponse.json({ user: makeDetail({ must_change_password: true }), temporary_password: "Abcd-Efgh-Jkmn" })),
    ]);
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Reset password" }));
    expect(await screen.findByTestId("temporary-password")).toHaveTextContent("Abcd-Efgh-Jkmn");
    expect(screen.getByText("New temporary password. It is shown only once.")).toBeInTheDocument();
    expect(screen.getByText("Budi Santoso must set a new password the next time they sign in.")).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  const toggles = [
    { name: "suspends at once", status: "active", button: "Suspend account", path: "suspend" },
    { name: "reactivates at once", status: "suspended", button: "Reactivate account", path: "reactivate" },
  ];
  for (const c of toggles) {
    it(c.name, async () => {
      let called = "";
      renderDetail(makeDetail({ status: c.status }), [
        http.post(`${API}/admin/users/user-7/:action`, ({ params }) => {
          called = String(params.action);
          return HttpResponse.json(makeDetail());
        }),
      ]);
      const user = userEvent.setup();
      await user.click(await screen.findByRole("button", { name: c.button }));
      await waitFor(() => expect(called).toBe(c.path));
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
  }

  it("shows the API's refusal, e.g. the last admin", async () => {
    const message = "You cannot suspend the last active admin.";
    renderDetail(makeDetail({ role: "admin" }), [
      http.post(`${API}/admin/users/user-7/suspend`, () => HttpResponse.json({ detail: message }, { status: 409 })),
    ]);
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Suspend account" }));
    expect(await screen.findByText(message)).toBeInTheDocument();
  });

  it("offers no Suspend on the admin's own account", async () => {
    renderDetail(makeDetail({ id: "admin-1", role: "admin" }));
    expect(await screen.findByRole("button", { name: "Reset password" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Suspend account" })).toBeNull();
  });

  it("keeps Approve and Reject for a pending account", async () => {
    renderDetail(makeDetail({ status: "pending" }));
    expect(await screen.findByRole("button", { name: /^Approve/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Reject/ })).toBeInTheDocument();
  });
});

describe("AdminUserDetailScreen learning activity", () => {
  it("renders the session and prompt totals", async () => {
    renderDetail(makeDetail({ total_sessions: 12, total_prompts: 48 }));

    expect(await screen.findByText("12")).toBeInTheDocument();
    expect(screen.getByText("48")).toBeInTheDocument();
  });

  // D-036: AI literacy is the literacy test out of 100, once final; there
  // is no general score yet.
  const literacyCases: { name: string; literacy: Record<string, unknown>; shows: string[]; hides: string[] }[] = [
    {
      name: "not taken",
      literacy: { status: "not_taken", score: null, max_score: null, percent: null, submitted_at: null },
      shows: ["Not taken yet"],
      hides: ["/ 100"],
    },
    {
      name: "grading: no score while an essay is pending",
      literacy: { status: "grading", score: null, max_score: null, percent: null, submitted_at: "2026-12-10T03:00:00Z" },
      shows: ["Waiting for essay grading"],
      hides: ["/ 100"],
    },
    {
      name: "final: the score out of 100",
      literacy: { status: "final", score: 15, max_score: 20, percent: 75, submitted_at: "2026-12-10T03:00:00Z" },
      shows: ["75", "/ 100"],
      hides: ["Waiting for essay grading"],
    },
  ];
  for (const c of literacyCases) {
    it(`AI literacy: ${c.name}`, async () => {
      renderDetail(makeDetail({ literacy: c.literacy }));
      const figure = (await screen.findByText("AI literacy")).closest("div");
      for (const text of c.shows) expect(figure?.textContent).toContain(text);
      for (const text of c.hides) expect(figure?.textContent).not.toContain(text);
      expect((screen.getByText("General literacy").closest("div"))?.textContent).toContain("Not available yet");
    });
  }

  it("opens a recent chat's transcript in the chat review", async () => {
    let asked = "";
    renderDetail(makeDetail({
      recent_chats: [
        { session_id: "s-1", task_title: "Task 4: Inclined planes", class_name: "Physics 11-A", at: "2026-12-10T03:02:00Z", messages: 12 },
      ],
    }), [
      http.get(`${API}/chats/:id/review`, ({ params }) => {
        asked = String(params.id);
        return HttpResponse.json({ detail: "Not found" }, { status: 404 });
      }),
    ]);
    expect(await screen.findByText("Task 4: Inclined planes")).toBeInTheDocument();
    expect(screen.getByText(/Physics 11-A · .* · 12 messages/)).toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Open transcript: Task 4: Inclined planes" }));
    await waitFor(() => expect(asked).toBe("s-1"));
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });

  it("has no View full activity link (not in the design)", async () => {
    renderDetail(makeDetail());
    expect(await screen.findByText("Sessions")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /full activity/i })).toBeNull();
  });

  it("explains the absence of chat activity for a teacher instead of showing zeros", async () => {
    renderDetail(makeDetail({ role: "teacher", total_sessions: 0, total_prompts: 0 }));

    expect(await screen.findByText(/do not use the student chat/i)).toBeInTheDocument();
    expect(screen.queryByText("AI literacy")).toBeNull();
    expect(screen.queryByText("Sessions")).toBeNull();
  });
});

// A-3 (D-043 Q-b): the admin edits the name, email and ID with the Add user
// rules; a taken email or ID shows under its field (AS-1).
describe("AdminUserDetailScreen edit account (WP-17)", () => {
  const taken = (field: string) => ({ type: "value_error", loc: ["body", field], msg: "Already used by another account", input: "x" });
  const cases = [
    { name: "saves the new details", status: 200, body: null as unknown, field: null as string | null },
    { name: "shows a taken email under Email", status: 422, body: { detail: [taken("email")] }, field: "Email" },
    { name: "shows a taken ID under ID", status: 422, body: { detail: [taken("id_number")] }, field: "ID" },
  ];
  for (const c of cases) {
    it(c.name, async () => {
      let sent: unknown = null;
      renderDetail(makeDetail(), [
        http.patch(`${API}/admin/users/user-7`, async ({ request }) => {
          sent = await request.json();
          return c.status === 200 ? HttpResponse.json(makeDetail({ email: "budi.s@example.com" })) : HttpResponse.json(c.body, { status: c.status });
        }),
      ]);
      const user = userEvent.setup();
      await user.click(await screen.findByRole("button", { name: "Edit" }));
      const dialog = await screen.findByRole("dialog", { name: "Edit account" });
      const email = screen.getByLabelText("Email");
      expect(email).toHaveValue("budi@example.com");
      await user.clear(email);
      await user.type(email, "budi.s@example.com");
      await user.click(screen.getByRole("button", { name: "Save changes" }));
      await waitFor(() => expect(sent).toEqual({ full_name: "Budi Santoso", email: "budi.s@example.com", id_number: "2024-0007" }));
      if (c.field === null) {
        await waitFor(() => expect(dialog).not.toBeInTheDocument());
      } else {
        const input = screen.getByLabelText(c.field);
        await waitFor(() => expect(input).toHaveAttribute("aria-invalid", "true"));
        expect(dialog).toHaveTextContent("Already used by another account");
        expect(screen.queryByRole("alert")).toBeNull();
      }
    });
  }
});
