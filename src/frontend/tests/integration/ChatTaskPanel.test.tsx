import { describe, it, expect } from "bun:test";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { ChatTaskPanel } from "@/components/chat/ChatTaskPanel";
import type { Task } from "@/types/task.types";

const task = {
  id: "t1", title: "Inclined planes", description: "<p>Explain how the motion of a ball on a ramp depends on the angle.</p>",
  due_date: "2026-12-21T16:59:00Z", class_id: "k1", agent_id: "g",
} as Task;

function Harness() {
  const [open, setOpen] = useState(true);
  return (
    <ChatTaskPanel open={open} onToggle={() => setOpen((v) => !v)} task={task} className="Physics 11-A"
      teacher="Hendra Wijaya" messages={8} startedAt="2026-12-10T03:02:00Z" />
  );
}

describe("ChatTaskPanel (PRD S-10)", () => {
  it("shows the instructions, then Due, Messages, Started and Teacher", () => {
    render(<Harness />);
    const panel = screen.getByRole("complementary", { name: "Task info" });
    expect(panel).toHaveTextContent("Inclined planes");
    expect(panel).toHaveTextContent("Physics 11-A · Due Mon 21 Dec");
    expect(panel).toHaveTextContent("Explain how the motion of a ball on a ramp depends on the angle.");
    expect(panel).toHaveTextContent("Messages8");
    expect(panel).toHaveTextContent("StartedThu 10 Dec, 10:02");
    expect(panel).toHaveTextContent("TeacherHendra Wijaya");
  });

  it("collapses to a narrow strip and opens again", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    await user.click(screen.getByRole("button", { name: "Hide task info" }));
    expect(screen.queryByText("Inclined planes")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Show task info" }));
    expect(screen.getByText("Inclined planes")).toBeInTheDocument();
  });
});
