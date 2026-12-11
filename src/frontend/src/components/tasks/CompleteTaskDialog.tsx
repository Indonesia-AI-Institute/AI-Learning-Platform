"use client";

import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { useCompleteTask } from "@/hooks/useTaskChat";
import { getErrorMessage } from "@/lib/errors";
import { COMPLETE_CONFIRM } from "@/lib/taskStatus";

interface CompleteTaskDialogProps {
  chatId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

/** The confirmation of Complete task (S-6, SS-4). */
export function CompleteTaskDialog({ chatId, open, onOpenChange }: CompleteTaskDialogProps) {
  const complete = useCompleteTask();
  const close = (next: boolean) => {
    if (!next) complete.reset();
    onOpenChange(next);
  };
  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className="max-w-[440px] p-5">
        <DialogHeader>
          <DialogTitle>Complete task</DialogTitle>
          <DialogDescription>{COMPLETE_CONFIRM}</DialogDescription>
        </DialogHeader>
        {complete.isError && (
          <p role="alert" className="text-sm text-destructive">
            {getErrorMessage(complete.error, "The task could not be completed. Try again.")}
          </p>
        )}
        <div className="flex justify-end gap-2 pt-2">
          <Button variant="secondary" size="sm" onClick={() => close(false)}>
            Cancel
          </Button>
          <Button
            size="sm"
            disabled={complete.isPending}
            onClick={() => complete.mutate(chatId, { onSuccess: () => close(false) })}
          >
            {complete.isPending ? "Completing..." : "Complete task"}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
