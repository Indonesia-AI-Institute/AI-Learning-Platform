"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Pencil, RotateCcw, Search, Trash2 } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { AgentFormDialog, type AgentFormMode } from "@/components/admin/AgentFormDialog";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { EmptyState } from "@/components/ui/empty-state";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Pagination } from "@/components/ui/pagination";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { useTutorAgents } from "@/hooks/useTutorAgents";
import { agentActions, deleteBlocker, matchesAgent, tasksLabel, type AgentScope } from "@/lib/agents";
import { isAdmin } from "@/lib/roles";
import { getErrorMessage } from "@/lib/errors";
import { agentService } from "@/services/agent.service";
import type { TutorAgent } from "@/types/agent.types";

const PAGE_SIZES = [6, 9, 12];
const ROLE_LABEL: Record<string, string> = { admin: "Admin", teacher: "Teacher", student: "Student" };

function AgentCard({
  agent, scope, onEdit, onView, onDelete, onMakeDefault, onDuplicate,
}: {
  agent: TutorAgent;
  scope: AgentScope;
  onEdit: () => void;
  onView: () => void;
  onDelete: () => void;
  onMakeDefault: () => void;
  onDuplicate: () => void;
}) {
  const can = agentActions(agent, scope);
  const owner = agent.owner_name ?? "Platform";
  const ownerRole = agent.owner_role ? ROLE_LABEL[agent.owner_role] : "Built in";
  const n = agent.tasks_count;
  const blocker = deleteBlocker(agent);
  return (
    <article
      aria-label={agent.name}
      className="flex flex-col gap-2.5 rounded-lg border border-border bg-card p-3.5"
    >
      <div className="flex flex-col gap-1">
        <div className="flex items-center justify-between gap-1.5">
          <div className="flex min-w-0 flex-wrap items-center gap-1.5">
            <span className="font-mono text-[10px] font-medium tracking-[0.06em] text-muted-foreground">ID {agent.code}</span>
            {agent.is_default && <Badge variant="accent" className="px-1.5 py-px text-2xs">Default</Badge>}
            <Badge
              variant={agent.is_shared ? "success" : "neutral"}
              className="px-1.5 py-px text-2xs"
              title={agent.is_shared
                ? "All teachers can use this agent. Only admins can edit it."
                : `Only ${owner} can edit and use this agent. Admins can manage it.`}
            >
              {agent.is_shared ? "Shared" : "Private"}
            </Badge>
          </div>
          {(can.edit || can.delete) && (
            <div className="flex shrink-0 gap-[5px]">
              {can.edit && (
                <Button variant="secondary" className="h-7 w-8 px-0 text-ink-body" aria-label={`Edit ${agent.name}`} title="Edit" onClick={onEdit}>
                  <Pencil className="size-[15px]" />
                </Button>
              )}
              {can.delete && (
                <Button
                  variant="secondary"
                  className="h-7 w-8 px-0 text-destructive"
                  aria-label={`Delete ${agent.name}`}
                  onClick={onDelete}
                  disabled={agent.is_default}
                  title={agent.is_default ? (blocker ?? "Delete") : "Delete"}
                >
                  <Trash2 className="size-[15px]" />
                </Button>
              )}
            </div>
          )}
        </div>
        <h3 className="font-display text-[15px] font-semibold tracking-[-0.01em] text-foreground">{agent.name}</h3>
        <p className="line-clamp-2 min-h-[35px] text-xs leading-[1.45] text-muted-foreground">{agent.description ?? ""}</p>
      </div>
      <div className="flex items-center gap-1.5 text-xs text-ink-body">
        <span
          aria-hidden
          className="flex size-[22px] shrink-0 items-center justify-center rounded-full bg-accent text-[10px] font-bold text-accent-foreground"
        >
          {owner.charAt(0).toUpperCase()}
        </span>
        <span className="truncate">
          <span className="font-semibold">{owner}</span>
          <span className="text-muted-foreground"> · {ownerRole}</span>
        </span>
      </div>
      <div className="flex flex-col gap-2 border-t border-border pt-2.5">
        {can.taskCount && <p className="text-xs text-muted-foreground tabular-nums">
          {n === 0 ? (
            tasksLabel(0)
          ) : (
            <>
              <strong className="font-display text-[15px] text-primary">{n}</strong> {n === 1 ? "task uses" : "tasks use"} this agent
            </>
          )}
        </p>}
        <div className="flex gap-1.5">
          {can.makeDefault && (
            <Button className="h-7 flex-1 px-2.5 text-xs" onClick={onMakeDefault}>Make default</Button>
          )}
          <Button variant="soft" className="h-7 flex-1 px-2.5 text-xs" onClick={onView}>View</Button>
          <Button variant="secondary" className="h-7 flex-1 px-2.5 text-xs" onClick={onDuplicate}>Duplicate</Button>
        </div>
      </div>
    </article>
  );
}

