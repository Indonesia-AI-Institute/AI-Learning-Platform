import { describe, it, expect, beforeEach, mock } from "bun:test";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { TEST_STUDENT } from "../mocks/handlers";
import { withQueryClient } from "./testUtils";

const push = mock<(href: string) => void>();
const refresh = mock<() => void>();

mock.module("next/navigation", () => ({
  useRouter: () => ({ push, refresh }),
}));

const { SetPasswordForm } = await import("@/components/auth/SetPasswordForm");

const API = "http://localhost:8000/api/v1";

function renderForm() {
  const Wrapper = withQueryClient();
  return render(
    <Wrapper>
      <SetPasswordForm />
    </Wrapper>
  );
}

function requirement(name: RegExp) {
  return within(screen.getByRole("list", { name: "Password requirements" })).getByText(name);
}

describe("SetPasswordForm", () => {
  beforeEach(() => {
    push.mockClear();
    refresh.mockClear();
    server.use(
      http.get(`${API}/auth/me`, () => HttpResponse.json({ ...TEST_STUDENT, must_change_password: true }))
    );
  });

  it("asks for the temporary password when an admin set it", async () => {
    renderForm();
    expect(await screen.findByLabelText("Temporary password")).toBeInTheDocument();
    expect(screen.getByText(/your admin created or reset this account/i)).toBeInTheDocument();
  });

  it("ticks each requirement as it is met", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.type(await screen.findByLabelText("Temporary password"), "temp-pass-1234");
    expect(requirement(/at least 8 characters/i)).toHaveTextContent("(not met yet)");

    await user.type(screen.getByLabelText("New password"), "my-own-secret");
    expect(requirement(/at least 8 characters/i)).toHaveTextContent("(met)");
    // PRD p.4: letters and digits (WP-13).
    expect(requirement(/letters and digits/i)).toHaveTextContent("(not met yet)");
    await user.type(screen.getByLabelText("New password"), "9");
    expect(requirement(/letters and digits/i)).toHaveTextContent("(met)");
    expect(requirement(/different from the temporary/i)).toHaveTextContent("(met)");
    expect(requirement(/both new passwords match/i)).toHaveTextContent("(not met yet)");

    await user.type(screen.getByLabelText("Confirm new password"), "my-own-secret9");
    expect(requirement(/both new passwords match/i)).toHaveTextContent("(met)");
  });

  it("changes the password and continues to the dashboard", async () => {
    let sent: Record<string, unknown> | null = null;
    server.use(
      http.post(`${API}/auth/change-password`, async ({ request }) => {
        sent = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ ...TEST_STUDENT, must_change_password: false });
      })
    );
    const user = userEvent.setup();
    renderForm();

    await user.type(await screen.findByLabelText("Temporary password"), "temp-pass-1234");
    await user.type(screen.getByLabelText("New password"), "my-own-secret9");
    await user.type(screen.getByLabelText("Confirm new password"), "my-own-secret9");
    await user.click(screen.getByRole("button", { name: "Save and continue" }));

    await waitFor(() => expect(push).toHaveBeenCalledWith("/dashboard"));
    expect(sent).toEqual({ current_password: "temp-pass-1234", new_password: "my-own-secret9" });
  });

  it("shows the API's error, e.g. a wrong temporary password", async () => {
    server.use(
      http.post(`${API}/auth/change-password`, () =>
        HttpResponse.json({ detail: "Current password is incorrect." }, { status: 400 })
      )
    );
    const user = userEvent.setup();
    renderForm();

    await user.type(await screen.findByLabelText("Temporary password"), "wrong-pass-1");
    await user.type(screen.getByLabelText("New password"), "my-own-secret9");
    await user.type(screen.getByLabelText("Confirm new password"), "my-own-secret9");
    await user.click(screen.getByRole("button", { name: "Save and continue" }));

    expect(await screen.findByText("Current password is incorrect.")).toBeInTheDocument();
    expect(push).not.toHaveBeenCalled();
  });
});
