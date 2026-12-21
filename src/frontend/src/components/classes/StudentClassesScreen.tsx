"use client";

import { useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Plus, RotateCcw, Search } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { JoinClassDialog } from "@/components/classes/JoinClassDialog";
import { ClassStateBadge } from "@/components/classes/ClassStateBadge";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Chips } from "@/components/ui/chips";
import { EmptyState } from "@/components/ui/empty-state";
import { Input } from "@/components/ui/input";
import { Pagination } from "@/components/ui/pagination";
import { CLASS_STATE_LABEL, formatDay } from "@/lib/catalog";
import {
  countByState, matchesStudentClass, tileOf, type ClassFilter, type StudentClassTile,
} from "@/lib/studentClasses";
import { classService } from "@/services/class.service";
import { enrollmentService } from "@/services/enrollment.service";
import { taskService } from "@/services/task.service";

const PAGE_SIZES = [6, 12, 24];
const FILTERS: ClassFilter[] = ["all", "upcoming", "active", "ended"];

function Label({ children }: { children: React.ReactNode }) {
  return <span className="font-mono text-2xs tracking-[0.06em] text-muted-foreground uppercase">{children}</span>;
}

function Stat({ value, label, highlight = false }: { value: string | number; label: string; highlight?: boolean }) {
  return (
    <div className="flex flex-1 flex-col">
      <span className={`font-display text-lg leading-[1.1] font-bold tabular-nums ${highlight ? "text-primary" : ""}`}>{value}</span>
      <span className="text-xs text-muted-foreground">{label}</span>
    </div>
  );
}

function ClassTile({ tile }: { tile: StudentClassTile }) {
  const { cls } = tile;
  return (
    <article aria-label={cls.name} className="flex flex-col gap-2.5 rounded-lg border border-border bg-card p-4">
      <div className="flex items-center gap-2">
        <Label>ID {cls.code}</Label>
        <ClassStateBadge state={cls.state} />
      </div>
      <h3 className="font-display text-base font-semibold">{cls.name}</h3>
      {cls.description && <p className="line-clamp-3 leading-normal text-muted-foreground">{cls.description}</p>}
      <p>
        <span className="text-muted-foreground">Teacher </span>
        <span className="font-semibold">{cls.owner?.full_name ?? "Unknown"}</span>
      </p>
      <div className="flex gap-5">
        <div className="flex flex-col gap-px"><Label>Start</Label><span>{formatDay(cls.start_date)}</span></div>
        <div className="flex flex-col gap-px"><Label>End</Label><span>{formatDay(cls.end_date)}</span></div>
      </div>
      <div className="flex rounded-md bg-background px-3 py-2.5">
        <Stat value={tile.tasks} label={tile.tasks === 1 ? "task" : "tasks"} />
        <Stat value={`${tile.completed} / ${tile.tasks}`} label="tasks completed" />
        <Stat value={tile.open} label="tasks open" highlight={tile.open > 0 && cls.state === "active"} />
      </div>
      <Button asChild variant="soft" className="mt-auto w-full">
        <Link href={`/classes/${cls.id}`}>Open class</Link>
      </Button>
    </article>
  );
}

// A student's joined classes as tiles (PRD S-3), from the Student-Classes
// design; Join a class opens the code dialog (SS-1).
export function StudentClassesScreen() {
  const [draft, setDraft] = useState("");
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<ClassFilter>("all");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(6);
  const [joining, setJoining] = useState(false);

  const { data: tiles, isLoading, isError } = useQuery({
    queryKey: ["enrolledClasses"],
    queryFn: async () => {
      const enrollments = await enrollmentService.getMyEnrollments();
      return Promise.all(
        enrollments.map(async (e) => {
          const [cls, tasks] = await Promise.all([
            classService.getClassDetail(e.class_id),
            taskService.getTasksByClass(e.class_id),
          ]);
          return tileOf(cls, tasks);
        })
      );
    },
  });

  const searched = (tiles ?? []).filter((t) => matchesStudentClass(t, query));
  const counts = countByState(searched);
  const shown = searched.filter((t) => filter === "all" || t.cls.state === filter);
  const rows = shown.slice((page - 1) * pageSize, page * pageSize);

  const runSearch = () => { setQuery(draft); setPage(1); };
  const reset = () => { setDraft(""); setQuery(""); setFilter("all"); setPage(1); };

  return (
    <DashboardLayout title="My classes">
      <div className="space-y-3.5">
        <header className="flex flex-wrap items-end justify-between gap-3">
          <div className="flex flex-col gap-[5px]">
            <h2 className="type-page-title">My classes</h2>
            <p className="text-muted-foreground">
              Open a class to see its tasks and your chats. Join a new class with the invitation code from your teacher.
            </p>
          </div>
          <Button onClick={() => setJoining(true)}><Plus />Join a class</Button>
        </header>

        <form
          role="search"
          className="flex flex-wrap items-center gap-2"
          onSubmit={(e) => { e.preventDefault(); runSearch(); }}
        >
          <Input
            type="search"
            aria-label="Search classes"
            placeholder="Search by class name, teacher or description"
            className="min-w-0 flex-[1_1_260px]"
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
          />
          <Button type="submit"><Search />Search</Button>
          <Button type="button" variant="secondary" onClick={reset}><RotateCcw />Reset</Button>
          <Chips
            label="Filter by state"
            value={filter}
            options={FILTERS.map((f) => ({ value: f, label: f === "all" ? "All" : CLASS_STATE_LABEL[f], count: counts[f] }))}
            onChange={(f) => { setFilter(f); setPage(1); }}
          />
        </form>

        {isLoading ? (
          <EmptyState>Loading your classes...</EmptyState>
        ) : isError ? (
          <Alert variant="error">Your classes could not be loaded. Please try again.</Alert>
        ) : rows.length === 0 ? (
          tiles?.length ? (
            <EmptyState>No classes match your search.</EmptyState>
          ) : (
            // PRD p.34: the empty text with its Join class action.
            <EmptyState action={<Button variant="soft" onClick={() => setJoining(true)}><Plus />Join class</Button>}>
              You have not joined a class. Enter the code from your teacher.
            </EmptyState>
          )
        ) : (
          <div className="grid grid-cols-[repeat(auto-fill,minmax(340px,1fr))] gap-3">
            {rows.map((t) => <ClassTile key={t.cls.id} tile={t} />)}
          </div>
        )}

        {shown.length > 0 && (
          <Pagination
            page={page}
            pageSize={pageSize}
            total={shown.length}
            noun="classes"
            onPageChange={setPage}
            onPageSizeChange={(s) => { setPageSize(s); setPage(1); }}
            pageSizeOptions={PAGE_SIZES}
          />
        )}
      </div>
      <JoinClassDialog open={joining} onOpenChange={setJoining} />
    </DashboardLayout>
  );
}
