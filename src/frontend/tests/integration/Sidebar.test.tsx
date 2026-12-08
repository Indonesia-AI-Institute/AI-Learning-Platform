import { describe, it, expect, mock } from "bun:test";
import { render, screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { TEST_STUDENT } from "../mocks/handlers";
import { withQueryClient } from "./testUtils";

mock.module("next/navigation", () => ({
  usePathname: () => "/dashboard",
  useRouter: () => ({ push: mock(), replace: mock(), refresh: mock() }),
}));

const { Sidebar } = await import("@/components/layout/Sidebar");
const API = "http://localhost:8000/api/v1";

// D-001: there are no courses, so no role's menu offers them.
describe("Sidebar", () => {
  for (const role of ["student", "teacher", "admin"] as const) {
    it(`has no Courses item for a ${role}`, async () => {
      server.use(
        http.get(`${API}/auth/me`, () => HttpResponse.json({ ...TEST_STUDENT, role })),
        http.get(`${API}/admin/users/summary`, () => HttpResponse.json({
          pending: 0, active: 0, rejected: 0, suspended: 0, teachers: 0, students: 0, admins: 0, classes: 0,
        })),
      );
      const Wrapper = withQueryClient();
      render(<Wrapper><Sidebar /></Wrapper>);
      expect(await screen.findByRole("link", { name: /Dashboard/ })).toBeInTheDocument();
      expect(await screen.findByRole("link", { name: /Classes/ })).toBeInTheDocument();
      expect(screen.queryByRole("link", { name: /Courses/ })).toBeNull();
    });
  }
});
