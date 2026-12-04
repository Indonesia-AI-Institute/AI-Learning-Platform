import { describe, it, expect, mock } from "bun:test";
import { render, screen } from "@testing-library/react";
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
  teachers: 0, students: 0, admins: 0, courses: 0, classes: 0,
};

// GET /admin/users/:user_id — every User field inlined, plus the detail
// header. The literacy scores are null for every account today.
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
    ai_literacy_score: null,
    general_literacy_score: null,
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

describe("AdminUserDetailScreen account card", () => {
  it("renders the email, the school ID and the status", async () => {
    renderDetail(makeDetail());

    expect(await screen.findByText("budi@example.com")).toBeInTheDocument();
    expect(screen.getByText("2024-0007")).toBeInTheDocument();
    expect(screen.getByText("Active")).toBeInTheDocument();
  });

  it("shows an em dash, not an empty cell, when there is no school ID", async () => {
    renderDetail(makeDetail({ id_number: null }));

    expect(await screen.findByText("budi@example.com")).toBeInTheDocument();
    expect(screen.getByText("—")).toBeInTheDocument();
  });
});

describe("AdminUserDetailScreen status audit line", () => {
  it("credits the admin who approved an active account", async () => {
    renderDetail(makeDetail({
      status: "active",
      status_changed_by_name: "Ratna Dewi",
      status_changed_at: "2026-09-03T04:15:00Z",
    }));

    expect(await screen.findByText(/approved by ratna dewi/i)).toBeInTheDocument();
  });

  it("uses the verb the status actually implies, not 'approved'", async () => {
    renderDetail(makeDetail({
      status: "suspended",
      status_changed_by_name: "Ratna Dewi",
      status_changed_at: "2026-09-03T04:15:00Z",
    }));

    expect(await screen.findByText(/suspended by ratna dewi/i)).toBeInTheDocument();
    expect(screen.queryByText(/approved by/i)).toBeNull();
  });

  it("says rejected for a rejected account", async () => {
    renderDetail(makeDetail({
      status: "rejected",
      status_changed_by_name: "Ratna Dewi",
      status_changed_at: "2026-09-03T04:15:00Z",
    }));

    expect(await screen.findByText(/rejected by ratna dewi/i)).toBeInTheDocument();
  });

  it("omits the line entirely when no admin change was recorded", async () => {
    renderDetail(makeDetail({ status_changed_by_name: null, status_changed_at: null }));

    expect(await screen.findByText("budi@example.com")).toBeInTheDocument();
    expect(screen.queryByText(/approved by/i)).toBeNull();
    expect(screen.queryByText(/changed by/i)).toBeNull();
    // Never the raw absence of a value.
    expect(document.body.textContent).not.toContain("null");
    expect(document.body.textContent).not.toContain("undefined");
  });

  it("omits the line when the timestamp is there but the admin cannot be read", async () => {
    renderDetail(makeDetail({
      status_changed_by_name: null,
      status_changed_at: "2026-09-03T04:15:00Z",
    }));

    expect(await screen.findByText("budi@example.com")).toBeInTheDocument();
    expect(screen.queryByText(/approved by/i)).toBeNull();
  });
});

