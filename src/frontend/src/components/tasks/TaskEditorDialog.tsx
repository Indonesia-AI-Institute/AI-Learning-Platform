"use client";

import { useState } from "react";

import { TaskEditorForm, type TaskEditorFormProps } from "@/components/tasks/TaskEditorForm";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";

interface TaskEditorDialogProps extends Pick<TaskEditorFormProps, "classId" | "task" | "onSubmit" | "onReload"> {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  className?: string;
}

/** New task / Edit task, 720 px (PRD T-8). Closing with unsaved changes
 *  asks first. */
export function TaskEditorDialog({ open, onOpenChange, classId, task, onSubmit, onReload, className }: TaskEditorDialogProps) {
  const [dirty, setDirty] = useState(false);
  const [confirming, setConfirming] = useState(false);
  // The editor's balloons render here, inside the modal (ui.overlayContainer).
  const [overlay, setOverlay] = useState<HTMLDivElement | null>(null);

  const requestClose = () => (dirty ? setConfirming(true) : onOpenChange(false));
  const close = () => {
    setConfirming(false);
    setDirty(false);
    onOpenChange(false);
  };

  return (
    <>
      <Dialog open={open} onOpenChange={(next) => (next ? onOpenChange(true) : requestClose())}>
        <DialogContent
          className="max-h-[calc(100vh-2rem)] max-w-[720px] overflow-y-auto p-5"
          // Radix hears Escape first (capture phase); while a CKEditor balloon
          // (link form, image toolbar) is open, Escape is CKEditor's, to
          // close that balloon, not the dialog.
          onEscapeKeyDown={(e) => {
            if (overlay?.querySelector(".ck-balloon-panel_visible:not(.ck-powered-by-balloon)")) e.preventDefault();
          }}
        >
          <DialogHeader className="mb-2">
            <DialogTitle>{task ? "Edit task" : "New task"}</DialogTitle>
            <DialogDescription>{className ? `In ${className}.` : "Students see the instructions; the tutor agent decides how the AI helps."}</DialogDescription>
          </DialogHeader>
          <div ref={setOverlay} className="task-editor-overlay fixed top-0 left-0 z-[60]" />
          {open && overlay && (
            <TaskEditorForm
              // A reload brings a newer task: start the form again from it.
              key={task?.updated_at ?? "form"}
              classId={classId}
              task={task}
              overlay={overlay}
              onDirtyChange={setDirty}
              onCancel={requestClose}
              onReload={onReload && (async () => {
                await onReload();
                setDirty(false);
              })}
              onSubmit={async (values) => {
                await onSubmit(values);
                close();
              }}
            />
          )}
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title="Discard changes?"
        description="Your changes to this task will be lost."
        confirmLabel="Discard"
        cancelLabel="Keep editing"
        destructive
        onConfirm={close}
      />
    </>
  );
}
