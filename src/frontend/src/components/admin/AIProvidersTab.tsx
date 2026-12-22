"use client";

import { useId, useState } from "react";
import { Pencil, Plus, RotateCcw, Trash2 } from "lucide-react";

import { SELECT, TEXTAREA } from "@/components/admin/CatalogParts";
import { ConnectionDialog, RemoveConnectionDialog } from "@/components/admin/ConnectionDialog";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { useConnectionMutations } from "@/hooks/useAISettings";
import {
  characters,
  MAX_TOKENS,
  MIN_TOKENS,
  STATUS,
  TYPE_LABEL,
  connectionOption,
  NOT_PASSED_WARNING,
  ONLY_TESTED_HINT,
  type DraftErrors,
  type JobDraft,
  type SettingsDraft,
} from "@/lib/aiSettings";
import { getErrorMessage } from "@/lib/errors";
import type { AdminSettings, AIConnection } from "@/types/aiSettings.types";

const NO_CONNECTIONS = "No connections yet. Add one to choose models.";

function Section({ id, title, note, action, children }: {
  id: string;
  title: string;
  note: string;
  action?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3.5 rounded-lg border border-border bg-card p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <h2 id={id} className="font-display text-[15px] font-semibold">{title}</h2>
          <span className="max-w-[640px] text-xs leading-normal text-muted-foreground">{note}</span>
        </div>
        {action}
      </div>
      {children}
    </section>
  );
}

function FieldError({ id, error, hint }: { id: string; error?: string; hint?: string }) {
  if (error) return <p id={`${id}-hint`} className="text-xs text-destructive">{error}</p>;
  if (hint) return <p id={`${id}-hint`} className="text-xs text-muted-foreground">{hint}</p>;
  // Inputs always point aria-describedby here, so the id must exist.
  return <span id={`${id}-hint`} hidden />;
}