describe("AdminUserDetailScreen role change", () => {
  // Picks a new role and confirms it; returns once the PATCH has answered.
  async function changeRoleTo(label: string) {
    const user = userEvent.setup();
    await user.click(await screen.findByRole("combobox", { name: /role/i }));
    await user.click(await screen.findByRole("option", { name: label }));
    await user.click(screen.getByRole("button", { name: /^change role$/i }));
    await user.click(await screen.findByRole("button", { name: new RegExp(`change to ${label}`, "i") }));
  }

  it("surfaces the server's 409 message verbatim, because it names the remedy", async () => {
    const message = "This user still owns 3 courses. Reassign or delete them before changing the role.";
    renderDetail(makeDetail({ role: "teacher" }), [
      http.patch(`${API}/admin/users/user-7/role`, () =>
        HttpResponse.json({ detail: message }, { status: 409 })
      ),
    ]);

    await changeRoleTo("Student");

    expect(await screen.findByText(message)).toBeInTheDocument();
  });

  it("surfaces an enrollment conflict's own wording, not a generic failure", async () => {
    const message = "This user is still enrolled in 2 classes. Remove the enrollments before changing the role.";
    renderDetail(makeDetail(), [
      http.patch(`${API}/admin/users/user-7/role`, () =>
        HttpResponse.json({ detail: message }, { status: 409 })
      ),
    ]);

    await changeRoleTo("Teacher");

    expect(await screen.findByText(message)).toBeInTheDocument();
    expect(screen.queryByText(/something went wrong/i)).toBeNull();
  });

  // A refusal changes nothing server-side, so the control must not keep
  // showing the role that was attempted — that reads as a half-applied
  // change sitting next to an error explaining it did not apply.
  it("puts the role select back to the account's real role after a refusal", async () => {
    renderDetail(makeDetail({ role: "student" }), [
      http.patch(`${API}/admin/users/user-7/role`, () =>
        HttpResponse.json({ detail: "This user is still enrolled in 6 classes." }, { status: 409 })
      ),
    ]);

    await changeRoleTo("Teacher");
    expect(await screen.findByText(/still enrolled in 6 classes/i)).toBeInTheDocument();

    // Still a student, so the select says Student and there is nothing to apply.
    expect(await screen.findByRole("combobox", { name: /role/i })).toHaveTextContent("Student");
    expect(screen.getByRole("button", { name: /^change role$/i })).toBeDisabled();
  });

  it("asks for confirmation before sending anything", async () => {
    let patched = 0;
    renderDetail(makeDetail(), [
      http.patch(`${API}/admin/users/user-7/role`, () => {
        patched += 1;
        return HttpResponse.json({ ...makeDetail(), role: "teacher" });
      }),
    ]);

    const user = userEvent.setup();
    await user.click(await screen.findByRole("combobox", { name: /role/i }));
    await user.click(await screen.findByRole("option", { name: "Teacher" }));
    await user.click(screen.getByRole("button", { name: /^change role$/i }));

    expect(await screen.findByRole("alertdialog")).toBeInTheDocument();
    expect(patched).toBe(0);
  });
});

describe("AdminUserDetailScreen learning activity", () => {
  it("renders the session and prompt totals", async () => {
    renderDetail(makeDetail({ total_sessions: 12, total_prompts: 48 }));

    expect(await screen.findByText("12")).toBeInTheDocument();
    expect(screen.getByText("48")).toBeInTheDocument();
  });

  it("says both literacy figures are not measured yet, never zero", async () => {
    renderDetail(makeDetail({ ai_literacy_score: null, general_literacy_score: null }));

    expect(await screen.findAllByText("Not measured yet")).toHaveLength(2);

    for (const label of ["AI literacy", "General literacy"]) {
      const figure = screen.getByText(label).closest("div");
      expect(figure).not.toBeNull();
      expect(figure?.textContent).toContain("Not measured yet");
      expect(figure?.textContent).not.toContain("0");
      expect(figure?.textContent).not.toContain("—");
      expect(figure?.textContent).not.toContain("NaN");
    }
  });

  it("links to the full analytics breakdown for the student", async () => {
    renderDetail(makeDetail({ id: "user-42" }));

    const link = await screen.findByRole("link", { name: /full activity|transcripts|breakdown/i });
    expect(link).toHaveAttribute("href", "/analytics/student/user-42");
  });

  it("explains the absence of chat activity for a teacher instead of showing zeros", async () => {
    renderDetail(makeDetail({ role: "teacher", total_sessions: 0, total_prompts: 0 }));

    expect(await screen.findByText(/do not use the student chat/i)).toBeInTheDocument();
    expect(screen.queryByText("Not measured yet")).toBeNull();
    expect(screen.queryByText("Chat sessions")).toBeNull();
  });
});
