"use client";

import { useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { KeyRound, Pencil, Plus, Trash2 } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { Initial, SearchBar } from "@/components/admin/CatalogParts";
import { ClassDeleteDialog } from "@/components/admin/ClassDeleteDialog";
import { ClassFormDialog } from "@/components/admin/ClassFormDialog";
import { InviteCodeDialog } from "@/components/admin/InviteCodeDialog";
import { Alert } from "@/components/ui/alert";
import { IdTag } from "@/components/ui/badge";
import { ClassStateBadge } from "@/components/classes/ClassStateBadge";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/empty-state";
import { Pagination } from "@/components/ui/pagination";
import { catalogKeys } from "@/hooks/useCatalog";
import { useRequireAdmin } from "@/hooks/useRequireAdmin";
import { formatDay, matchesClass } from "@/lib/catalog";
import { cn } from "@/lib/utils";
import { catalogService } from "@/services/catalog.service";
import type { AdminClass, ClassState } from "@/types/catalog.types";

const PAGE_SIZES = [6, 9, 12, 18];
// D-008: the PRD's states, not the design's Active/Inactive.
const FILTERS: { value: ClassState | "all"; label: string }[] = [
  { value: "all", label: "All" },
  { value: "upcoming", label: "Upcoming" },
  { value: "active", label: "Active" },
  { value: "ended", label: "Ended" },
];

const FIELD_LABEL = "font-mono text-2xs uppercase tracking-[0.06em] text-ink-subtle";

// The design's Copy icon waits for WP-2 (copy class), D-008.
function ClassCard({ klass, onEdit, onDelete, onInvite }: {
  klass: AdminClass; onEdit: () => void; onDelete: () => void; onInvite: () => void;
}) {
  return (
    <article aria-label={klass.name} className="flex flex-col gap-2 rounded-[10px] border border-border bg-card p-3.5">
      <div className="flex flex-col gap-1">
        <div className="flex items-center justify-between gap-1.5">
          <div className="flex min-w-0 items-center gap-1.5">
            <IdTag>ID {klass.code}</IdTag>
            <ClassStateBadge state={klass.state} />
          </div>
          <div className="flex gap-1.5">
            <Button variant="secondary" size="icon-sm" aria-label={`Edit ${klass.name}`} title="Edit" onClick={onEdit}><Pencil /></Button>
            <Button variant="secondary" size="icon-sm" className="text-destructive" aria-label={`Delete ${klass.name}`} title="Delete" onClick={onDelete}><Trash2 /></Button>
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
      <dl className="grid grid-cols-2 gap-2 border-y border-border py-2 tabular-nums">
        <div className="flex flex-col-reverse">
          <dt className="text-2xs text-ink-subtle">tasks</dt>
          <dd className="font-display text-lg leading-[1.1] font-bold text-foreground">{klass.task_count}</dd>
        </div>
        <div className="flex flex-col-reverse">
          <dt className="text-2xs text-ink-subtle">students</dt>
          <dd className="font-display text-lg leading-[1.1] font-bold text-foreground">{klass.student_count}</dd>
        </div>
      </dl>
      <div className="flex gap-1.5 pt-1">
        <Button asChild variant="soft" size="sm" className="flex-1">
          <Link href={`/admin/classes/${klass.id}`}>Manage class</Link>
        </Button>
        <Button size="sm" className="flex-[1.3]" onClick={onInvite}><KeyRound />Get Invitation Code</Button>
      </div>
    </article>
  );
}

export function AdminClassesScreen() {
  const { allowed } = useRequireAdmin();
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<ClassState | "all">("all");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(12);
  const [form, setForm] = useState<AdminClass | "new" | null>(null);
  const [deleting, setDeleting] = useState<AdminClass | null>(null);
  const [inviting, setInviting] = useState<AdminClass | null>(null);

  const { data: classes, isLoading, isError } = useQuery({
    queryKey: catalogKeys.classes,
    queryFn: () => catalogService.listClasses(),
    enabled: allowed,
  });

  const searched = (classes ?? []).filter((c) => matchesClass(c, query));
  const count = (s: ClassState | "all") => (s === "all" ? searched.length : searched.filter((c) => c.state === s).length);
  const matching = filter === "all" ? searched : searched.filter((c) => c.state === filter);
  const rows = matching.slice((page - 1) * pageSize, page * pageSize);

  return (
    <DashboardLayout title="Classes">
      <div className="space-y-3.5">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div className="flex flex-col gap-1">
            <h2 className="type-page-title text-primary">Classes</h2>
            {/* The Chats tab is hidden until WP-6, so the design's "and chats" is left out. */}
            <p className="text-sm text-ink-subtle">
              Every class in the school and the teacher who runs it. Open a class to manage its tasks, materials and students.
            </p>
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

        {isLoading || !allowed ? (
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

      <ClassFormDialog klass={form} onOpenChange={(o) => !o && setForm(null)} />
      <ClassDeleteDialog klass={deleting} onOpenChange={(o) => !o && setDeleting(null)} onDeleted={() => setPage(1)} />
      <InviteCodeDialog klass={inviting} onOpenChange={(o) => !o && setInviting(null)} />
    </DashboardLayout>
  );
}
