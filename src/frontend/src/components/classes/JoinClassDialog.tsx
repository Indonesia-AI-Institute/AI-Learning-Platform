"use client";

import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";

import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { normalizeInviteCode } from "@/lib/catalog";
import { getErrorMessage } from "@/lib/errors";
import { catalogService } from "@/services/catalog.service";

// PRD SS-1: one message for a code that is wrong, unknown or expired.
export const BAD_CODE = "This code is not valid. Ask your teacher for a new one.";

// Join with an invitation code (PRD SS-1). A valid code opens the class,
// also when the student is already in it (the API returns the enrollment).
export function JoinClassDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);

  const join = useMutation({
    mutationFn: (value: string) => catalogService.joinWithCode(value),
    onSuccess: (enrollment) => {
      queryClient.invalidateQueries({ queryKey: ["myEnrollments"] });
      queryClient.invalidateQueries({ queryKey: ["enrolledClasses"] });
      onOpenChange(false);
      router.push(`/classes/${enrollment.class_id}`);
    },
    onError: (err: unknown) => setError(getErrorMessage(err, BAD_CODE)),
  });

  const close = (next: boolean) => {
    if (!next) {
      setCode("");
      setError(null);
      join.reset();
    }
    onOpenChange(next);
  };

  const submit = () => {
    if (!code.trim()) return setError("Enter the invitation code from your teacher.");
    const value = normalizeInviteCode(code);
    if (!value) return setError(BAD_CODE);
    setError(null);
    join.mutate(value);
  };

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className="max-w-[440px] p-5">
        <form className="flex flex-col gap-3.5" onSubmit={(e) => { e.preventDefault(); submit(); }} noValidate>
          <DialogHeader>
            <DialogTitle>Join a class</DialogTitle>
            <DialogDescription className="text-ink-body">
              Enter the invitation code your teacher gave you. Codes are temporary, so ask your teacher for a new one if it has expired.
            </DialogDescription>
          </DialogHeader>
          <div className="flex flex-col gap-1">
            <Label htmlFor="join-code">Invitation code</Label>
            <Input
              id="join-code"
              autoComplete="off"
              placeholder="8-character code"
              maxLength={12}
              className="font-mono tracking-[0.04em]"
              aria-invalid={error ? true : undefined}
              aria-describedby={error ? "join-code-error" : undefined}
              value={code}
              onChange={(e) => { setCode(e.target.value); setError(null); }}
            />
            {error && <span id="join-code-error" role="alert" className="text-xs text-destructive">{error}</span>}
          </div>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="secondary" onClick={() => close(false)}>Cancel</Button>
            <Button type="submit" disabled={join.isPending}>{join.isPending ? "Joining..." : "Join class"}</Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
