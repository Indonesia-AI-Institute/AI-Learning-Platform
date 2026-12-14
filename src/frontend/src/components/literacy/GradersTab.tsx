"use client";

import { useState } from "react";

import { Initial } from "@/components/admin/CatalogParts";
import { Alert } from "@/components/ui/alert";
import { EmptyState } from "@/components/ui/empty-state";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useLiteracyTeachers, useSetGraders } from "@/hooks/useLiteracy";
import { getErrorMessage } from "@/lib/errors";
import { filterTeachers, toggleGrader, type GraderFilter } from "@/lib/literacyBank";

const FILTERS: readonly { value: GraderFilter; label: string }[] = [
  { value: "all", label: "All teachers" },
  { value: "grade", label: "Can grade" },
  { value: "view", label: "Cannot grade" },
];

/** Who may review and grade the literacy test (Admin-Literacy design, A-8,
 *  D-013). The switch saves at once, sending the whole set. */
export function GradersTab() {
  const [q, setQ] = useState("");
  const [filter, setFilter] = useState<GraderFilter>("all");
  const { data, isLoading, isError } = useLiteracyTeachers();
  const save = useSetGraders();

  const rows = data ?? [];
  const graders = rows.filter((r) => r.is_grader).map((r) => r.user_id);
  const shown = filterTeachers(rows, q, filter);

  return (
    <div className="flex flex-col gap-3">
      <p className="text-sm text-muted-foreground">
        Teachers who cannot grade still see their own students&apos; results, but they cannot review essays or change grades.
      </p>

      <div className="flex flex-wrap items-center gap-1.5">
        <Input
          aria-label="Search teachers"
          placeholder="Search by name, email or class"
          className="min-w-0 flex-[1_1_240px]"
          value={q}
          onChange={(e) => setQ(e.target.value)}
        />
        <Select value={filter} onValueChange={(v) => setFilter(FILTERS.find((f) => f.value === v)?.value ?? "all")}>
          <SelectTrigger aria-label="Filter teachers" className="w-[170px]">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {FILTERS.map((f) => <SelectItem key={f.value} value={f.value}>{f.label}</SelectItem>)}
          </SelectContent>
        </Select>
      </div>

      {data && (
        <p className="text-sm text-ink-body">
          <strong className="font-semibold">{graders.length} of {rows.length}</strong> teachers can review and grade the literacy test.
        </p>
      )}

      {isError && <Alert variant="error">Teachers could not be loaded. Please try again.</Alert>}
      {save.isError && <Alert variant="error">{getErrorMessage(save.error, "The change could not be saved.")}</Alert>}

      {isLoading ? (
        <EmptyState>Loading teachers...</EmptyState>
      ) : data && shown.length === 0 ? (
        <EmptyState>{rows.length === 0 ? "No active teachers yet." : "No teachers match your filters."}</EmptyState>
      ) : data ? (
        <Table containerClassName="max-h-[560px]" className="min-w-[720px]">
          <TableHeader>
            <TableRow>
              <TableHead>Teacher</TableHead>
              <TableHead>Classes</TableHead>
              <TableHead className="w-[100px] text-right">Revisions</TableHead>
              <TableHead className="w-[150px]">Grading</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {shown.map((t) => (
              <TableRow key={t.user_id}>
                <TableCell>
                  <div className="flex min-w-0 items-center gap-2">
                    <Initial name={t.full_name} className="size-7 text-2xs font-bold" />
                    <div className="flex min-w-0 flex-col">
                      <span className="truncate font-semibold text-foreground">{t.full_name}</span>
                      <span className="truncate text-2xs text-muted-foreground">{t.email}</span>
                    </div>
                  </div>
                </TableCell>
                <TableCell className="text-muted-foreground">
                  {t.classes.length === 0 ? "—" : t.classes.join(", ")}
                </TableCell>
                <TableCell className="text-right tabular-nums">{t.revisions}</TableCell>
                <TableCell>
                  <label className="flex items-center gap-2 text-sm">
                    <Switch
                      checked={t.is_grader}
                      disabled={save.isPending}
                      aria-label={`${t.full_name} can grade`}
                      onCheckedChange={(on) => save.mutate(toggleGrader(graders, t.user_id, on))}
                    />
                    {t.is_grader ? "Can grade" : "View only"}
                  </label>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      ) : null}
    </div>
  );
}
