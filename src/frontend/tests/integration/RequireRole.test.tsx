import { describe, it, expect, mock, beforeEach } from "bun:test";
import { render, screen, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { TEST_STUDENT } from "../mocks/handlers";
import { withQueryClient } from "./testUtils";

const replace = mock();
mock.module("next/navigation", () => ({
  useRouter: () => ({ push: mock(), replace, refresh: mock() }),
}));

const { RequireRole, RequireManager, isStudent } = await import("@/components/layout/RequireRole");
const API = "http://localhost:8000/api/v1";

// WP-13b access sweep: a page meant for other roles goes to /no-access and
// never draws its screen.
const cases = [
  { name: "student page, student", role: "student", gate: "student", shows: true },
  { name: "student page, teacher", role: "teacher", gate: "student", shows: false },
  { name: "student page, admin", role: "admin", gate: "student", shows: false },
  { name: "manager page, teacher", role: "teacher", gate: "manager", shows: true },
  { name: "manager page, admin", role: "admin", gate: "manager", shows: true },
  { name: "manager page, student", role: "student", gate: "manager", shows: false },
];

describe("RequireRole", () => {
  beforeEach(() => replace.mockClear());
  for (const c of cases) {
    it(c.name, async () => {
      server.use(http.get(`${API}/auth/me`, () => HttpResponse.json({ ...TEST_STUDENT, role: c.role })));
      const Wrapper = withQueryClient();
      const page = <p>Secret screen</p>;
      render(<Wrapper>{c.gate === "student" ? <RequireRole allow={isStudent}>{page}</RequireRole> : <RequireManager>{page}</RequireManager>}</Wrapper>);
      if (c.shows) {
        expect(await screen.findByText("Secret screen")).toBeInTheDocument();
        expect(replace).not.toHaveBeenCalled();
      } else {
        await waitFor(() => expect(replace).toHaveBeenCalledWith("/no-access"));
        expect(screen.queryByText("Secret screen")).toBeNull();
      }
    });
  }
});
