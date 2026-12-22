"use client";

import { useId, useState } from "react";

import { SELECT, TypeToConfirmDialog } from "@/components/admin/CatalogParts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useConnectionMutations } from "@/hooks/useAISettings";
import {
  CONNECTION_TYPES,
  connectionErrors,
  connectionForm,
  connectionRequest,
  DEFAULT_BASE_URL,
  inUseMessage,
  MAX_NAME,
  type ConnectionForm,
} from "@/lib/aiSettings";
import { getErrorMessage } from "@/lib/errors";
import type { AIConnection, ConnectionType } from "@/types/aiSettings.types";

// The design's key hints per provider (D-042 Q-1).
const KEY_PLACEHOLDER: Record<ConnectionType, string> = {
  openai: "sk-...",
  gemini: "AIza...",
  claude: "sk-ant-...",
  openrouter: "sk-or-...",
  compatible: "Optional if your server has no key",
};

/**
 * Add connection / Edit connection, 520 px (PRD p.31). The key is never
 * shown again: on edit a blank key keeps the stored one.
 */
export function ConnectionDialog({
  open, onOpenChange, connection, others,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The connection to edit; none to add one. */
  connection?: AIConnection;
  /** The other connections' names, for the unique-name rule. */
  others: string[];
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[520px] p-5">
        {open && <ConnectionFormBody connection={connection} others={others} close={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  );
}

function ConnectionFormBody({ connection, others, close }: { connection?: AIConnection; others: string[]; close: () => void }) {
  const ids = { type: useId(), name: useId(), key: useId(), base: useId() };
  const [form, setForm] = useState<ConnectionForm>(() => connectionForm(connection));
  const [tried, setTried] = useState(false);
  const { create, update } = useConnectionMutations();
  const mutation = connection ? update : create;

  const errors = connectionErrors(form, others, !!connection?.key_mask);
  const shown = (k: keyof typeof errors) => (tried ? errors[k] : undefined);
  const set = (patch: Partial<ConnectionForm>) => {
    mutation.reset();
    setForm((f) => ({ ...f, ...patch }));
  };

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (Object.keys(errors).length > 0) return;
    const body = connectionRequest(form);
    if (connection) update.mutate({ id: connection.id, body }, { onSuccess: close });
    else create.mutate(body, { onSuccess: close });
  };

  const field = (k: keyof typeof errors, id: string) => ({
    id,
    "aria-invalid": !!shown(k),
    "aria-describedby": `${id}-hint`,
  });
  const hint = (k: keyof typeof errors, id: string, text?: string) =>
    shown(k) ? (
      <p id={`${id}-hint`} className="text-xs text-destructive">{shown(k)}</p>
    ) : text ? (
      <p id={`${id}-hint`} className="text-xs text-muted-foreground">{text}</p>
    ) : null;

  const compatible = form.type === "compatible";
  return (
    <form onSubmit={submit} className="flex flex-col gap-3.5" noValidate>
      <DialogHeader>
        <DialogTitle>{connection ? "Edit connection" : "Add connection"}</DialogTitle>
        <DialogDescription>Keys are stored encrypted and never shown again.</DialogDescription>
      </DialogHeader>
      <div className="space-y-1.5">
        <Label htmlFor={ids.type}>Provider type</Label>
        <select
          id={ids.type}
          className={SELECT}
          value={form.type}
          onChange={(e) => set({ type: e.target.value as ConnectionType })}
        >
          {CONNECTION_TYPES.map((t) => (
            <option key={t.value} value={t.value}>{t.label}</option>
          ))}
        </select>
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={ids.name}>Name</Label>
        <Input {...field("name", ids.name)} maxLength={MAX_NAME + 20} placeholder="For example, OpenAI school account" value={form.name} onChange={(e) => set({ name: e.target.value })} />
        {hint("name", ids.name)}
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={ids.key}>API key</Label>
        <Input
          {...field("apiKey", ids.key)}
          type="password"
          autoComplete="off"
          placeholder={connection?.key_mask ? "Saved. Enter a new key to replace it" : KEY_PLACEHOLDER[form.type]}
          value={form.apiKey}
          onChange={(e) => set({ apiKey: e.target.value })}
        />
        {hint("apiKey", ids.key)}
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={ids.base}>Base URL</Label>
        <Input
          {...field("baseUrl", ids.base)}
          inputMode="url"
          placeholder={DEFAULT_BASE_URL[form.type] || "https://llm.example.com/v1"}
          value={form.baseUrl}
          onChange={(e) => set({ baseUrl: e.target.value })}
        />
        {hint("baseUrl", ids.base, compatible ? "Required. The /v1 address of your OpenAI-compatible server." : "Leave empty to use the default address.")}
      </div>
      {mutation.error ? <Alert variant="error">{getErrorMessage(mutation.error, "The connection could not be saved.")}</Alert> : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={close}>Cancel</Button>
        <Button type="submit" disabled={mutation.isPending}>
          {mutation.isPending ? "Saving..." : connection ? "Save connection" : "Add connection"}
        </Button>
      </div>
    </form>
  );
}

/** P-3: typed "confirm"; a connection a job uses is refused with the jobs named. */
export function RemoveConnectionDialog({
  connection, onOpenChange,
}: {
  connection: AIConnection | null;
  onOpenChange: (open: boolean) => void;
}) {
  const { remove } = useConnectionMutations();
  return (
    <TypeToConfirmDialog
      open={connection !== null}
      onOpenChange={(next) => {
        if (!next) remove.reset();
        onOpenChange(next);
      }}
      width="max-w-[460px]"
      title="Remove this connection?"
      description={connection ? `${connection.name} will be removed and its key deleted from the platform.` : ""}
      word="confirm"
      confirmLabel="Remove connection"
      pending={remove.isPending}
      error={remove.error}
      blockedReason={connection && connection.used_by.length > 0 ? inUseMessage(connection) : null}
      onConfirm={() => connection && remove.mutate(connection.id, { onSuccess: () => onOpenChange(false) })}
    />
  );
}
