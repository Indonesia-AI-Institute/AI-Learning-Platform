"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { ChevronDown, Info, RotateCcw, Search } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { Initial } from "@/components/admin/CatalogParts";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/empty-state";
import { Input } from "@/components/ui/input";
import { Pagination } from "@/components/ui/pagination";
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from "@/components/ui/select";
import {
  Table, TableBody, TableCell, TableHead, TableHeader, TableRow,
} from "@/components/ui/table";
import { GradersTab } from "@/components/literacy/GradersTab";
import { LiteracyRequirement } from "@/components/literacy/LiteracyRequirement";
import { QuestionBankTab } from "@/components/literacy/QuestionBankTab";
import { Tabs, TabsContent, TabsCount, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { REVIEW_STATUSES, isReviewStatus, reviewStatus, submittedLabel, totalLabel } from "@/lib/literacy";
import { literacyTab, type LiteracyTab } from "@/lib/literacyBank";
import { isAdmin } from "@/lib/roles";
import { cn } from "@/lib/utils";
import { bankKeys, literacyKeys, useLiteracyTeachers } from "@/hooks/useLiteracy";
import { literacyService } from "@/services/literacy.service";
import type { LiteracyClassOption, ReviewStatus } from "@/types/literacy.types";

// The teacher's Literacy test page (Teacher-Literacy and
// Teacher-LiteracyNoGrade designs, D-013 = A). Graders and admins see every
// student and open attempts to review them; other teachers see their own
// classes' students, with scores and status but no answers.

const MINE = "mine";
const ALL = "all";

function ClassFilter({ value, onChange, classes, canGrade }: {
  value: string;
  onChange: (v: string) => void;
  classes: LiteracyClassOption[];
  canGrade: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState("");
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [open]);

  const special = [
    { id: MINE, name: "My classes", students: null as number | null },
    ...(canGrade ? [{ id: ALL, name: "All students", students: null as number | null }] : []),
  ];
  const options = [...special, ...classes];
  const needle = q.trim().toLowerCase();
  const shown = options.filter((o) => !needle || o.name.toLowerCase().includes(needle));
  const label = options.find((o) => o.id === value)?.name ?? "My classes";
  const close = () => { setOpen(false); setQ(""); };

  return (
    <div ref={box} className="relative">
      <Button
        type="button"
        variant="secondary"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-label={`Class: ${label}`}
        className="min-w-[190px] justify-between font-normal"
        onClick={() => setOpen(!open)}
      >
        <span className="truncate">{label}</span>
        <ChevronDown aria-hidden />
      </Button>
      {open && (
        <div
          role="dialog"
          aria-label="Choose class"
          className="absolute top-[38px] left-0 z-20 flex w-[260px] flex-col gap-1.5 rounded-lg border border-input bg-card p-2 shadow-lg"
          onKeyDown={(e) => { if (e.key === "Escape") close(); }}
        >
          <Input aria-label="Search classes" placeholder="Search classes" className="h-8" value={q}
            autoFocus onChange={(e) => setQ(e.target.value)} />
          <div role="listbox" aria-label="Classes" className="flex max-h-[220px] flex-col gap-px overflow-y-auto">
            {shown.map((o) => (
              <button
                key={o.id}
                type="button"
                role="option"
                aria-selected={o.id === value}
                onClick={() => { onChange(o.id); close(); }}
                className={cn(
                  "flex w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-muted",
                  o.id === value && "bg-accent text-accent-foreground",
                )}
              >
                <span className="truncate">{o.name}</span>
                {o.students !== null && <span className="text-2xs text-muted-foreground">{o.students}</span>}
              </button>
            ))}
            {shown.length === 0 && <span className="p-2 text-xs text-muted-foreground">No class matches.</span>}
          </div>
        </div>
      )}
    </div>
  );
}

function Tile({ label, value, note, tone }: { label: string; value: number | string; note: string; tone?: "warning" }) {
  return (
    <div className="flex min-w-0 flex-[1_1_150px] flex-col gap-0.5 border-r border-border px-3.5 py-2.5 last:border-r-0">
      <span className="text-xs text-muted-foreground">{label}</span>
      <span className={cn("font-display text-[22px] leading-tight font-bold tabular-nums", tone === "warning" && "text-warning")}>
        {value}
      </span>
      <span className="text-2xs text-muted-foreground">{note}</span>
    </div>
  );
}

/** The results list. A teacher's page is only this, with its own header;
 *  an admin sees it as the Results tab. */
function ResultsView({ header }: { header: boolean }) {
  const [draft, setDraft] = useState("");
  const [q, setQ] = useState("");
  const [cls, setCls] = useState<string | undefined>(undefined);
  const [status, setStatus] = useState<ReviewStatus | "any">("any");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);

  const filter = {
    class: cls,
    q: q || undefined,
    status: status === "any" ? undefined : status,
    skip: (page - 1) * pageSize,
    limit: pageSize,
  };
  const { data, isLoading, isError } = useQuery({
    queryKey: [...literacyKeys.results, filter],
    queryFn: () => literacyService.results(filter),
    placeholderData: keepPreviousData,
  });

  const canGrade = data?.can_grade ?? false;
  const applied = data?.class ?? cls ?? MINE;
  const filtered = !!q || status !== "any" || (cls !== undefined && cls !== MINE);

  const reset = () => { setDraft(""); setQ(""); setCls(undefined); setStatus("any"); setPage(1); };

  return (
    <div className="flex flex-col gap-3">
      {header && (
        <header className="flex flex-col gap-1">
          <h2 className="type-page-title text-[26px]">Literacy test</h2>
          <p className="max-w-[820px] text-[14px] text-muted-foreground">
            {canGrade
              ? "Your students' results. Review essays the AI graded and revise a grade when needed."
              : "Your students' literacy test results."}
          </p>
          <p className="text-xs text-muted-foreground">
            Test rules are set by an admin, and each student takes the test only once.
          </p>
        </header>
      )}

      {data && !canGrade && (
        <div role="note" className="flex items-start gap-2.5 rounded-lg border border-border bg-sidebar px-3.5 py-2.5 text-sm leading-normal text-ink-body">
          <Info className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden />
          <span>
            <strong className="font-semibold">You are not a grader for the literacy test.</strong>{" "}
            You can see your students&apos; results and read their answers, but only teachers an admin has
            approved can review essays and change grades.
          </span>
        </div>
      )}

      {isError && <Alert variant="error">Literacy results could not be loaded. Please try again.</Alert>}

      {data && (
        <div className="flex flex-wrap rounded-lg border border-border bg-card">
          <Tile
            label="Total submitted"
            value={data.tiles.submitted}
            note={applied === ALL ? `Of ${data.tiles.students} students` : `Of ${data.tiles.students} students in your classes`}
          />
          <Tile
            label="Needs grading"
            value={data.tiles.needs_grading}
            note={canGrade ? "Essays not graded yet" : "Waiting for a grader"}
            tone="warning"
          />
        </div>
      )}

      <form
        role="search"
        className="flex flex-wrap items-center gap-1.5"
        onSubmit={(e) => { e.preventDefault(); setQ(draft.trim()); setPage(1); }}
      >
        <Input
          aria-label="Search by student name or ID"
          placeholder="Search by student name or ID"
          className="min-w-0 flex-[1_1_240px]"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
        />
        <ClassFilter
          value={applied}
          onChange={(v) => { setCls(v); setPage(1); }}
          classes={data?.classes ?? []}
          canGrade={canGrade}
        />
        <Select
          value={status}
          onValueChange={(v) => { setStatus(isReviewStatus(v) ? v : "any"); setPage(1); }}
        >
          <SelectTrigger aria-label="Filter by review status" className="w-[190px]">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="any">Any review status</SelectItem>
            {REVIEW_STATUSES.map((s) => <SelectItem key={s.value} value={s.value}>{s.label}</SelectItem>)}
          </SelectContent>
        </Select>
        <Button type="submit"><Search />Search</Button>
        <Button type="button" variant="secondary" onClick={reset}><RotateCcw />Reset</Button>
      </form>

      {isLoading ? (
        <EmptyState>Loading results...</EmptyState>
      ) : data && data.items.length === 0 ? (
        <EmptyState>
          {filtered ? "No results match your filters." : "No literacy tests submitted yet."}
        </EmptyState>
      ) : data ? (
        <>
          <Table containerClassName="max-h-[560px]" className="min-w-[860px]">
            <TableHeader>
              <TableRow>
                <TableHead>Student</TableHead>
                <TableHead className="w-[130px]">MC / Essay</TableHead>
                <TableHead className="w-[130px]">Submitted</TableHead>
                <TableHead className="w-[80px]">Total</TableHead>
                <TableHead className="w-[170px]">Review</TableHead>
                <TableHead className="w-[70px]"><span className="sr-only">Actions</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.items.map((r) => {
                const st = reviewStatus(r.review_status);
                return (
                  <TableRow key={r.attempt_id}>
                    <TableCell>
                      <div className="flex min-w-0 items-center gap-2">
                        <Initial name={r.full_name} className="size-7 text-2xs font-bold" />
                        <div className="flex min-w-0 flex-col">
                          <span className="truncate font-semibold text-foreground">{r.full_name}</span>
                          <span className="font-mono text-2xs text-muted-foreground">{r.id_number ?? "—"}</span>
                        </div>
                      </div>
                    </TableCell>
                    <TableCell className="text-muted-foreground tabular-nums">
                      {r.mc_score}/{r.mc_max} · {r.essay_score}/{r.essay_max}
                    </TableCell>
                    <TableCell className="whitespace-nowrap text-muted-foreground">{submittedLabel(r.submitted_at)}</TableCell>
                    <TableCell><strong className="text-foreground tabular-nums">{totalLabel(r.total)}</strong></TableCell>
                    <TableCell><Badge variant={st.variant}>{st.label}</Badge></TableCell>
                    {/* D-037: a teacher who is not a grader reads the answers (View). */}
                    <TableCell>
                      <Link
                        href={`/literacy/results/${r.attempt_id}`}
                        className="font-semibold text-primary hover:underline"
                        aria-label={`${canGrade ? "Review" : "View"} ${r.full_name}'s attempt`}
                      >
                        {canGrade ? "Review" : "View"}
                      </Link>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
          <Pagination
            page={page}
            pageSize={pageSize}
            total={data.total}
            onPageChange={setPage}
            onPageSizeChange={(size) => { setPageSize(size); setPage(1); }}
            pageSizeOptions={[10, 20, 50]}
            noun="results"
          />
        </>
      ) : null}
    </div>
  );
}

/** The admin's tab counts: essays to review, live questions, graders. */
function useTabCounts(enabled: boolean) {
  const results = useQuery({
    queryKey: [...literacyKeys.results, "tabCount"],
    queryFn: () => literacyService.results({ class: ALL, skip: 0, limit: 1 }),
    enabled,
  });
  const bank = useQuery({
    queryKey: [...bankKeys.all, "tabCount"],
    queryFn: () => literacyService.questions({ skip: 0, limit: 1 }),
    enabled,
  });
  const teachers = useLiteracyTeachers();
  return {
    review: results.data?.tiles.needs_grading,
    questions: bank.data ? bank.data.mcq_count + bank.data.essay_count : undefined,
    graders: teachers.data ? `${teachers.data.filter((t) => t.is_grader).length} of ${teachers.data.length}` : undefined,
  };
}

function AdminLiteracyTabs({ initialTab }: { initialTab: LiteracyTab }) {
  const router = useRouter();
  const [tab, setTab] = useState<LiteracyTab>(initialTab);
  const counts = useTabCounts(true);
  const change = (next: string) => {
    const t = literacyTab(next);
    setTab(t);
    router.replace(t === "results" ? "/literacy/results" : `/literacy/results?tab=${t}`, { scroll: false });
  };
  return (
    <div className="flex flex-col gap-3">
      <header className="flex flex-col gap-1">
        <h2 className="type-page-title text-[26px]">Literacy test</h2>
        <p className="max-w-[820px] text-[14px] text-muted-foreground">
          Every student takes the literacy test once, before using the rest of the platform. Build the question bank,
          choose who grades and review results.
        </p>
      </header>
      <LiteracyRequirement />
      <Tabs value={tab} onValueChange={change}>
        <TabsList>
          <TabsTrigger value="results">
            Results{counts.review ? <TabsCount>{counts.review} to review</TabsCount> : null}
          </TabsTrigger>
          <TabsTrigger value="bank">
            Question bank{counts.questions !== undefined && <TabsCount>{counts.questions}</TabsCount>}
          </TabsTrigger>
          <TabsTrigger value="graders">
            Graders{counts.graders !== undefined && <TabsCount>{counts.graders}</TabsCount>}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="results"><ResultsView header={false} /></TabsContent>
        <TabsContent value="bank"><QuestionBankTab /></TabsContent>
        <TabsContent value="graders"><GradersTab /></TabsContent>
      </Tabs>
    </div>
  );
}

/** The Literacy test page. Teachers get their results; an admin also
 *  authors the bank and chooses the graders (D-026 Q-1). */
export function TeacherLiteracyScreen({ initialTab = null }: { initialTab?: string | null }) {
  const { user } = useCurrentUser();
  return (
    <DashboardLayout title="Literacy test">
      {!user ? null : isAdmin(user) ? <AdminLiteracyTabs initialTab={literacyTab(initialTab)} /> : <ResultsView header />}
    </DashboardLayout>
  );
}
