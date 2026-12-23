import { describe, it, expect, beforeEach, mock } from "bun:test";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { withQueryClient } from "./testUtils";

const push = mock<(href: string) => void>();
const refresh = mock<() => void>();
mock.module("next/navigation", () => ({ useRouter: () => ({ push, refresh }) }));

const { Navbar, LOGOUT_CONFIRM } = await import("@/components/layout/Navbar");

const LOGOUT_URL = "http://localhost:8000/api/v1/auth/logout";

describe("Navbar logout", () => {
  let calls = 0;
  beforeEach(() => {
    push.mockClear();
    calls = 0;
    server.use(http.post(LOGOUT_URL, () => { calls++; return new HttpResponse(null, { status: 204 }); }));
  });

  const cases = [
    { name: "Cancel keeps the session", button: "Cancel", calls: 0, pushed: false },
    { name: "Log out ends the session and goes to sign in", button: LOGOUT_CONFIRM.confirm, calls: 1, pushed: true },
  ];
  for (const c of cases) {
    it(c.name, async () => {
      const user = userEvent.setup();
      render(<Navbar title="Home" />, { wrapper: withQueryClient() });

      await user.click(screen.getByRole("button", { name: "Logout" }));
      const dialog = await screen.findByRole("alertdialog", { name: LOGOUT_CONFIRM.title });
      expect(calls).toBe(0);

      await user.click(screen.getByRole("button", { name: c.button }));
      if (c.pushed) await waitFor(() => expect(push).toHaveBeenCalledWith("/login"));
      else await waitFor(() => expect(dialog.isConnected).toBe(false));
      expect(calls).toBe(c.calls);
      expect(push.mock.calls.length > 0).toBe(c.pushed);
    });
  }
});