// P-1: Connection (name, masked key), Type, Endpoint (with the last test
// message), Status, then Test, Edit and Remove.
function ConnectionsTable({ connections, onEdit, onRemove }: {
  connections: AIConnection[];
  onEdit: (c: AIConnection) => void;
  onRemove: (c: AIConnection) => void;
}) {
  const { test } = useConnectionMutations();
  if (connections.length === 0) {
    return <p className="rounded-md bg-muted/60 px-3 py-4 text-center text-sm text-muted-foreground">{NO_CONNECTIONS}</p>;
  }
  return (
    <div className="flex flex-col gap-2">
      <div className="overflow-x-auto">
        <table className="w-full min-w-[720px] text-left text-sm">
          <thead>
            <tr className="border-b border-border text-xs text-muted-foreground">
              <th className="py-2 pr-3 font-medium">Connection</th>
              <th className="py-2 pr-3 font-medium">Type</th>
              <th className="py-2 pr-3 font-medium">Endpoint</th>
              <th className="py-2 pr-3 font-medium">Status</th>
              <th className="py-2 font-medium"><span className="sr-only">Actions</span></th>
            </tr>
          </thead>
          <tbody>
            {connections.map((c) => {
              const status = STATUS[c.status];
              const testing = test.isPending && test.variables === c.id;
              return (
                <tr key={c.id} className="border-b border-border last:border-0 align-top">
                  <td className="py-2.5 pr-3">
                    <div className="font-semibold">{c.name}</div>
                    <div className="font-mono text-xs text-muted-foreground">{c.key_mask ?? "No key"}</div>
                  </td>
                  <td className="py-2.5 pr-3">{TYPE_LABEL[c.type]}</td>
                  <td className="max-w-[280px] py-2.5 pr-3">
                    <div className="truncate font-mono text-xs" title={c.base_url}>{c.base_url}</div>
                    {c.status_message && <div className="text-xs text-muted-foreground">{c.status_message}</div>}
                  </td>
                  <td className="py-2.5 pr-3">
                    <Badge variant={status.variant} dot>{status.label}</Badge>
                  </td>
                  <td className="py-2 text-right whitespace-nowrap">
                    <Button size="sm" variant="secondary" disabled={test.isPending} onClick={() => test.mutate(c.id)} aria-label={`Test ${c.name}`}>
                      {testing ? "Testing..." : "Test"}
                    </Button>
                    <Button size="icon-sm" variant="ghost" onClick={() => onEdit(c)} aria-label={`Edit ${c.name}`}>
                      <Pencil />
                    </Button>
                    <Button size="icon-sm" variant="ghost" onClick={() => onRemove(c)} aria-label={`Remove ${c.name}`}>
                      <Trash2 />
                    </Button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {test.error ? <Alert variant="error">{getErrorMessage(test.error, "The test could not run. Please try again.")}</Alert> : null}
    </div>
  );
}

/** A job's provider connection and model ID (P-4, P-5). */
function JobPickers({ prefix, job, connections, errors, onChange }: {
  prefix: "chat" | "icap" | "essay";
  job: JobDraft;
  connections: AIConnection[];
  errors: DraftErrors;
  onChange: (patch: Partial<JobDraft>) => void;
}) {
  const ids = { conn: useId(), model: useId() };
  const listed = !job.connectionId || connections.some((c) => c.id === job.connectionId);
  const chosen = connections.find((c) => c.id === job.connectionId);
  const connHint = connections.length === 0 ? NO_CONNECTIONS
    : chosen && chosen.status !== "connected" ? undefined : ONLY_TESTED_HINT;
  return (
    <div className="grid gap-3 sm:grid-cols-2">
      <div className="space-y-1.5">
        <Label htmlFor={ids.conn}>Provider connection</Label>
        <select
          id={ids.conn}
          className={SELECT}
          aria-invalid={!!errors[`${prefix}.connection`]}
          aria-describedby={`${ids.conn}-hint`}
          value={job.connectionId}
          onChange={(e) => onChange({ connectionId: e.target.value })}
          disabled={connections.length === 0 && !job.connectionId}
        >
          <option value="">Choose a connection</option>
          {connections.map((c) => {
            const o = connectionOption(c);
            return <option key={c.id} value={c.id} disabled={o.disabled}>{o.label}</option>;
          })}
          {!listed && <option value={job.connectionId}>Removed connection</option>}
        </select>
        <FieldError id={ids.conn} error={errors[`${prefix}.connection`]} hint={connHint} />
        {!errors[`${prefix}.connection`] && chosen && chosen.status !== "connected" && (
          <p className="text-xs text-warning">{NOT_PASSED_WARNING}</p>
        )}
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={ids.model}>Model ID</Label>
        <Input
          id={ids.model}
          className="font-mono"
          aria-invalid={!!errors[`${prefix}.model`]}
          aria-describedby={`${ids.model}-hint`}
          placeholder="For example, gpt-4o-mini"
          value={job.model}
          onChange={(e) => onChange({ model: e.target.value })}
        />
        <FieldError id={ids.model} error={errors[`${prefix}.model`]} />
      </div>
    </div>
  );
}

const PROMPT_SECTIONS = {
  icap: {
    title: "ICAP classifier system prompt",
    note: "Instructions for the AI that classifies each whole student chat as Interactive, Constructive, Active or Passive. It runs in the background after a chat, and the result and its reasoning appear in the class Chats tab.",
    applies: "Changes apply to chats classified after you save.",
  },
  essay: {
    title: "Essay grader system prompt",
    note: "Instructions for the AI that grades the essays in the literacy test.",
    applies: "Changes apply to essays graded after you save.",
  },
} as const;

function PromptSection({ kind, draft, saved, connections, errors, onChange }: {
  kind: "icap" | "essay";
  draft: SettingsDraft["icap"];
  saved: AdminSettings["icap"];
  connections: AIConnection[];
  errors: DraftErrors;
  onChange: (patch: Partial<SettingsDraft["icap"]>) => void;
}) {
  const text = PROMPT_SECTIONS[kind];
  const id = useId();
  return (
    <Section
      id={`${kind}-h`}
      title={text.title}
      note={text.note}
      action={
        <span className="shrink-0 text-xs font-medium text-muted-foreground">
          {saved.version > 0 ? `Version ${saved.version}` : "Default, not saved yet"}
        </span>
      }
    >
      <JobPickers prefix={kind} job={draft} connections={connections} errors={errors} onChange={onChange} />
      <div className="space-y-1.5">
        <div className="flex items-end justify-between gap-2">
          <Label htmlFor={id}>System prompt</Label>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={draft.prompt === saved.default_prompt}
            onClick={() => onChange({ prompt: saved.default_prompt })}
          >
            <RotateCcw />Reset to default
          </Button>
        </div>
        <textarea
          id={id}
          rows={12}
          className={`${TEXTAREA} font-mono text-xs`}
          aria-invalid={!!errors[`${kind}.prompt`]}
          aria-describedby={`${id}-hint`}
          value={draft.prompt}
          onChange={(e) => onChange({ prompt: e.target.value })}
        />
        <FieldError id={id} error={errors[`${kind}.prompt`]} hint={`${characters(draft.prompt)}. ${text.applies}`} />
      </div>
    </Section>
  );
}

/** PRD P-1..P-5 in the Admin-Settings design (D-021, D-027). */
export function AIProvidersTab({ draft, saved, connections, errors, onChange }: {
  draft: SettingsDraft;
  saved: AdminSettings;
  connections: AIConnection[];
  errors: DraftErrors;
  onChange: (next: SettingsDraft) => void;
}) {
  const [editing, setEditing] = useState<AIConnection | "new" | null>(null);
  const [removing, setRemoving] = useState<AIConnection | null>(null);
  const ids = { temp: useId(), tokens: useId(), mm: useId() };
  const chat = (patch: Partial<SettingsDraft["chat"]>) => onChange({ ...draft, chat: { ...draft.chat, ...patch } });
  const editingConn = editing && editing !== "new" ? editing : undefined;

  return (
    <div className="flex flex-col gap-3">
      <Section
        id="connections-h"
        title="Provider connections"
        note="Add the AI services this platform can call. Supported: OpenAI, Gemini, Claude, OpenRouter and any OpenAI-compatible endpoint. Keys are stored encrypted and never shown again."
        action={
          <Button size="sm" onClick={() => setEditing("new")}>
            <Plus />Add connection
          </Button>
        }
      >
        <ConnectionsTable connections={connections} onEdit={setEditing} onRemove={setRemoving} />
      </Section>

      <Section id="chat-h" title="Chat model" note="Answers students in tutor chats. LLM or multimodal LLM.">
        <JobPickers prefix="chat" job={draft.chat} connections={connections} errors={errors} onChange={chat} />
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <Label htmlFor={ids.temp}>Temperature</Label>
            <Input
              id={ids.temp}
              type="number"
              inputMode="decimal"
              min={0}
              max={1}
              step={0.1}
              aria-invalid={!!errors["chat.temperature"]}
              aria-describedby={`${ids.temp}-hint`}
              value={draft.chat.temperature}
              onChange={(e) => chat({ temperature: e.target.value })}
            />
            <FieldError id={ids.temp} error={errors["chat.temperature"]} hint="0 to 1. Lower is more predictable, higher is more varied." />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor={ids.tokens}>Max output tokens</Label>
            <Input
              id={ids.tokens}
              type="number"
              inputMode="numeric"
              min={MIN_TOKENS}
              max={MAX_TOKENS}
              step={1}
              aria-invalid={!!errors["chat.maxTokens"]}
              aria-describedby={`${ids.tokens}-hint`}
              value={draft.chat.maxTokens}
              onChange={(e) => chat({ maxTokens: e.target.value })}
            />
            <FieldError id={ids.tokens} error={errors["chat.maxTokens"]} hint="Upper limit for one tutor reply." />
          </div>
        </div>
        <div className="flex items-start justify-between gap-3">
          <div className="flex flex-col gap-0.5">
            <label htmlFor={ids.mm} className="text-sm font-semibold">Accepts images</label>
            <span className="text-xs text-muted-foreground">
              When on, the tutor sees the images in a task&apos;s instructions. Turn it off for a model that reads text only.
            </span>
          </div>
          <Switch id={ids.mm} checked={draft.chat.multimodal} onCheckedChange={(on) => chat({ multimodal: on })} />
        </div>
      </Section>

      {(["icap", "essay"] as const).map((k) => (
        <PromptSection
          key={k}
          kind={k}
          draft={draft[k]}
          saved={saved[k]}
          connections={connections}
          errors={errors}
          onChange={(patch) => onChange({ ...draft, [k]: { ...draft[k], ...patch } })}
        />
      ))}

      <ConnectionDialog
        open={editing !== null}
        onOpenChange={(open) => !open && setEditing(null)}
        connection={editingConn}
        others={connections.filter((c) => c.id !== editingConn?.id).map((c) => c.name)}
      />
      <RemoveConnectionDialog connection={removing} onOpenChange={(open) => !open && setRemoving(null)} />
    </div>
  );
}
