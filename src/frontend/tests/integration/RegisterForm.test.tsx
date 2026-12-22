import { describe, it, expect, beforeEach, mock } from "bun:test";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { withQueryClient } from "./testUtils";

const push = mock<(href: string) => void>();
const refresh = mock<() => void>();

mock.module("next/navigation", () => ({
  useRouter: () => ({ push, refresh }),
}));

const { RegisterForm } = await import("@/components/auth/RegisterForm");

const REGISTER_URL = "http://localhost:8000/api/v1/auth/register";

function renderRegisterForm(props: Parameters<typeof RegisterForm>[0] = {}) {
  const Wrapper = withQueryClient();
  return render(
    <Wrapper>
      <RegisterForm {...props} />
    </Wrapper>
  );
}

async function fill(user: ReturnType<typeof userEvent.setup>, overrides: Partial<Record<string, string>> = {}) {
  const v = {
    name: "Putu Ayu",
    email: "putu@example.com",
    id: "2024-1132",
    password: "password123",
    confirm: "password123",
    ...overrides,
  };
  await user.type(screen.getByLabelText(/full name/i), v.name);
  await user.type(screen.getByLabelText(/^email/i), v.email);
  await user.type(screen.getByLabelText(/(student|teacher) id/i), v.id);
  await user.type(screen.getByLabelText(/^password/i), v.password);
  await user.type(screen.getByLabelText(/confirm password/i), v.confirm);
}

describe("RegisterForm (request an account)", () => {
  beforeEach(() => {
    push.mockClear();
    refresh.mockClear();
  });

  it("renders every field, defaulting to a student request", () => {
    renderRegisterForm();
    expect(screen.getByRole("heading", { name: "Request an account" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Student" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByLabelText(/full name/i)).toBeInTheDocument();
    expect(screen.getByLabelText(/^email/i)).toBeInTheDocument();
    expect(screen.getByLabelText("Student ID")).toBeInTheDocument();
    expect(screen.getByLabelText(/^password/i)).toBeInTheDocument();
    expect(screen.getByLabelText(/confirm password/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Send student request" })).toBeInTheDocument();
  });

  it("switches the ID label and button to the teacher wording", async () => {
    const user = userEvent.setup();
    renderRegisterForm();
    await user.click(screen.getByRole("button", { name: "Teacher" }));
    expect(screen.getByLabelText("Teacher ID")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Send teacher request" })).toBeInTheDocument();
  });

  it("sends the request with the ID and role (not the confirmation), then shows what happens next", async () => {
    let sent: Record<string, unknown> | null = null;
    server.use(
      http.post(REGISTER_URL, async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ id: "u", status: "pending" }, { status: 201 });
      })
    );
    const user = userEvent.setup();
    renderRegisterForm({ defaultRole: "teacher" });

    await fill(user);
    await user.click(screen.getByRole("button", { name: "Send teacher request" }));

    expect(await screen.findByRole("heading", { name: "Request sent" })).toBeInTheDocument();
    expect(sent).toEqual({
      role: "teacher",
      full_name: "Putu Ayu",
      email: "putu@example.com",
      id_number: "2024-1132",
      password: "password123",
    });
    expect(screen.getByText("Waiting for admin approval")).toBeInTheDocument();
    // No session starts, so nothing navigates.
    expect(push).not.toHaveBeenCalled();
  });

  it("blocks a request whose passwords differ, without calling the API", async () => {
    let called = false;
    server.use(
      http.post(REGISTER_URL, () => {
        called = true;
        return HttpResponse.json({}, { status: 201 });
      })
    );
    const user = userEvent.setup();
    renderRegisterForm();

    await fill(user, { confirm: "different123" });
    await user.click(screen.getByRole("button", { name: "Send student request" }));

    await new Promise((r) => setTimeout(r, 300));
    expect(called).toBe(false);
    expect(screen.queryByRole("heading", { name: "Request sent" })).not.toBeInTheDocument();
  });

  it("blocks a request without the school ID", async () => {
    let called = false;
    server.use(
      http.post(REGISTER_URL, () => {
        called = true;
        return HttpResponse.json({}, { status: 201 });
      })
    );
    const user = userEvent.setup();
    renderRegisterForm();

    await user.type(screen.getByLabelText(/full name/i), "Putu Ayu");
    await user.type(screen.getByLabelText(/^email/i), "putu@example.com");
    await user.type(screen.getByLabelText(/^password/i), "password123");
    await user.type(screen.getByLabelText(/confirm password/i), "password123");
    await user.click(screen.getByRole("button", { name: "Send student request" }));

    await new Promise((r) => setTimeout(r, 300));
    expect(called).toBe(false);
  });

  it("shows the backend's error, e.g. a duplicate email", async () => {
    server.use(
      http.post(REGISTER_URL, () =>
        HttpResponse.json({ detail: "Email already registered" }, { status: 400 })
      )
    );
    const user = userEvent.setup();
    renderRegisterForm();

    await fill(user);
    await user.click(screen.getByRole("button", { name: "Send student request" }));

    expect(await screen.findByText("Email already registered")).toBeInTheDocument();
  });

  it("starts a fresh request from the sent state, and goes back to sign in", async () => {
    const onClose = mock<() => void>();
    const user = userEvent.setup();
    renderRegisterForm({ onClose });

    await fill(user);
    await user.click(screen.getByRole("button", { name: "Send student request" }));
    await screen.findByRole("heading", { name: "Request sent" });

    await user.click(screen.getByRole("button", { name: "Back to sign in" }));
    expect(onClose).toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Submit another request" }));
    expect(screen.getByRole("heading", { name: "Request an account" })).toBeInTheDocument();
    expect(screen.getByLabelText(/full name/i)).toHaveValue("");
  });

  // PRD AS-1 (WP-17): a taken email or ID shows under its field, not as a
  // form-level alert, and the request is not sent.
  it("shows a taken ID under the ID field", async () => {
    server.use(
      http.post(REGISTER_URL, () =>
        HttpResponse.json({ detail: [{ type: "value_error", loc: ["body", "id_number"], msg: "Already used by another account", input: "2024-1132" }] }, { status: 422 })
      )
    );
    const user = userEvent.setup();
    renderRegisterForm();
    await fill(user);
    await user.click(screen.getByRole("button", { name: "Send student request" }));
    const id = screen.getByLabelText("Student ID");
    await waitFor(() => expect(id).toHaveAttribute("aria-invalid", "true"));
    expect(screen.getByText("Already used by another account")).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Request sent" })).toBeNull();
  });
});
