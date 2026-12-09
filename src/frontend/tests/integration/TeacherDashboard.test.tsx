import { describe, it, expect } from "bun:test";
import { render, screen, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { withQueryClient } from "./testUtils";

const { TeacherDashboard } = await import("@/components/dashboard/TeacherDashboard");

const URL = "http://localhost:8000/api/v1/teacher/dashboard";

function data(over: Record<string, unknown> = {}) {
  return {
    classes: 3,
    classes_by_state: { active: 2, upcoming: 1 },
    students: 74,
    chats_today: 12,
    literacy_average: 71,
    literacy_count: 40,
    my_classes: [
      { id: "k-1", name: "Physics 11-A", description: "Morning group", state: "active", tasks: 24, students: 28 },
      { id: "k-2", name: "Physics 11-B", description: null, state: "upcoming", tasks: 1, students: 1 },
    ],
    recent_chats: [
      { session_id: "s-1", student_name: "Rani Putri", task_title: "Task 4: Inclined planes", class_name: "Physics 11-A", at: new Date().toISOString() },
    ],
    ...over,
  };
}

function renderDashboard() {
  const Wrapper = withQueryClient();
  return render(<Wrapper><TeacherDashboard /></Wrapper>);
}

describe("TeacherDashboard (D-013)", () => {
  it("shows the four tiles, the teacher's classes and recent chats", async () => {
    server.use(http.get(URL, () => HttpResponse.json(data())));
    renderDashboard();

    expect(await screen.findByText("2 active, 1 upcoming")).toBeInTheDocument();
    expect(screen.getByText("74")).toBeInTheDocument();
    expect(screen.getByText("12")).toBeInTheDocument();
    expect(screen.getByText("71")).toBeInTheDocument();
    expect(screen.getByText("40 submitted tests")).toBeInTheDocument();

    const classes = screen.getByRole("region", { name: "My classes" });
    const first = within(classes).getByRole("link", { name: /Physics 11-A/ });
    expect(first).toHaveAttribute("href", "/classes/k-1");
    expect(within(first).getByText("Morning group · 24 tasks")).toBeInTheDocument();
    expect(within(first).getByText("28 students")).toBeInTheDocument();
    // No description: the state stands in; counts of one are singular.
    expect(within(classes).getByText("Upcoming · 1 task")).toBeInTheDocument();
    expect(within(classes).getByText("1 student")).toBeInTheDocument();
    expect(within(classes).getByRole("link", { name: "View all" })).toHaveAttribute("href", "/classes");

    const chats = screen.getByRole("region", { name: "Recent student chats" });
    expect(within(chats).getByText("Rani Putri")).toBeInTheDocument();
    expect(within(chats).getByText("Task 4: Inclined planes")).toBeInTheDocument();
    expect(within(chats).getByText(/^Today, \d{2}:\d{2}$/)).toBeInTheDocument();
  });

  it("shows empty lists and no literacy average for a new teacher", async () => {
    server.use(http.get(URL, () => HttpResponse.json(data({
      classes: 0, classes_by_state: {}, students: 0, chats_today: 0,
      literacy_average: null, literacy_count: 0, my_classes: [], recent_chats: [],
    }))));
    renderDashboard();

    expect(await screen.findByText("No classes yet.")).toBeInTheDocument();
    expect(screen.getByText("No student chats yet.")).toBeInTheDocument();
    expect(screen.getByText("No classes yet")).toBeInTheDocument();
    expect(screen.getByText("Submitted tests")).toBeInTheDocument();
  });

  it("says when the dashboard cannot be loaded", async () => {
    server.use(http.get(URL, () => HttpResponse.json({ detail: "boom" }, { status: 500 })));
    renderDashboard();
    expect(await screen.findByText("The dashboard could not be loaded. Please try again.")).toBeInTheDocument();
  });
});
