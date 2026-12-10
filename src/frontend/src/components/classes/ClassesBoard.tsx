"use client";

import { useState } from "react";
import Link from "next/link";
import { Copy, KeyRound, Pencil, Plus, Trash2 } from "lucide-react";

import { Initial, SearchBar } from "@/components/admin/CatalogParts";
import { ClassDeleteDialog } from "@/components/admin/ClassDeleteDialog";
import { ClassFormDialog } from "@/components/admin/ClassFormDialog";
import { InviteCodeDialog } from "@/components/admin/InviteCodeDialog";
import { ClassStateBadge } from "@/components/classes/ClassStateBadge";
import { CopyClassDialog } from "@/components/classes/CopyClassDialog";
import { Alert } from "@/components/ui/alert";
import { IdTag } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/empty-state";
import { Pagination } from "@/components/ui/pagination";
import { formatDay, matchesClass } from "@/lib/catalog";
import { cn } from "@/lib/utils";
import type { AdminClass, ClassScope, ClassState } from "@/types/catalog.types";

const PAGE_SIZES = [6, 9, 12, 18];
// D-008: the PRD's states, not the design's Active/Inactive.
const FILTERS: { value: ClassState | "all"; label: string }[] = [
  { value: "all", label: "All" },
  { value: "upcoming", label: "Upcoming" },
  { value: "active", label: "Active" },
  { value: "ended", label: "Ended" },
];

const FIELD_LABEL = "font-mono text-2xs uppercase tracking-[0.06em] text-ink-subtle";

interface ClassCardProps {
  klass: AdminClass;
  /** Edit, Delete, Manage and Invitation appear only on classes the viewer manages (PRD T-2). */
  manageable: boolean;
  manageHref: string;
  onCopy: () => void;
  onEdit: () => void;
  onDelete: () => void;
  onInvite: () => void;
}

// Layout from the Admin-Classes and Teacher-Classes designs. The copy icon is
// on every card (PRD T-3, A-12).
export function ClassCard({ klass, manageable, manageHref, onCopy, onEdit, onDelete, onInvite }: ClassCardProps) {
  return (
    <article aria-label={klass.name} className="flex flex-col gap-2 rounded-[10px] border border-border bg-card p-3.5">
      <div className="flex flex-col gap-1">
        <div className="flex items-center justify-between gap-1.5">
          <div className="flex min-w-0 items-center gap-1.5">
            <IdTag>ID {klass.code}</IdTag>
            <ClassStateBadge state={klass.state} />
          </div>
          <div className="flex gap-1.5">
            <Button variant="secondary" size="icon-sm" aria-label={`Copy ${klass.name}`} title="Copy class" onClick={onCopy}><Copy /></Button>
            {manageable && (
              <>
                <Button variant="secondary" size="icon-sm" aria-label={`Edit ${klass.name}`} title="Edit" onClick={onEdit}><Pencil /></Button>
                <Button variant="secondary" size="icon-sm" className="text-destructive" aria-label={`Delete ${klass.name}`} title="Delete" onClick={onDelete}><Trash2 /></Button>
              </>
            )}
          </div>
        </div>
        <h3 className="min-w-0 font-display text-[15px] font-semibold tracking-[-0.01em] text-foreground">{klass.name}</h3>
        <p className="line-clamp-3 min-h-[52px] text-xs leading-[1.45] text-ink-subtle">{klass.description || "No description yet."}</p>
      </div>
      <div className="flex items-center gap-1.5">
        <Initial name={klass.owner.full_name} />
        <span className="text-xs font-medium text-foreground">{klass.owner.full_name}</span>
      </div>
      <dl className="grid grid-cols-2 gap-2 text-xs text-ink-body tabular-nums">
        <div className="flex flex-col gap-px"><dt className={FIELD_LABEL}>Start</dt><dd>{formatDay(klass.start_date)}</dd></div>
        <div className="flex flex-col gap-px"><dt className={FIELD_LABEL}>End</dt><dd>{formatDay(klass.end_date)}</dd></div>
      </dl>
      <dl className={cn("grid grid-cols-2 gap-2 border-t border-border pt-2 tabular-nums", manageable && "border-b pb-2")}>
        <div className="flex flex-col-reverse">
          <dt className="text-2xs text-ink-subtle">tasks</dt>
          <dd className="font-display text-lg leading-[1.1] font-bold text-foreground">{klass.task_count}</dd>
        </div>
        <div className="flex flex-col-reverse">
          <dt className="text-2xs text-ink-subtle">students</dt>
          <dd className="font-display text-lg leading-[1.1] font-bold text-foreground">{klass.student_count}</dd>
        </div>
      </dl>
      {manageable && (
        <div className="flex gap-1.5 pt-1">
          <Button asChild variant="soft" size="sm" className="flex-1">
            <Link href={manageHref}>Manage class</Link>
          </Button>
          <Button size="sm" className="flex-[1.3]" onClick={onInvite}><KeyRound />Get Invitation Code</Button>
        </div>
      )}
    </article>
  );
}

