"use client";

import { useState } from "react";
import { ChevronDown } from "lucide-react";

import { Initial } from "@/components/admin/CatalogParts";
import { ChatReviewDialog } from "@/components/classes/ChatReviewDialog";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/empty-state";
import { Input } from "@/components/ui/input";
import { Pagination } from "@/components/ui/pagination";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useClassChats } from "@/hooks/useIcap";
import {
  CHAT_PAGE_SIZES, CLASSIFIER_OPTIONS, levelBadge, levelName, MSG_NO_CHATS, MSG_NO_MATCH, statusTone,
} from "@/lib/icap";
import { getErrorMessage } from "@/lib/errors";
import { cn } from "@/lib/utils";
import type { AdminTask } from "@/types/catalog.types";
import type { ClassifierFilter } from "@/types/icap.types";

interface Filters {
  search: string;
  taskId: string;
  classifier: ClassifierFilter;
}

const NO_FILTERS: Filters = { search: "", taskId: "", classifier: "all" };

// PRD T-12..T-14 with the Teacher-ClassDetail layout (D-030): the filters
// apply on Search, Reset clears all three and returns to page 1; "Chats
// (n)" on the Tasks tab opens this tab with the task already set (T-9).
export function ClassChatsTab({ classId, tasks, initialTaskId = "" }: {
  classId: string; tasks: AdminTask[] | undefined; initialTaskId?: string;
}) {
  const [draft, setDraft] = useState<Filters>({ ...NO_FILTERS, taskId: initialTaskId });
  const [applied, setApplied] = useState<Filters>({ ...NO_FILTERS, taskId: initialTaskId });
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [open, setOpen] = useState<string | null>(null);

  const chats = useClassChats(classId, {
    search: applied.search.trim() || undefined,
    task_id: applied.taskId || undefined,
    classifier: applied.classifier,
    skip: (page - 1) * pageSize,
    limit: pageSize,
  });
  const filtered = applied.search.trim() !== "" || applied.taskId !== "" || applied.classifier !== "all";
  const reset = () => { setDraft(NO_FILTERS); setApplied(NO_FILTERS); setPage(1); };
  // Search with the same filters on page 1 keeps the query key, so it
  // would show the cached rows: fetch again, e.g. to see a finished job.
  const search = () => {
    const same = draft.search === applied.search && draft.taskId === applied.taskId && draft.classifier === applied.classifier;
    if (same && page === 1) void chats.refetch();
    else { setApplied(draft); setPage(1); }
  };
  const rows = chats.data?.items ?? [];

  return (
    <div className="space-y-3">
      <form
        role="search"
        className="flex flex-wrap items-center gap-1.5"
        onSubmit={(e) => { e.preventDefault(); search(); }}
      >
        <Input
          aria-label="Search chats"
          placeholder="Search by student name or ID"
          className="min-w-[220px] flex-[1_1_280px]"
          value={draft.search}
          onChange={(e) => setDraft({ ...draft, search: e.target.value })}
        />
        <TaskPicker tasks={tasks ?? []} value={draft.taskId} onChange={(taskId) => setDraft({ ...draft, taskId })} />
        <select
          aria-label="Classifier"
          className="h-[34px] rounded-md border border-input bg-card px-2.5 text-sm text-foreground"
          value={draft.classifier}
          onChange={(e) => setDraft({ ...draft, classifier: e.target.value as ClassifierFilter })}
        >
          {CLASSIFIER_OPTIONS.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
        </select>
        <Button type="submit">Search</Button>
        <Button type="button" variant="secondary" onClick={reset}>Reset</Button>
      </form>
      <p className="text-xs text-ink-subtle">One row per student and task. Open a chat to read the conversation.</p>

      {chats.isLoading ? (
        <EmptyState>Loading chats...</EmptyState>
      ) : chats.isError ? (
        <Alert variant="error">{getErrorMessage(chats.error, "Chats could not be loaded.")}</Alert>
      ) : rows.length === 0 ? (
        <EmptyState>
          {filtered ? (
            <span className="flex flex-col items-center gap-2">
              {MSG_NO_MATCH}
              <Button variant="secondary" size="sm" onClick={reset}>Reset</Button>
            </span>
          ) : MSG_NO_CHATS}
        </EmptyState>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Student</TableHead>
              <TableHead>Task</TableHead>
              <TableHead className="w-[100px]">Total prompts</TableHead>
              <TableHead className="w-[150px]">ICAP classification</TableHead>
              <TableHead className="w-[100px]">Classifier</TableHead>
              <TableHead className="w-[110px]">AI status</TableHead>
              <TableHead className="w-[104px]"><span className="sr-only">Actions</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r) => {
              const tone = statusTone(r.ai_status);
              return (
                <TableRow key={r.chat_id}>
                  <TableCell>
                    <div className="flex items-center gap-2">
                      <Initial name={r.student_name} className="size-[30px] text-[11px]" />
                      <span className="flex min-w-0 flex-col leading-tight">
                        <span className="font-semibold text-foreground">{r.student_name}</span>
                        {r.id_number && <span className="font-mono text-2xs text-ink-subtle">{r.id_number}</span>}
                      </span>
                    </div>
                  </TableCell>
                  <TableCell className="text-foreground">{r.task_title}</TableCell>
                  <TableCell className="tabular-nums">{r.prompts}</TableCell>
                  <TableCell>
                    <span className={cn("rounded-full px-2.5 py-0.5 text-xs font-semibold", levelBadge(r.level))}>
                      {levelName(r.level)}
                    </span>
                  </TableCell>
                  <TableCell>
                    <span className="inline-flex items-center gap-1.5">
                      <span aria-hidden className={cn("size-1.5 rounded-full", r.classifier === "Teacher" ? "bg-primary" : "bg-[#9A949A]")} />
                      {r.classifier}
                    </span>
                  </TableCell>
                  <TableCell>
                    <span className={cn("inline-flex items-center gap-1.5 font-semibold", tone.text)}>
                      <span aria-hidden className={cn("size-[7px] rounded-full", tone.dot)} />
                      {r.ai_status}
                    </span>
                  </TableCell>
                  <TableCell>
                    <Button variant="secondary" size="sm" aria-label={`Show chat of ${r.student_name} for ${r.task_title}`}
                      onClick={() => setOpen(r.chat_id)}>
                      Show chat
                    </Button>
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      )}
      {(chats.data?.total ?? 0) > 0 && (
        <Pagination
          page={page} pageSize={pageSize} total={chats.data!.total} noun="chats" pageSizeOptions={CHAT_PAGE_SIZES}
          onPageChange={setPage} onPageSizeChange={(n) => { setPageSize(n); setPage(1); }}
        />
      )}
      <ChatReviewDialog chatId={open} onOpenChange={(o) => !o && setOpen(null)} />
    </div>
  );
}

// PRD T-12: a searchable list of the class's tasks, plus All tasks, each
// with its chat count (the design).
function TaskPicker({ tasks, value, onChange }: { tasks: AdminTask[]; value: string; onChange: (taskId: string) => void }) {
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const total = tasks.reduce((n, t) => n + t.chats_count, 0);
  const options = [{ id: "", title: "All tasks", n: total }, ...tasks.map((t) => ({ id: t.id, title: t.title, n: t.chats_count }))]
    .filter((o) => !q.trim() || o.title.toLowerCase().includes(q.trim().toLowerCase()));
  const label = tasks.find((t) => t.id === value)?.title ?? "All tasks";
  const close = () => { setOpen(false); setQ(""); };
  return (
    <div className="relative">
      <button
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-label={`Task: ${label}`}
        onClick={() => (open ? close() : setOpen(true))}
        className="inline-flex h-[34px] w-[220px] items-center justify-between gap-2 rounded-md border border-input bg-card px-2.5 text-sm text-foreground"
      >
        <span className="truncate">{label}</span>
        <ChevronDown aria-hidden className="size-3.5 shrink-0" />
      </button>
      {open && (
        <>
          <div aria-hidden className="fixed inset-0 z-10" onClick={close} />
          <div
            role="dialog"
            aria-label="Choose task"
            onKeyDown={(e) => { if (e.key === "Escape") close(); }}
            className="absolute top-[38px] left-0 z-20 flex w-[320px] flex-col gap-1.5 rounded-lg border border-input bg-card p-2 shadow-modal"
          >
            <Input autoFocus aria-label="Search tasks" placeholder="Search tasks" value={q} onChange={(e) => setQ(e.target.value)} />
            <div role="listbox" aria-label="Tasks" className="flex max-h-[220px] flex-col gap-px overflow-y-auto">
              {options.map((o) => (
                <button
                  key={o.id || "all"}
                  type="button"
                  role="option"
                  aria-selected={o.id === value}
                  onClick={() => { onChange(o.id); close(); }}
                  className={cn(
                    "flex w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-sm",
                    o.id === value ? "bg-accent text-accent-foreground" : "hover:bg-muted"
                  )}
                >
                  <span>{o.title}</span>
                  <span className="text-2xs text-ink-subtle">{o.n}</span>
                </button>
              ))}
              {options.length === 0 && <span className="p-2 text-xs text-ink-subtle">No task matches.</span>}
            </div>
          </div>
        </>
      )}
    </div>
  );
}
