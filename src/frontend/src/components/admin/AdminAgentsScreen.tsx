"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Pencil, Plus, Search, Trash2 } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { AgentFormDialog, type AgentFormMode } from "@/components/admin/AgentFormDialog";
import { Alert } from "@/components/ui/alert";
import { Badge, IdTag } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { EmptyState } from "@/components/ui/empty-state";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Pagination } from "@/components/ui/pagination";
import { useRequireAdmin } from "@/hooks/useRequireAdmin";
import { useTutorAgents } from "@/hooks/useTutorAgents";
import { matchesAgent, tasksLabel } from "@/lib/agents";
import { getErrorMessage } from "@/lib/errors";
import { agentService } from "@/services/agent.service";
import type { TutorAgent } from "@/types/agent.types";

const PAGE_SIZES = [6, 9, 12];
const ROLE_LABEL: Record<string, string> = { admin: "Admin", teacher: "Teacher", student: "Student" };

function AgentCard({
  agent, onEdit, onView, onDelete, onMakeDefault, onDuplicate,
}: {
  agent: TutorAgent;
  onEdit: () => void;
  onView: () => void;
  onDelete: () => void;
  onMakeDefault: () => void;
  onDuplicate: () => void;
}) {
  const owner = agent.owner_name ?? "Platform";
  const ownerRole = agent.owner_role ? ROLE_LABEL[agent.owner_role] : "Built in";
  return (
    <article
      aria-label={agent.name}
      className="flex flex-col gap-3 rounded-xl border border-border bg-card p-4 shadow-xs"
    >
      <div className="flex items-start justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1.5">
          <IdTag>ID {agent.code}</IdTag>
          {agent.is_default && <Badge variant="accent">Default</Badge>}
          <Badge
            variant={agent.is_shared ? "success" : "neutral"}
            title={agent.is_shared
              ? "All teachers can use this agent. Only admins can edit it."
              : `Only ${owner} can edit and use this agent. Admins can manage it.`}
          >
            {agent.is_shared ? "Shared" : "Private"}
          </Badge>
        </div>
        <div className="flex shrink-0 gap-1">
          <Button variant="ghost" size="icon-sm" aria-label={`Edit ${agent.name}`} onClick={onEdit}>
            <Pencil />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`Delete ${agent.name}`}
            onClick={onDelete}
            disabled={agent.is_default}
            title={agent.is_default ? "Make another agent the default before deleting this one." : undefined}
          >
            <Trash2 />
          </Button>
        </div>
      </div>
      <div className="min-w-0 flex-1">
        <h3 className="font-display text-base font-semibold text-foreground">{agent.name}</h3>
        {agent.description && <p className="mt-1 line-clamp-2 text-ink-subtle">{agent.description}</p>}
      </div>
      <div className="flex items-center gap-2 text-xs text-ink-subtle">
        <span
          aria-hidden
          className="flex size-6 items-center justify-center rounded-full bg-accent font-semibold text-accent-foreground"
        >
          {owner.charAt(0).toUpperCase()}
        </span>
        <span className="truncate">{owner} · {ownerRole}</span>
      </div>
      <p className="text-xs text-ink-subtle">{tasksLabel(agent.tasks_count)}</p>
      <div className="flex flex-wrap gap-2 border-t border-border pt-3">
        {!agent.is_default && (
          <Button size="sm" variant="soft" onClick={onMakeDefault}>Make default</Button>
        )}
        <Button size="sm" variant="secondary" onClick={onView}>View</Button>
        <Button size="sm" variant="secondary" onClick={onDuplicate}>Duplicate</Button>
      </div>
    </article>
  );
}

