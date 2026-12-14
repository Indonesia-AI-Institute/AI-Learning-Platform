import { describe, it, expect } from "bun:test";
import { render, screen, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { server } from "../mocks/server";
import { StudentDashboard } from "@/components/dashboard/StudentDashboard";
import type { LiteracyTestView, StudentDashboardData } from "@/types/literacy.types";
import { withQueryClient } from "./testUtils";

// The student Dashboard (D-019): tiles, Upcoming tasks and Recent chats;
// the literacy score only once final.

const URL = "http://localhost:8000/api/v1/student/dashboard";

const submitted = (final: boolean): LiteracyTestView => ({
  state: "submitted",
  ready: true,
  questions: [],
  result: {
    mc_score: 7, mc_max: 10, essay_score: final ? 7 : null, essay_max: 10, blank: 0,
    final, total: final ? 70 : null, submitted_at: "2026-12-11T03:00:00Z",
  },
});

function data(over: Partial<StudentDashboardData> = {}): StudentDashboardData {
  return {
    active_classes: 3,
    ongoing_tasks: 4,
    literacy: submitted(true),
    upcoming_tasks: [
      { id: "t1", title: "Task 4: Inclined planes", class_id: "c1", class_name: "Physics 11-A", due_date: "2026-12-23T16:59:00Z" },
    ],
    recent_chats: [
      { session_id: "s1", task_id: "t1", task_title: "Task 4: Inclined planes", class_id: "c1", class_name: "Physics 11-A", messages: 8, at: "2026-12-11T03:08:00Z" },
    ],
    ...over,
  };
}

function renderDashboard(body: StudentDashboardData) {
  server.use(http.get(URL, () => HttpResponse.json(body)));
  const Wrapper = withQueryClient();
  return render(
    <Wrapper>
      <StudentDashboard fullName="Rani Putri" />
    </Wrapper>
  );
}

function tile(title: string) {
  return screen.getByText(title).parentElement as HTMLElement;
}

describe("StudentDashboard", () => {
  it("greets the student by first name", () => {
    renderDashboard(data());
    expect(screen.getByText("Welcome back, Rani.")).toBeInTheDocument();
  });

  it("shows the tiles and both lists", async () => {
    renderDashboard(data());
    expect(await screen.findByText("Physics 11-A")).toBeInTheDocument();
    expect(within(tile("Active classes")).getByText("3")).toBeInTheDocument();
    expect(within(tile("Ongoing tasks")).getByText("4")).toBeInTheDocument();
    expect(within(tile("Literacy test")).getByText("70%")).toBeInTheDocument();
    expect(screen.getByText("Graded · Multiple choice 7/10 · Essay 7/10")).toBeInTheDocument();
    expect(screen.getByText("Physics 11-A · 8 messages")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Continue latest chat" })).toHaveAttribute("href", "/chat/s1");
  });

  it("hides the score while essays are graded (D-019)", async () => {
    renderDashboard(data({ literacy: submitted(false) }));
    expect(await screen.findByText("Grading")).toBeInTheDocument();
    expect(screen.queryByText("70%")).not.toBeInTheDocument();
    expect(screen.getByText("Submitted · essays are being graded")).toBeInTheDocument();
  });

  it("shows empty lists", async () => {
    renderDashboard(data({ upcoming_tasks: [], recent_chats: [] }));
    expect(await screen.findByText("No upcoming tasks.")).toBeInTheDocument();
    expect(screen.getByText("No chats yet.")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Continue latest chat" })).not.toBeInTheDocument();
  });

  it("says when it cannot load", async () => {
    server.use(http.get(URL, () => HttpResponse.json({ detail: "boom" }, { status: 500 })));
    const Wrapper = withQueryClient();
    render(<Wrapper><StudentDashboard fullName="Rani Putri" /></Wrapper>);
    expect(await screen.findByText("The dashboard could not be loaded. Please try again.")).toBeInTheDocument();
  });
});
