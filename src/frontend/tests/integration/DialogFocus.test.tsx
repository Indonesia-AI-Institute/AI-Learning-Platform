import { describe, it, expect } from "bun:test";
import { useState } from "react";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";

// WCAG 2.4.3 (WP-13b): most dialogs here are opened by a plain button that
// sets `open`, not by a Radix Trigger, so focus fell to the page body when
// they closed. Each kind must give focus back to the button that opened it.
function PlainDialog() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>Open</button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent aria-describedby={undefined}>
          <DialogTitle>Add user</DialogTitle>
          <input aria-label="Name" />
        </DialogContent>
      </Dialog>
    </>
  );
}

function PlainConfirm() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>Open</button>
      <ConfirmDialog open={open} onOpenChange={setOpen} title="Suspend?" description="They are signed out."
        confirmLabel="Suspend" onConfirm={() => setOpen(false)} />
    </>
  );
}

const cases = [
  { name: "Dialog", ui: <PlainDialog />, role: "dialog" as const },
  { name: "ConfirmDialog", ui: <PlainConfirm />, role: "alertdialog" as const },
];

describe("dialogs give focus back to their opener", () => {
  for (const c of cases) {
    it(`${c.name}: Escape returns focus to the button that opened it`, async () => {
      const user = userEvent.setup();
      render(c.ui);
      const opener = screen.getByRole("button", { name: "Open" });
      await user.click(opener);
      await screen.findByRole(c.role);
      await user.keyboard("{Escape}");
      await waitFor(() => expect(screen.queryByRole(c.role)).toBeNull());
      await waitFor(() => expect(document.activeElement).toBe(opener));
    });
  }
});
