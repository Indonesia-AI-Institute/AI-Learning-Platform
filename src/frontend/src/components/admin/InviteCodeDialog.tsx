"use client";

import { useEffect, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { Copy, RefreshCw } from "lucide-react";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { getErrorMessage } from "@/lib/errors";
import { classRoutes } from "@/hooks/useCatalog";
import type { AdminClass, ClassScope } from "@/types/catalog.types";

export function InviteCodeDialog({ scope = "admin", klass, onOpenChange }: {
  scope?: ClassScope; klass: AdminClass | null; onOpenChange: (open: boolean) => void;
}) {
  return (
    <Dialog open={klass !== null} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[480px] p-5">
        {klass && <InviteBody key={klass.id} scope={scope} klass={klass} />}
      </DialogContent>
    </Dialog>
  );
}

// 0 once expired; otherwise the nearest whole minute, at least 1. Rounding
// up would show a fresh 10-minute code as 11: `now` is read before the
// code arrives.
function minutesLeft(expires: string, now: number) {
  const ms = new Date(expires).getTime() - now;
  return ms <= 0 ? 0 : Math.max(1, Math.round(ms / 60_000));
}

// Opening the dialog shows the class's current code, or makes one; "New
// code" replaces it, which stops the old one working.
function InviteBody({ scope, klass }: { scope: ClassScope; klass: AdminClass }) {
  const invite = useMutation({ mutationFn: (renew: boolean) => classRoutes(scope).inviteCode(klass.id, renew) });
  const [copied, setCopied] = useState(false);
  const [now, setNow] = useState(() => Date.now());
  const { mutate } = invite;

  useEffect(() => { mutate(false, { onSuccess: () => setNow(Date.now()) }); }, [mutate]);
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 15_000);
    return () => clearInterval(t);
  }, []);

  const code = invite.data;
  const left = code ? minutesLeft(code.expires_at, now) : null;
  const copy = async () => {
    if (!code) return;
    try {
      await navigator.clipboard.writeText(code.code);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setCopied(false);
    }
  };

  // Layout from the design; the code's length and lifetime are the PRD's
  // (8 characters, 10 minutes; D-008), so the time left is counted, not fixed.
  return (
    <div className="flex flex-col gap-3">
      <DialogHeader>
        <DialogTitle>Invitation code</DialogTitle>
        <DialogDescription>{klass.name}</DialogDescription>
      </DialogHeader>
      <div className="flex flex-col items-center gap-1 rounded-lg bg-accent px-3 py-[18px] text-accent-foreground">
        <span className="font-mono text-2xs font-medium uppercase tracking-[0.06em]">Temporary code</span>
        <p data-testid="invite-code" className="font-mono text-[28px] font-medium tracking-[0.12em]" aria-live="polite">
          {invite.isPending ? "········" : code?.code ?? "————————"}
        </p>
        <span className="text-xs">
          {left === null ? " " : left > 0 ? `Valid for ${left} more minute${left === 1 ? "" : "s"}` : "Expired. Make a new code."}
        </span>
      </div>
      <p className="text-sm leading-normal text-ink-body">
        Share this code with students. They enter it after signing in to join this class. Making a new code stops the old one from working.
      </p>
      {invite.error && <Alert variant="error">{getErrorMessage(invite.error, "The code could not be made.")}</Alert>}
      {klass.state === "ended" && (
        <Alert variant="warning">This class has ended, so students cannot join it. Extend its end date to invite students.</Alert>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="secondary" onClick={() => invite.mutate(true, { onSuccess: () => setNow(Date.now()) })} disabled={invite.isPending}>
          <RefreshCw />New code
        </Button>
        <Button className="min-w-32" onClick={copy} disabled={!code || left === 0}><Copy />{copied ? "Copied" : "Copy code"}</Button>
      </div>
    </div>
  );
}
