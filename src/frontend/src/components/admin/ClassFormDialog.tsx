"use client";

import { useId, useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { SELECT, TEXTAREA } from "@/components/admin/CatalogParts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useClassMutations } from "@/hooks/useCatalog";
import { getErrorMessage } from "@/lib/errors";
import { adminService } from "@/services/admin.service";
import type { AdminClass } from "@/types/catalog.types";

interface ClassFormDialogProps {
  /** null closed, "new" to create, or the class to edit. */
  klass: AdminClass | "new" | null;
  onOpenChange: (open: boolean) => void;
}

export function ClassFormDialog({ klass, onOpenChange }: ClassFormDialogProps) {
  return (
    <Dialog open={klass !== null} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[480px] p-5">
        {klass !== null && (
          <ClassFormBody
            key={klass === "new" ? "new" : klass.id}
            klass={klass === "new" ? null : klass}
            close={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

// A class belongs to one teacher, whom an admin chooses and can change
// later (PRD p.6). Layout from the admin Classes design; plain dates and the
// PRD's limits rather than the design's date-times (D-008).
function ClassFormBody({ klass, close }: { klass: AdminClass | null; close: () => void }) {
  const ids = { name: useId(), desc: useId(), owner: useId(), starts: useId(), ends: useId() };
  const { create, update } = useClassMutations();
  const mutation = klass ? update : create;
  const teachers = useQuery({
    queryKey: ["adminUsers", { role: "teacher", status: "active" }],
    queryFn: () => adminService.listUsers({ role: "teacher", status: "active" }),
  });
  const [name, setName] = useState(klass?.name ?? "");
  const [description, setDescription] = useState(klass?.description ?? "");
  const [ownerId, setOwnerId] = useState(klass?.owner.id ?? "");
  const [starts, setStarts] = useState(klass?.start_date ?? "");
  const [ends, setEnds] = useState(klass?.end_date ?? "");
  const [tried, setTried] = useState(false);

  const trimmed = name.trim();
  const errors = {
    name: trimmed.length < 3 || trimmed.length > 80 ? "Name must be 3 to 80 characters." : null,
    desc: description.trim().length > 300 ? "Description must be 300 characters or fewer." : null,
    owner: !ownerId ? "Choose an active teacher." : null,
    starts: !starts ? "Choose the start date." : null,
    ends: !ends ? "Choose the end date." : starts && ends < starts ? "End date must be on or after the start date." : null,
  };
  const shown = (k: keyof typeof errors) => (tried ? errors[k] : null);

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (Object.values(errors).some(Boolean)) return;
    const data = { name: trimmed, description: description.trim() || null, owner_id: ownerId, start_date: starts, end_date: ends };
    if (klass) update.mutate({ id: klass.id, data }, { onSuccess: close });
    else create.mutate(data, { onSuccess: close });
  };

  const field = (key: keyof typeof errors, id: string) => ({
    id,
    "aria-invalid": !!shown(key),
    "aria-describedby": shown(key) ? `${id}-error` : undefined,
  });
  const error = (key: keyof typeof errors, id: string) =>
    shown(key) && <p id={`${id}-error`} className="text-xs text-destructive">{shown(key)}</p>;

  // The current owner stays choosable even if they are no longer listed.
  const options = teachers.data ?? [];
  const ownerListed = !klass || options.some((t) => t.id === klass.owner.id);

  return (
    <form onSubmit={submit} className="flex flex-col gap-3" noValidate>
      <DialogHeader>
        <DialogTitle>{klass ? "Edit class" : "New class"}</DialogTitle>
        <DialogDescription>
          {klass ? `Class ID ${klass.code}.` : "You can add tasks and materials and enroll students after the class is created."}
        </DialogDescription>
      </DialogHeader>
      <div className="space-y-1.5">
        <Label htmlFor={ids.name}>Class name</Label>
        <Input {...field("name", ids.name)} placeholder="For example, Physics 11-A" maxLength={80} value={name} onChange={(e) => setName(e.target.value)} />
        {error("name", ids.name)}
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={ids.desc}>Description</Label>
        <textarea {...field("desc", ids.desc)} rows={4} maxLength={300} placeholder="Grade, track or any note for teachers" className={TEXTAREA} value={description} onChange={(e) => setDescription(e.target.value)} />
        {error("desc", ids.desc)}
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={ids.owner}>Teacher</Label>
        <select {...field("owner", ids.owner)} className={SELECT} value={ownerId} onChange={(e) => setOwnerId(e.target.value)} disabled={teachers.isLoading}>
          <option value="">{teachers.isLoading ? "Loading teachers..." : "Choose a teacher"}</option>
          {klass && !ownerListed && <option value={klass.owner.id}>{klass.owner.full_name}</option>}
          {options.map((t) => <option key={t.id} value={t.id}>{t.full_name}</option>)}
        </select>
        {error("owner", ids.owner)}
        {teachers.isError && <Alert variant="error">Teachers could not be loaded.</Alert>}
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
      {mutation.error && <Alert variant="error">{getErrorMessage(mutation.error, "The class could not be saved.")}</Alert>}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={close}>Cancel</Button>
        <Button type="submit" disabled={mutation.isPending}>
          {mutation.isPending ? "Saving..." : klass ? "Save changes" : "Create class"}
        </Button>
      </div>
    </form>
  );
}