// Deleting asks for the agent's ID typed back. An agent a task still uses
// cannot be deleted (PRD p.8; the API answers 409), so the dialog says so
// and keeps the button off.
function DeleteAgentDialog({ agent, scope, onOpenChange }: {
  agent: TutorAgent | null; scope: AgentScope; onOpenChange: (open: boolean) => void;
}) {
  const { remove } = useTutorAgents(scope);
  const [typed, setTyped] = useState("");
  const close = (next: boolean) => {
    if (!next) {
      setTyped("");
      remove.reset();
    }
    onOpenChange(next);
  };
  const blocker = agent ? deleteBlocker(agent) : null;
  return (
    <Dialog open={agent !== null} onOpenChange={close}>
      <DialogContent className="max-w-[420px] p-5">
        {agent && (
          <form
            className="flex flex-col gap-3.5"
            onSubmit={(e) => {
              e.preventDefault();
              if (!blocker && typed.trim() === agent.code) remove.mutate(agent.id, { onSuccess: () => close(false) });
            }}
          >
            <DialogHeader>
              <DialogTitle>Delete this agent?</DialogTitle>
              <DialogDescription>
                {blocker ? `${agent.name} cannot be deleted yet. ${blocker}` : `${agent.name} will be removed. No task uses it.`}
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
              <Button type="submit" variant="destructive-solid" disabled={!!blocker || typed.trim() !== agent.code || remove.isPending}>
                Delete agent
              </Button>
            </div>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}

const INTRO: Record<AgentScope, string> = {
  admin: "Shared by all teachers. An agent is a set of instructions that decides how the AI tutor behaves. Attach one to each task.",
  teacher: "An agent is a set of instructions that decides how the AI tutor behaves. Attach one to each task. Agents you create are private to you.",
};

// The Tutor agents page (designs Admin-Agents and Teacher-Agents): one
// screen, two scopes. Admin: every agent, from /admin/agents. Teacher:
// Shared agents to view and duplicate, their own Private ones to write,
// from /agents (PRD T-15, AS-4, D-025).
export function AgentsScreen({ scope }: { scope: AgentScope }) {
  const { user } = useCurrentUser();
  const allowed = scope === "admin" ? isAdmin(user) : user?.role === "teacher";
  const { makeDefault, duplicate } = useTutorAgents(scope);
  const [search, setSearch] = useState("");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(6);
  const [form, setForm] = useState<{ mode: AgentFormMode; agent: TutorAgent | null } | null>(null);
  const [deleting, setDeleting] = useState<TutorAgent | null>(null);
  const [defaulting, setDefaulting] = useState<TutorAgent | null>(null);
  const [copying, setCopying] = useState<TutorAgent | null>(null);

  const { data: agents, isLoading, isError } = useQuery({
    queryKey: scope === "admin" ? ["adminAgents"] : ["usableAgents"],
    queryFn: scope === "admin" ? agentService.list : () => agentService.usable(),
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
      <div className="space-y-3.5">
        <header className="flex flex-wrap items-end justify-between gap-3">
          <div className="flex flex-col gap-[5px]">
            <h2 className="type-page-title text-[26px]">Tutor agents</h2>
            <p className="text-[14px] text-muted-foreground">
              {INTRO[scope]}
            </p>
          </div>
          <Button onClick={() => setForm({ mode: "create", agent: null })}>New agent</Button>
        </header>

        <form
          className="flex flex-wrap items-center gap-2"
          role="search"
          onSubmit={(e) => { e.preventDefault(); runSearch(); }}
        >
          <div className="flex min-w-0 flex-[1_1_320px] gap-1.5">
            <Input
              type="search"
              aria-label="Search agents"
              placeholder="Search by agent name, description or prompt"
              className="min-w-0 flex-1"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
            <Button type="submit"><Search />Search</Button>
            <Button type="button" variant="secondary" onClick={reset}><RotateCcw />Reset</Button>
          </div>
        </form>

        {scope === "teacher" && agents && !agents.some((x) => !x.is_shared) && (
          <p className="text-sm text-muted-foreground">
            You have no private agents yet. Create one, or duplicate a Shared agent to tailor it.
          </p>
        )}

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
          <div className="grid grid-cols-[repeat(auto-fill,minmax(320px,1fr))] gap-3">
            {rows.map((a) => (
              <AgentCard
                key={a.id}
                agent={a}
                scope={scope}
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

      <AgentFormDialog mode={form?.mode ?? null} agent={form?.agent ?? null} scope={scope} onOpenChange={(o) => !o && setForm(null)} />
      <DeleteAgentDialog agent={deleting} scope={scope} onOpenChange={(o) => !o && setDeleting(null)} />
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
        description={`A new agent named ${copying?.name ?? ""} (copy) will be created with the same instructions. ${
          scope === "admin" ? "It will be shared with all teachers." : "It will be private: only you can edit and use it."
        }`}
        confirmLabel="Create copy"
        pending={duplicate.isPending}
        onConfirm={() => copying && duplicate.mutate(copying.id, { onSettled: () => setCopying(null) })}
      />
    </DashboardLayout>
  );
}
