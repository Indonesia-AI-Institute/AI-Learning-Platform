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

// Same reason as AdminUsersScreen.test.tsx: the sidebar calls usePathname,
// which the shared next/navigation mock does not have.
mock.module("@/components/layout/Sidebar", () => ({
  Sidebar: () => null,
}));

const { CreateUserDialog } = await import("@/components/admin/CreateUserDialog");
const { AdminDashboard } = await import("@/components/dashboard/AdminDashboard");
const { AdminSettingsScreen } = await import("@/components/admin/AdminSettingsScreen");

const API = "http://localhost:8000/api/v1";

const TEST_ADMIN = { ...TEST_STUDENT, id: "admin-1", full_name: "Ada Admin", role: "admin" };

function wrap(ui: React.ReactNode) {
  const Wrapper = withQueryClient();
  return render(<Wrapper>{ui}</Wrapper>);
}

// PRD AS-1, D-021, D-022 Q-3: Generate by default or a typed password
// that meets the rule; the ID is required.
describe("CreateUserDialog", () => {
  function setup() {
    const bodies: Record<string, unknown>[] = [];
    server.use(
      http.post(`${API}/admin/users`, async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        bodies.push(body);
        return HttpResponse.json({ user: { ...TEST_STUDENT, full_name: body.full_name }, temporary_password: "Abcd-efgh-2345" }, { status: 201 });
      })
    );
    const onCreated = mock();
    wrap(<CreateUserDialog open onOpenChange={() => {}} onCreated={onCreated} />);
    return { user: userEvent.setup(), bodies, onCreated };
  }

  async function fill(user: ReturnType<typeof userEvent.setup>, id = "2024-0009") {
    await user.type(screen.getByLabelText("Full name"), "Budi Santoso");
    await user.type(screen.getByLabelText("Email"), "budi@school.sch.id");
    if (id) await user.type(screen.getByLabelText("ID"), id);
  }

  const cases: {
    name: string;
    id?: string;
    password?: string;
    want: Record<string, unknown> | null;
  }[] = [
    {
      name: "generates the password by default",
      want: { full_name: "Budi Santoso", email: "budi@school.sch.id", role: "student", id_number: "2024-0009" },
    },
    {
      name: "sends a typed password that meets the rule",
      password: "kelas7a2026",
      want: { full_name: "Budi Santoso", email: "budi@school.sch.id", role: "student", id_number: "2024-0009", password: "kelas7a2026" },
    },
    { name: "refuses a weak typed password before sending", password: "short1", want: null },
    { name: "refuses a missing ID before sending", id: "", want: null },
  ];

  for (const c of cases) {
    it(c.name, async () => {
      const { user, bodies, onCreated } = setup();
      await fill(user, c.id ?? "2024-0009");
      if (c.password !== undefined) {
        await user.click(screen.getByRole("button", { name: "Type a password" }));
        await user.type(screen.getByLabelText("Password"), c.password);
      }
      await user.click(screen.getByRole("button", { name: "Create account" }));
      if (c.want) {
        await waitFor(() => expect(onCreated).toHaveBeenCalled());
        expect(bodies).toEqual([c.want]);
      } else {
        await new Promise((r) => setTimeout(r, 50));
        expect(bodies).toHaveLength(0);
        expect(onCreated).not.toHaveBeenCalled();
      }
    });
  }

  it("asks for a teacher when the role is switched", async () => {
    const { user, bodies } = setup();
    await user.click(screen.getByRole("button", { name: "Teacher" }));
    await fill(user);
    await user.click(screen.getByRole("button", { name: "Create account" }));
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0].role).toBe("teacher");
  });
});

const DASHBOARD = {
  people: { admins: 2, teachers: 12, students: 150, pending: 6 },
  classes: { active: 2, upcoming: 1, ended: 4 },
  activity: { chats_started_7d: 37, chats_completed_7d: null },
  icap_mix: null,
  needs_attention: {
    pending_registrations: 6,
    attempts_waiting_grading: 3,
    unreachable_providers: null,
    failing_classification_jobs: null,
  },
  pending_registrations: [
    { ...TEST_STUDENT, id: "p-1", full_name: "Dewi Lestari", role: "teacher", status: "pending", id_number: "198704122010" },
  ],
  recent_attempts: [
    { attempt_id: "a-1", student_id: "s-1", student_name: "Rani Putri", class_names: ["Physics 11-A"], score: 15, max_score: 20, percent: 75, is_final: true, submitted_at: "2026-12-10T03:00:00Z" },
    { attempt_id: "a-2", student_id: "s-2", student_name: "Andi Saputra", class_names: [], score: null, max_score: 20, percent: null, is_final: false, submitted_at: "2026-12-10T02:00:00Z" },
  ],
};

