"use client";

import { useId, useState } from "react";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useClassMutations } from "@/hooks/useCatalog";
import { copyName, copyNote } from "@/lib/catalog";
import { getErrorMessage } from "@/lib/errors";
import type { AdminClass } from "@/types/catalog.types";

interface CopyClassDialogProps {
  /** The class to copy; null closed. */
  source: AdminClass | null;
  onOpenChange: (open: boolean) => void;
  onCopied?: () => void;
}

export function CopyClassDialog({ source, onOpenChange, onCopied }: CopyClassDialogProps) {
  return (
    <Dialog open={source !== null} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[560px] p-5">
        {source && <CopyBody key={source.id} source={source} close={() => onOpenChange(false)} onCopied={onCopied} />}
      </DialogContent>
    </Dialog>
  );
}

// A teacher's copy of any school class (PRD TS-2, T-3), layout from the
// Teacher-Classes design: the teacher owns the copy, so there is no
// picker; the source's description comes along, so the request leaves it
// out. Plain dates and the PRD's default name and note (D-017).
function CopyBody({ source, close, onCopied }: { source: AdminClass; close: () => void; onCopied?: () => void }) {
  const ids = { name: useId(), starts: useId(), ends: useId() };
  const { copy } = useClassMutations("teacher");
  const [name, setName] = useState(() => copyName(source.name));
  const [starts, setStarts] = useState("");
  const [ends, setEnds] = useState("");
  const [tried, setTried] = useState(false);

  const trimmed = name.trim();
  const errors = {
    name: trimmed.length < 3 || trimmed.length > 80 ? "Name must be 3 to 80 characters." : null,
    starts: !starts ? "Choose the start date." : null,
    ends: !ends ? "Choose the end date." : starts && ends < starts ? "End date must be on or after the start date." : null,
  };
  const shown = (k: keyof typeof errors) => (tried ? errors[k] : null);
  const field = (key: keyof typeof errors, id: string) => ({
    id,
    "aria-invalid": !!shown(key),
    "aria-describedby": shown(key) ? `${id}-error` : undefined,
  });
  const error = (key: keyof typeof errors, id: string) =>
    shown(key) && <p id={`${id}-error`} className="text-xs text-destructive">{shown(key)}</p>;

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (Object.values(errors).some(Boolean)) return;
    copy.mutate(
      { id: source.id, data: { name: trimmed, start_date: starts, end_date: ends } },
      { onSuccess: () => { close(); onCopied?.(); } },
    );
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-3" noValidate>
      <DialogHeader>
        <DialogTitle>Copy a class</DialogTitle>
        <DialogDescription>Create your own class from this one. You become its owner and can edit everything.</DialogDescription>
      </DialogHeader>
      <div className="flex flex-col gap-0.5 rounded-lg bg-accent px-3 py-2.5 text-accent-foreground">
        <span className="font-mono text-2xs font-medium uppercase tracking-[0.06em]">Copying</span>
        <span className="font-display text-[15px] font-semibold">{source.name}</span>
        <span className="text-xs">by {source.owner.full_name}</span>
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={ids.name}>New class name</Label>
        <Input {...field("name", ids.name)} maxLength={80} value={name} onChange={(e) => setName(e.target.value)} />
        {error("name", ids.name)}
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor={ids.starts}>Start date</Label>
          <Input type="date" {...field("starts", ids.starts)} value={starts} onChange={(e) => setStarts(e.target.value)} />
          {error("starts", ids.starts)}
        </div>
        <div className="space-y-1.5">
          <Label htmlFor={ids.ends}>End date</Label>
          <Input type="date" {...field("ends", ids.ends)} value={ends} onChange={(e) => setEnds(e.target.value)} />
          {error("ends", ids.ends)}
        </div>
      </div>
      <p className="text-xs leading-normal text-ink-subtle">{copyNote(source)}</p>
      {copy.error && <Alert variant="error">{getErrorMessage(copy.error, "The class could not be copied.")}</Alert>}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={close}>Cancel</Button>
        <Button type="submit" disabled={copy.isPending}>{copy.isPending ? "Copying..." : "Copy class"}</Button>
      </div>
    </form>
  );
}
