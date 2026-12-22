"use client"

import * as React from "react"
import { AlertDialog as AlertDialogPrimitive } from "radix-ui"

import { Button } from "@/components/ui/button"
import { useReturnFocus } from "@/components/ui/use-return-focus"

interface ConfirmDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** A question, e.g. "Delete this class?" */
  title: string
  /** One sentence stating the consequence. */
  description: React.ReactNode
  confirmLabel: string
  cancelLabel?: string
  onConfirm: () => void
  /** Uses the filled red button for delete/reject actions. */
  destructive?: boolean
  /** Disables both buttons while the confirmed action runs. */
  pending?: boolean
  /** Disables only the confirm button, when the action cannot run yet. */
  confirmDisabled?: boolean
  /** Optional element that opens the dialog, e.g. a Delete button. */
  trigger?: React.ReactNode
}

// Confirmation for destructive and irreversible actions. The confirm button
// does not close the dialog by itself: close it from `onConfirm` (or when the
// mutation it starts settles) so a failure can keep it open.
function ConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel,
  cancelLabel = "Cancel",
  onConfirm,
  destructive = false,
  pending = false,
  confirmDisabled = false,
  trigger,
}: ConfirmDialogProps) {
  const focus = useReturnFocus(undefined, undefined)
  return (
    <AlertDialogPrimitive.Root open={open} onOpenChange={onOpenChange}>
      {trigger && (
        <AlertDialogPrimitive.Trigger asChild>{trigger}</AlertDialogPrimitive.Trigger>
      )}
      <AlertDialogPrimitive.Portal>
        <AlertDialogPrimitive.Overlay
          data-slot="confirm-dialog-overlay"
          className="fixed inset-0 z-50 bg-overlay data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0"
        />
        <AlertDialogPrimitive.Content
          data-slot="confirm-dialog"
          {...focus}
          className="fixed top-1/2 left-1/2 z-50 flex w-[calc(100%-2rem)] max-w-[400px] -translate-x-1/2 -translate-y-1/2 flex-col gap-2.5 rounded-xl bg-card p-5 text-sm shadow-modal data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95"
        >
          <AlertDialogPrimitive.Title className="font-display text-[17px] font-semibold text-foreground">
            {title}
          </AlertDialogPrimitive.Title>
          {/* A div, not Radix's default p: a description may hold a list (AS-3). */}
          <AlertDialogPrimitive.Description asChild>
            <div className="leading-normal text-ink-subtle">{description}</div>
          </AlertDialogPrimitive.Description>
          <div className="mt-1.5 flex justify-end gap-2">
            <AlertDialogPrimitive.Cancel asChild>
              <Button variant="secondary" disabled={pending}>
                {cancelLabel}
              </Button>
            </AlertDialogPrimitive.Cancel>
            <Button
              variant={destructive ? "destructive-solid" : "default"}
              disabled={pending || confirmDisabled}
              onClick={onConfirm}
            >
              {confirmLabel}
            </Button>
          </div>
        </AlertDialogPrimitive.Content>
      </AlertDialogPrimitive.Portal>
    </AlertDialogPrimitive.Root>
  )
}

export { ConfirmDialog }
export type { ConfirmDialogProps }