// Deleting asks for the agent's ID typed back: its tasks move to the
// default agent, which is easy to miss in a one-click confirmation.
function DeleteAgentDialog({ agent, onOpenChange }: { agent: TutorAgent | null; onOpenChange: (open: boolean) => void }) {
  const { remove } = useTutorAgents();
  const [typed, setTyped] = useState("");
  const close = (next: boolean) => {
    if (!next) {
      setTyped("");
      remove.reset();
    }
    onOpenChange(next);
  };
  const n = agent?.tasks_count ?? 0;
  return (
    <Dialog open={agent !== null} onOpenChange={close}>
      <DialogContent className="max-w-[420px] p-5">
        {agent && (
          <form
            className="flex flex-col gap-3.5"
            onSubmit={(e) => {
              e.preventDefault();
              if (typed.trim() === agent.code) remove.mutate(agent.id, { onSuccess: () => close(false) });
            }}
          >
            <DialogHeader>
              <DialogTitle>Delete this agent?</DialogTitle>
              <DialogDescription>
                {agent.name} will be removed.{" "}
                {n === 0
                  ? "No task uses it."
                  : `${n} ${n === 1 ? "task uses" : "tasks use"} it and will switch to the default agent.`}
              </DialogDescription>
            </DialogHeader>
            <div className="space-y-1.5">
              <Label htmlFor="confirm-agent-id">
                Type <span className="font-mono">{agent.code}</span> to confirm
              </Label>
              <Input id="confirm-agent-id" autoComplete="off" value={typed} onChange={(e) => setTyped(e.target.value)} />
            </div>
            {remove.error && <Alert variant="error">{getErrorMessage(remove.error, "The agent could not be deleted.")}</Alert>}
            <div className="flex justify-end gap-2">
              <Button type="button" variant="secondary" onClick={() => close(false)}>Cancel</Button>
              <Button type="submit" variant="destructive-solid" disabled={typed.trim() !== agent.code || remove.isPending}>
                Delete agent
              </Button>
            </div>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}

export function AdminAgentsScreen() {
  const { allowed } = useRequireAdmin();
  const { makeDefault, duplicate } = useTutorAgents();
  const [search, setSearch] = useState("");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(6);
  const [form, setForm] = useState<{ mode: AgentFormMode; agent: TutorAgent | null } | null>(null);
  const [deleting, setDeleting] = useState<TutorAgent | null>(null);
  const [defaulting, setDefaulting] = useState<TutorAgent | null>(null);
  const [copying, setCopying] = useState<TutorAgent | null>(null);

  const { data: agents, isLoading, isError } = useQuery({
    queryKey: ["adminAgents"],
    queryFn: agentService.list,
    enabled: allowed,
  });

  const current = agents?.find((a) => a.is_default);
  const matching = (agents ?? []).filter((a) => matchesAgent(a, query));
  const rows = matching.slice((page - 1) * pageSize, page * pageSize);

  const runSearch = () => { setQuery(search); setPage(1); };
  const reset = () => { setSearch(""); setQuery(""); setPage(1); };
  const actionError = makeDefault.error ?? duplicate.error;

  return (
    <DashboardLayout title="Tutor agents">
      <div className="space-y-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="type-page-title">Tutor agents</h2>
            <p className="mt-1 max-w-2xl text-muted-foreground">
              Shared by all teachers. An agent is a set of instructions that decides how the AI tutor behaves. Attach one to each task.
            </p>
          </div>
          <Button onClick={() => setForm({ mode: "create", agent: null })}>
            <Plus />
            New agent
          </Button>
        </div>

        <form
          className="flex flex-wrap items-center gap-2"
          role="search"
          onSubmit={(e) => { e.preventDefault(); runSearch(); }}
        >
          <div className="relative min-w-[220px] flex-1 sm:max-w-md">
            <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              aria-label="Search agents"
              placeholder="Search by agent name, description or prompt"
              className="pl-9"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </div>
          <Button type="submit" variant="secondary">Search</Button>
          <Button type="button" variant="ghost" onClick={reset} disabled={!search && !query}>Reset</Button>
        </form>

        {actionError && <Alert variant="error">{getErrorMessage(actionError, "That did not work. Please try again.")}</Alert>}

        {isLoading || !allowed ? (
          <EmptyState>Loading agents...</EmptyState>
        ) : isError ? (
          <Alert variant="error">Agents could not be loaded. Please try again.</Alert>
        ) : rows.length === 0 ? (
          <EmptyState>
            <span className="font-semibold text-foreground">No agents match</span>
            <span className="block">Try a different search.</span>
          </EmptyState>
        ) : (
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            {rows.map((a) => (
              <AgentCard
                key={a.id}
                agent={a}
                onEdit={() => setForm({ mode: "edit", agent: a })}
                onView={() => setForm({ mode: "view", agent: a })}
                onDelete={() => setDeleting(a)}
                onMakeDefault={() => setDefaulting(a)}
                onDuplicate={() => setCopying(a)}
              />
            ))}
          </div>
        )}

        {matching.length > 0 && (
          <Pagination
            page={page}
            pageSize={pageSize}
            total={matching.length}
            onPageChange={setPage}
            onPageSizeChange={(s) => { setPageSize(s); setPage(1); }}
            pageSizeOptions={PAGE_SIZES}
          />
        )}
      </div>

      <AgentFormDialog mode={form?.mode ?? null} agent={form?.agent ?? null} onOpenChange={(o) => !o && setForm(null)} />
      <DeleteAgentDialog agent={deleting} onOpenChange={(o) => !o && setDeleting(null)} />
      <ConfirmDialog
        open={defaulting !== null}
        onOpenChange={(o) => !o && setDefaulting(null)}
        title={`Make ${defaulting?.name ?? ""} the default?`}
        description={
          <>
            New tasks will start with this agent selected. Existing tasks keep the agent they already use.
            {current && ` ${current.name} stops being the default but stays available.`}
            {defaulting && !defaulting.is_shared && (
              <span className="mt-2 block">
                This agent is private to {defaulting.owner_name ?? "its owner"}. Making it the default will share it with all teachers, and only admins can edit it afterwards.
              </span>
            )}
          </>
        }
        confirmLabel="Make default"
        pending={makeDefault.isPending}
        onConfirm={() => defaulting && makeDefault.mutate(defaulting.id, { onSettled: () => setDefaulting(null) })}
      />
      <ConfirmDialog
        open={copying !== null}
        onOpenChange={(o) => !o && setCopying(null)}
        title={`Duplicate ${copying?.name ?? ""}?`}
        description={`A new agent named ${copying?.name ?? ""} (copy) will be created with the same instructions. It will be shared with all teachers.`}
        confirmLabel="Create copy"
        pending={duplicate.isPending}
        onConfirm={() => copying && duplicate.mutate(copying.id, { onSettled: () => setCopying(null) })}
      />
    </DashboardLayout>
  );
}
