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

// Below lg there is no room beside the chat (WP-17): the rail opens the
// panel over it, and Escape or Hide closes it with focus back on the rail.
describe("ChatTaskPanel below lg (NFR tablet width)", () => {
  const narrow = (fn: () => Promise<void>) => async () => {
    const real = window.matchMedia;
    window.matchMedia = ((q: string) => ({ matches: false, media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia;
    try { await fn(); } finally { window.matchMedia = real; }
  };
  const cases: { name: string; close: (user: ReturnType<typeof userEvent.setup>) => Promise<void> }[] = [
    { name: "Escape closes it", close: (user) => user.keyboard("{Escape}") },
    { name: "Hide closes it", close: (user) => user.click(screen.getByRole("button", { name: "Hide task info" })) },
  ];
  for (const c of cases) {
    it(c.name, narrow(async () => {
      const user = userEvent.setup();
      render(<ChatTaskPanel open={false} onToggle={() => { throw new Error("not on a narrow screen"); }} task={task}
        className="Physics 11-A" teacher="Hendra Wijaya" messages={8} startedAt="2026-12-10T03:02:00Z" />);
      const rail = screen.getByRole("button", { name: "Show task info" });
      await user.click(rail);
      const dialog = screen.getByRole("dialog", { name: "Task info" });
      expect(dialog).toHaveTextContent("Inclined planes");
      expect(screen.getByRole("button", { name: "Hide task info" })).toHaveFocus();
      await c.close(user);
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(rail).toHaveFocus();
    }));
  }
});