interface ClassesBoardProps<C extends AdminClass> {
  scope: ClassScope;
  intro: string;
  classes: C[] | undefined;
  isLoading: boolean;
  isError: boolean;
  canManage: (c: C) => boolean;
  manageHref: (c: C) => string;
}

// The Classes page body shared by the admin (every class, all actions) and
// teachers (every school class; actions on their own, Copy on all; PRD T-1..T-4).
export function ClassesBoard<C extends AdminClass>({
  scope, intro, classes, isLoading, isError, canManage, manageHref,
}: ClassesBoardProps<C>) {
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<ClassState | "all">("all");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(12);
  const [form, setForm] = useState<AdminClass | "new" | null>(null);
  const [copying, setCopying] = useState<AdminClass | null>(null);
  const [deleting, setDeleting] = useState<AdminClass | null>(null);
  const [inviting, setInviting] = useState<AdminClass | null>(null);

  const searched = (classes ?? []).filter((c) => matchesClass(c, query));
  const count = (s: ClassState | "all") => (s === "all" ? searched.length : searched.filter((c) => c.state === s).length);
  const matching = filter === "all" ? searched : searched.filter((c) => c.state === filter);
  const rows = matching.slice((page - 1) * pageSize, page * pageSize);
  const afterCreate = () => { setQuery(""); setFilter("all"); setPage(1); };

  return (
    <>
      <div className="space-y-3.5">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div className="flex flex-col gap-1">
            <h2 className="type-page-title text-primary">Classes</h2>
            <p className="text-sm text-ink-subtle">{intro}</p>
          </div>
          <Button onClick={() => setForm("new")}><Plus />New class</Button>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <SearchBar
            className="flex-[1_1_320px]"
            label="Search classes"
            placeholder="Search by class name, description or teacher"
            applied={query}
            onSearch={(t) => { setQuery(t); setPage(1); }}
          />
          <div role="group" aria-label="Filter by status" className="flex flex-wrap gap-1.5">
            {FILTERS.map((f) => (
              <button
                key={f.value}
                type="button"
                aria-pressed={filter === f.value}
                onClick={() => { setFilter(f.value); setPage(1); }}
                className={cn(
                  "h-8 rounded-full border px-3 text-sm font-semibold transition-colors",
                  filter === f.value
                    ? "border-primary bg-primary text-primary-foreground"
                    : "border-input bg-card text-ink-body hover:bg-muted"
                )}
              >
                {f.label} {count(f.value)}
              </button>
            ))}
          </div>
        </div>

        {isLoading ? (
          <EmptyState>Loading classes...</EmptyState>
        ) : isError ? (
          <Alert variant="error">Classes could not be loaded. Please try again.</Alert>
        ) : rows.length === 0 ? (
          query || filter !== "all" ? (
            <EmptyState>
              <span className="block font-display text-base font-semibold text-foreground">No classes match</span>
              <span className="text-sm text-ink-subtle">Try a different search or filter.</span>
            </EmptyState>
          ) : (
            <EmptyState action={<Button variant="soft" onClick={() => setForm("new")}><Plus />New class</Button>}>
              No classes yet. Create the first one.
            </EmptyState>
          )
        ) : (
          <div className="grid grid-cols-[repeat(auto-fill,minmax(300px,1fr))] gap-3">
            {rows.map((c) => (
              <ClassCard
                key={c.id}
                klass={c}
                manageable={canManage(c)}
                manageHref={manageHref(c)}
                onCopy={() => setCopying(c)}
                onEdit={() => setForm(c)}
                onDelete={() => setDeleting(c)}
                onInvite={() => setInviting(c)}
              />
            ))}
          </div>
        )}

        {matching.length > 0 && (
          <Pagination
            page={page}
            pageSize={pageSize}
            total={matching.length}
            noun="classes"
            onPageChange={setPage}
            onPageSizeChange={(s) => { setPageSize(s); setPage(1); }}
            pageSizeOptions={PAGE_SIZES}
          />
        )}
      </div>

      <ClassFormDialog scope={scope} klass={form} onOpenChange={(o) => !o && setForm(null)} onSaved={afterCreate} />
      {scope === "admin" ? (
        <ClassFormDialog scope="admin" copyOf={copying} klass={null} onOpenChange={(o) => !o && setCopying(null)} onSaved={afterCreate} />
      ) : (
        <CopyClassDialog source={copying} onOpenChange={(o) => !o && setCopying(null)} onCopied={afterCreate} />
      )}
      <ClassDeleteDialog scope={scope} klass={deleting} onOpenChange={(o) => !o && setDeleting(null)} onDeleted={() => setPage(1)} />
      <InviteCodeDialog scope={scope} klass={inviting} onOpenChange={(o) => !o && setInviting(null)} />
    </>
  );
}
