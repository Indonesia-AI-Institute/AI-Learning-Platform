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

const API = "http://localhost:8000/api/v1";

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
  people: { total: 173, admins: 2, teachers: 12, students: 150, pending: 6 },
  classes: { active: 2, upcoming: 1, ended: 4 },
  activity: { chats_started_7d: 37, chats_completed_7d: 21 },
  icap_mix: {
    classified: 20,
    not_classified: 3,
    levels: { interactive: 5, constructive: 8, active: 4, passive: 3 },
    percent: { interactive: 25, constructive: 40, active: 20, passive: 15 },
  },
  needs_attention: {
    pending_registrations: 6,
    attempts_waiting_grading: 3,
    unreachable_providers: 1,
    failing_classification_jobs: 0,
    failing_scheduler_jobs: 1,
  },
  literacy: { attempts_7d: 37, average_score: 72 },
  pending_registrations: [
    { ...TEST_STUDENT, id: "p-1", full_name: "Dewi Lestari", role: "teacher", status: "pending", id_number: "198704122010" },
  ],
  recent_attempts: [
    { attempt_id: "a-1", student_id: "s-1", student_name: "Rani Putri", class_names: ["Physics 11-A"], score: 15, max_score: 20, percent: 75, is_final: true, submitted_at: "2026-12-10T03:00:00Z" },
    { attempt_id: "a-2", student_id: "s-2", student_name: "Andi Saputra", class_names: [], score: null, max_score: 20, percent: null, is_final: false, submitted_at: "2026-12-10T02:00:00Z" },
  ],
};

// D-034: the admin Dashboard exactly as the design draws it: Users, Active
// classes, Literacy attempts and Average score with the design's notes,
// then its two panels. The PRD's Chats, ICAP mix and Needs attention are
// not on the screen, though the API still sends them.
describe("AdminDashboard", () => {
  function renderDashboard(data: unknown = DASHBOARD) {
    server.use(http.get(`${API}/admin/dashboard`, () => HttpResponse.json(data)));
    wrap(<AdminDashboard />);
  }

  it("has the design's subtitle", async () => {
    renderDashboard();
    expect(await screen.findByText("Overview of people, classes and literacy test activity.")).toBeInTheDocument();
  });

  const cards: { name: string; data?: object; label: string; text: string }[] = [
    { name: "users, approved and pending", label: "Users", text: "Users173164 approved, 6 pending" },
    { name: "active classes this term", label: "Active classes", text: "Active classes2This term" },
    { name: "literacy attempts of the last 7 days", label: "Literacy attempts", text: "Literacy attempts37In the last 7 days" },
    { name: "the average score", label: "Average score", text: "Average score72Best score per student" },
    {
      name: "a dash when no score is final yet",
      data: { ...DASHBOARD, literacy: { attempts_7d: 0, average_score: null } },
      label: "Average score",
      text: "Average score—Best score per student",
    },
    {
      name: "a zero average as a real score",
      data: { ...DASHBOARD, literacy: { attempts_7d: 1, average_score: 0 } },
      label: "Average score",
      text: "Average score0Best score per student",
    },
  ];
  for (const c of cards) {
    it(`shows ${c.name}`, async () => {
      renderDashboard(c.data);
      const card = (await screen.findByText(c.label)).parentElement!;
      expect(card.textContent).toBe(c.text);
    });
  }

  it("shows the design's four cards only, no PRD figures", async () => {
    renderDashboard();
    await screen.findByText("Average score");
    for (const gone of ["People", "Classes", "Chats, 7 days", "ICAP mix, 30 days", "Needs attention", "Not available yet"]) {
      expect(screen.queryByText(gone)).not.toBeInTheDocument();
    }
  });

  it("shows the pending registrations and recent attempts panels", async () => {
    renderDashboard();
    const pending = await screen.findByRole("region", { name: "Pending registrations" });
    expect(within(pending).getByText("Dewi Lestari")).toBeInTheDocument();
    expect(within(pending).getByText("Teacher · ID 198704122010")).toBeInTheDocument();
    expect(within(pending).getByRole("link", { name: "Review all" })).toHaveAttribute("href", "/admin/users?status=pending");

    const attempts = screen.getByRole("region", { name: "Recent literacy attempts" });
    expect(within(attempts).getByText("75 / 100")).toBeInTheDocument();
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