// PRD A-1, DASH, D-021: the PRD cards in the design's look, "Not available
// yet" for data that does not exist, and the design's two panels.
describe("AdminDashboard", () => {
  function renderDashboard(data: unknown = DASHBOARD) {
    server.use(http.get(`${API}/admin/dashboard`, () => HttpResponse.json(data)));
    wrap(<AdminDashboard />);
  }

  const cards: { name: string; label: string; text: RegExp[] }[] = [
    { name: "people by role and pending", label: "People", text: [/164/, /12 teachers, 150 students, 2 admins · 6 pending/] },
    { name: "classes by state", label: "Classes", text: [/^Classes2/, /1 upcoming, 4 ended/] },
    { name: "chats, completed not yet", label: "Chats, 7 days", text: [/37/, /completed: Not available yet/] },
    { name: "ICAP mix not yet", label: "ICAP mix, 30 days", text: [/Not available yet/] },
  ];
  for (const c of cards) {
    it(`shows ${c.name}`, async () => {
      renderDashboard();
      const card = (await screen.findByText(c.label)).parentElement!;
      for (const t of c.text) expect(card.textContent).toMatch(t);
    });
  }

  it("lists what needs attention, null as not available, never 0", async () => {
    renderDashboard();
    const section = await screen.findByRole("region", { name: "Needs attention" });
    const items = within(section).getAllByRole("listitem").map((li) => li.textContent);
    expect(items).toEqual([
      "6Registrations waiting for approval",
      "3Literacy attempts waiting for grading",
      "Not available yetUnreachable provider connections",
      "Not available yetFailing classification jobs",
    ]);
  });

  it("shows the pending registrations and recent attempts panels", async () => {
    renderDashboard();
    const pending = await screen.findByRole("region", { name: "Pending registrations" });
    expect(within(pending).getByText("Dewi Lestari")).toBeInTheDocument();
    expect(within(pending).getByText("Teacher · ID 198704122010")).toBeInTheDocument();
    expect(within(pending).getByRole("link", { name: "Review all" })).toHaveAttribute("href", "/admin/users?status=pending");

    const attempts = screen.getByRole("region", { name: "Recent literacy attempts" });
    expect(within(attempts).getByText("15 / 20")).toBeInTheDocument();
    expect(within(attempts).getByText("Grading")).toBeInTheDocument();
    expect(within(attempts).getByText("No class")).toBeInTheDocument();
    expect(within(attempts).getByRole("link", { name: "Open literacy test" })).toHaveAttribute("href", "/literacy/results");
  });

  it("says so when both panels are empty", async () => {
    renderDashboard({ ...DASHBOARD, pending_registrations: [], recent_attempts: [] });
    expect(await screen.findByText("No registrations are waiting for approval.")).toBeInTheDocument();
    expect(screen.getByText("No literacy attempts submitted yet.")).toBeInTheDocument();
  });
});

// D-022 Q-1: the Settings shell with the General tab (P-0).
describe("AdminSettingsScreen", () => {
  function renderSettings(initial: Record<string, unknown>) {
    const puts: unknown[] = [];
    server.use(
      http.get(`${API}/auth/me`, () => HttpResponse.json(TEST_ADMIN)),
      http.get(`${API}/admin/users/summary`, () => HttpResponse.json({ pending: 0 })),
      http.get(`${API}/admin/settings/literacy`, () => HttpResponse.json(initial)),
      http.put(`${API}/admin/settings/literacy`, async ({ request }) => {
        const body = (await request.json()) as { require_literacy_test: boolean };
        puts.push(body);
        return HttpResponse.json({
          require_literacy_test: body.require_literacy_test,
          gate_active: false,
          reason: body.require_literacy_test ? "no_questions" : "off",
        });
      })
    );
    wrap(<AdminSettingsScreen />);
    return { user: userEvent.setup(), puts };
  }

  const notes = [
    { name: "on and holding", s: { require_literacy_test: true, gate_active: true, reason: null }, note: /On now/ },
    { name: "on but no questions", s: { require_literacy_test: true, gate_active: false, reason: "no_questions" }, note: /no questions/ },
    { name: "off", s: { require_literacy_test: false, gate_active: false, reason: "off" }, note: /^Off/ },
  ];
  for (const c of notes) {
    it(`explains the gate when ${c.name}`, async () => {
      renderSettings(c.s);
      expect(await screen.findByText(c.note)).toBeInTheDocument();
      expect(screen.getByRole("tab", { name: "General" })).toHaveAttribute("aria-selected", "true");
    });
  }

  it("saves only after Save changes, then says so", async () => {
    const { user, puts } = renderSettings({ require_literacy_test: true, gate_active: true, reason: null });
    const sw = await screen.findByRole("switch", { name: "Require the literacy test" });
    expect(screen.getByRole("status")).toHaveTextContent("No unsaved changes.");
    await user.click(sw);
    expect(screen.getByRole("status")).toHaveTextContent("You have unsaved changes.");
    expect(puts).toHaveLength(0);
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("All changes saved."));
    expect(puts).toEqual([{ require_literacy_test: false }]);
    expect(screen.getByText(/^Off/)).toBeInTheDocument();
  });

  it("discards an unsaved change", async () => {
    const { user, puts } = renderSettings({ require_literacy_test: true, gate_active: true, reason: null });
    const sw = await screen.findByRole("switch", { name: "Require the literacy test" });
    await user.click(sw);
    await user.click(screen.getByRole("button", { name: "Discard changes" }));
    expect(sw).toHaveAttribute("aria-checked", "true");
    expect(screen.getByRole("status")).toHaveTextContent("No unsaved changes.");
    expect(puts).toHaveLength(0);
  });
});
