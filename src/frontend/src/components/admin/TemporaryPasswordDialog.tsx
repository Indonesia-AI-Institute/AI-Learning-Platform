"use client";

import { useState } from "react";
import { Check, Copy } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import type { UserWithPassword } from "@/types/admin.types";

interface TemporaryPasswordDialogProps {
  /** The result to show; null keeps the dialog closed. */
  result: UserWithPassword | null;
  /** "created" after adding a user, "reset" after a password reset. */
  reason: "created" | "reset";
  onClose: () => void;
}

// The API returns a temporary password once and never again, so the admin
// copies it here and hands it over; its owner must replace it at sign-in.
export function TemporaryPasswordDialog({ result, reason, onClose }: TemporaryPasswordDialogProps) {
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    if (!result) return;
    await navigator.clipboard.writeText(result.temporary_password);
    setCopied(true);
  };

  return (
    <Dialog
      open={result !== null}
      onOpenChange={(open) => {
        if (!open) {
          setCopied(false);
          onClose();
        }
      }}
    >
      <DialogContent className="gap-4 p-5" onInteractOutside={(e) => e.preventDefault()}>
        <DialogHeader>
          <DialogTitle>{reason === "created" ? "Account created" : "Password reset"}</DialogTitle>
          <DialogDescription>
            Give this temporary password to {result?.user.full_name}. They must set a new one when
            they sign in. It is shown only once.
          </DialogDescription>
        </DialogHeader>
        {result && (
          <div className="flex flex-col gap-1.5">
            <span className="type-label">Temporary password for {result.user.email}</span>
            <div className="flex items-center gap-2">
              <code className="flex h-12 flex-1 items-center rounded-md border border-border bg-background px-3 font-mono text-base tracking-[0.06em] select-all">
                {result.temporary_password}
              </code>
              <Button variant="secondary" className="h-12" onClick={copy}>
                {copied ? <Check /> : <Copy />}
                {copied ? "Copied" : "Copy"}
              </Button>
            </div>
          </div>
        )}
        <div className="flex justify-end">
          <Button onClick={() => { setCopied(false); onClose(); }}>Done</Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
