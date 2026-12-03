import { describe, it, expect, mock } from "bun:test";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";

function renderDialog(props: Partial<React.ComponentProps<typeof ConfirmDialog>> = {}) {
  const onOpenChange = mock();
  const onConfirm = mock();
  render(
    <ConfirmDialog
      open
      onOpenChange={onOpenChange}
      title="Delete this session?"
      description="Its messages are removed and cannot be recovered."
      confirmLabel="Delete session"
      onConfirm={onConfirm}
      destructive
      {...props}
    />
  );
  return { onOpenChange, onConfirm };
}

describe("ConfirmDialog", () => {
  it("names the dialog by its title and states the consequence", () => {
    renderDialog();
    const dialog = screen.getByRole("alertdialog", { name: "Delete this session?" });
    expect(dialog).toHaveTextContent("Its messages are removed and cannot be recovered.");
  });

  it("asks to close when Cancel is clicked, without confirming", async () => {
    const user = userEvent.setup();
    const { onOpenChange, onConfirm } = renderDialog();

    await user.click(screen.getByRole("button", { name: "Cancel" }));

    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(onConfirm).not.toHaveBeenCalled();
  });

  it("confirms without closing itself, so a failed action can keep it open", async () => {
    const user = userEvent.setup();
    const { onOpenChange, onConfirm } = renderDialog();

    await user.click(screen.getByRole("button", { name: "Delete session" }));

    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(onOpenChange).not.toHaveBeenCalled();
  });

  it("disables both buttons while the action is pending", () => {
    renderDialog({ pending: true });
    expect(screen.getByRole("button", { name: "Cancel" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Delete session" })).toBeDisabled();
  });

  it("renders nothing while closed", () => {
    renderDialog({ open: false });
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });
});
