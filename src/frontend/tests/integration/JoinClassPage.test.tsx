import { describe, it, expect, mock } from "bun:test";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { withQueryClient } from "./testUtils";

const push = mock();
mock.module("next/navigation", () => ({
  usePathname: () => "/enrollments/join",
  useRouter: () => ({ push, replace: mock(), refresh: mock() }),
}));
mock.module("@/components/layout/Sidebar", () => ({ Sidebar: () => null }));

const { default: JoinClassPage } = await import("@/app/(dashboard)/enrollments/join/page");
const API = "http://localhost:8000/api/v1";
const SS1 = "This code is not valid. Ask your teacher for a new one.";

function renderPage() {
  const Wrapper = withQueryClient();
  return render(<Wrapper><JoinClassPage /></Wrapper>);
}

describe("JoinClassPage", () => {
  it("refuses a code that cannot be one without asking the API (PRD SS-1)", async () => {
    const user = userEvent.setup();
    let asked = false;
    server.use(http.post(`${API}/enrollments/join`, () => { asked = true; return HttpResponse.json({}); }));
    renderPage();
    await user.type(screen.getByLabelText("Invitation code"), "ABC-234");
    await user.click(screen.getByRole("button", { name: "Join class" }));
    expect(await screen.findByText(SS1)).toBeInTheDocument();
    expect(asked).toBe(false);
  });

  it("sends the code in the API's form and opens the class (PRD SS-1)", async () => {
    const user = userEvent.setup();
    let body: unknown = null;
    server.use(http.post(`${API}/enrollments/join`, async ({ request }) => {
      body = await request.json();
      return HttpResponse.json({ id: "e-1", student_id: "s-1", class_id: "k-1" }, { status: 201 });
    }));
    renderPage();
    await user.type(screen.getByLabelText("Invitation code"), "abcd 2345");
    await user.click(screen.getByRole("button", { name: "Join class" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/classes/k-1"));
    expect(body).toEqual({ code: "ABCD2345" });
  });

  it("shows the API's SS-1 message for an unknown or expired code", async () => {
    const user = userEvent.setup();
    server.use(http.post(`${API}/enrollments/join`, () => HttpResponse.json({ detail: SS1 }, { status: 404 })));
    renderPage();
    await user.type(screen.getByLabelText("Invitation code"), "ZZZZ2345");
    await user.click(screen.getByRole("button", { name: "Join class" }));
    expect(await screen.findByText(SS1)).toBeInTheDocument();
  });
});
