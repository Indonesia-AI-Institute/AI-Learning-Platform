import { describe, it, expect, mock } from "bun:test";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { withQueryClient } from "./testUtils";

const push = mock();
mock.module("next/navigation", () => ({
  usePathname: () => "/classes",
  useRouter: () => ({ push, replace: mock(), refresh: mock() }),
}));
mock.module("@/components/layout/Sidebar", () => ({ Sidebar: () => null }));

const { StudentClassesScreen } = await import("@/components/classes/StudentClassesScreen");
const API = "http://localhost:8000/api/v1";

const klass = (id: string, name: string, state: string, teacher: string) => ({
  id, code: `CLS-${id}`, name, description: `${name} description`, owner_id: "t", owner: { id: "t", full_name: teacher },
  start_date: "2026-07-13", end_date: "2026-12-18", state, created_at: null,
});
const CLASSES: Record<string, ReturnType<typeof klass>> = {
  a: klass("a", "Physics 11-A", "active", "Hendra Wijaya"),
  b: klass("b", "Physics 10-D", "ended", "Siti Rahma"),
};
const TASKS: Record<string, { my_status: string }[]> = {
  a: [{ my_status: "completed" }, { my_status: "in_progress" }, { my_status: "not_started" }],
  b: [{ my_status: "completed" }],
};

function useApi() {
  server.use(
    http.get(`${API}/enrollments/me`, () =>
      HttpResponse.json(Object.keys(CLASSES).map((id) => ({ id: `e-${id}`, student_id: "s", class_id: id, enrolled_at: "" })))),
    http.get(`${API}/classes/:id`, ({ params }) => HttpResponse.json(CLASSES[params.id as string])),
    http.get(`${API}/tasks/class/:id`, ({ params }) =>
      HttpResponse.json(TASKS[params.id as string].map((t, i) => ({ id: `${params.id}-${i}`, title: "T", class_id: params.id, agent_id: "g", ...t })))),
  );
}

function renderScreen() {
  const Wrapper = withQueryClient();
  return render(<Wrapper><StudentClassesScreen /></Wrapper>);
}

describe("StudentClassesScreen", () => {
  it("shows the PRD empty text with Join class before joining (PRD p.34)", async () => {
    server.use(http.get(`${API}/enrollments/me`, () => HttpResponse.json([])));
    renderScreen();
    expect(await screen.findByText("You have not joined a class. Enter the code from your teacher.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Join class" })).toBeInTheDocument();
  });

  it("shows each class as a tile with teacher, dates and task counts (PRD S-3)", async () => {
    useApi();
    renderScreen();
    const tile = await screen.findByRole("article", { name: "Physics 11-A" });
    expect(tile).toHaveTextContent("Teacher Hendra Wijaya");
    expect(tile).toHaveTextContent("13 Jul 2026");
    expect(tile).toHaveTextContent("1 / 3tasks completed");
    expect(tile).toHaveTextContent("2tasks open");
    expect(within(tile).getByRole("link", { name: "Open class" })).toHaveAttribute("href", "/classes/a");
  });

  it("filters by state and searches by teacher", async () => {
    const user = userEvent.setup();
    useApi();
    renderScreen();
    await screen.findByRole("article", { name: "Physics 11-A" });
    await user.click(screen.getByRole("button", { name: "Ended 1" }));
    expect(screen.queryByRole("article", { name: "Physics 11-A" })).toBeNull();
    expect(screen.getByRole("article", { name: "Physics 10-D" })).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Reset" }));
    await user.type(screen.getByRole("searchbox", { name: "Search classes" }), "hendra");
    await user.click(screen.getByRole("button", { name: "Search" }));
    expect(screen.getByRole("article", { name: "Physics 11-A" })).toBeInTheDocument();
    expect(screen.queryByRole("article", { name: "Physics 10-D" })).toBeNull();
  });

  it("joins with a code and opens the class (PRD SS-1)", async () => {
    const user = userEvent.setup();
    useApi();
    server.use(http.post(`${API}/enrollments/join`, () =>
      HttpResponse.json({ id: "e-n", student_id: "s", class_id: "new", enrolled_at: "" }, { status: 201 })));
    renderScreen();
    await user.click(await screen.findByRole("button", { name: "Join a class" }));
    await user.type(screen.getByLabelText("Invitation code"), "abcd2345");
    await user.click(screen.getByRole("button", { name: "Join class" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/classes/new"));
  });
});
