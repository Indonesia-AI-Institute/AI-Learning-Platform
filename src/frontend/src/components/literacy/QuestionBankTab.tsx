"use client";

import { useState } from "react";
import { Pencil, Plus, RotateCcw, Search, Trash2 } from "lucide-react";

import { TypeToConfirmDialog } from "@/components/admin/CatalogParts";
import { QuestionDialog } from "@/components/literacy/QuestionDialog";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/empty-state";
import { Input } from "@/components/ui/input";
import { Pagination } from "@/components/ui/pagination";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useQuestionBank, useQuestionMutations } from "@/hooks/useLiteracy";
import { bankNote, DELETE_TEXT, LAST_QUESTION_WARNING, questionMeta, typeChip } from "@/lib/literacyBank";
import { cn } from "@/lib/utils";
import type { LiteracyQuestionSummary, LiteracyQuestionType } from "@/types/literacy.types";

type TypeFilter = "all" | LiteracyQuestionType;

/** The admin's question bank (Admin-Literacy design, A-7, D-026). */
export function QuestionBankTab() {
  const [draft, setDraft] = useState("");
  const [q, setQ] = useState("");
  const [type, setType] = useState<TypeFilter>("all");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [editing, setEditing] = useState<{ id: string | null } | null>(null);
  const [deleting, setDeleting] = useState<LiteracyQuestionSummary | null>(null);
  const { remove } = useQuestionMutations();

  const filter = {
    q: q || undefined,
    type: type === "all" ? undefined : type,
    skip: (page - 1) * pageSize,
    limit: pageSize,
  };
  const { data, isLoading, isError } = useQuestionBank(filter);
  const filtered = !!q || type !== "all";
  const live = data ? data.mcq_count + data.essay_count : 0;

  const reset = () => { setDraft(""); setQ(""); setType("all"); setPage(1); };

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-sm text-muted-foreground">{data ? bankNote(data.mcq_count, data.essay_count) : " "}</p>
        <Button onClick={() => setEditing({ id: null })}><Plus />New question</Button>
      </div>

      <form
        role="search"
        className="flex flex-wrap items-center gap-1.5"
        onSubmit={(e) => { e.preventDefault(); setQ(draft.trim()); setPage(1); }}
      >
        <Input
          aria-label="Search questions"
          placeholder="Search by title, text or ID"
          className="min-w-0 flex-[1_1_240px]"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
        />
        <Select value={type} onValueChange={(v) => { setType(v === "MCQ" || v === "ESSAY" ? v : "all"); setPage(1); }}>
          <SelectTrigger aria-label="Filter by type" className="w-[170px]">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All types</SelectItem>
            <SelectItem value="MCQ">Multiple choice</SelectItem>
            <SelectItem value="ESSAY">Essay</SelectItem>
          </SelectContent>
        </Select>
        <Button type="submit"><Search />Search</Button>
        <Button type="button" variant="secondary" onClick={reset}><RotateCcw />Reset</Button>
      </form>

      {isError && <Alert variant="error">The question bank could not be loaded. Please try again.</Alert>}

      {isLoading ? (
        <EmptyState>Loading questions...</EmptyState>
      ) : data && data.items.length === 0 ? (
        <EmptyState>
          {filtered ? "No questions match your filters." : "No questions yet. Add the first question to start the literacy test."}
        </EmptyState>
      ) : data ? (
        <>
          <Table containerClassName="max-h-[560px]" className="min-w-[640px]">
            <TableHeader>
              <TableRow>
                <TableHead className="w-[90px]">Type</TableHead>
                <TableHead>Question</TableHead>
                <TableHead className="w-[60px] text-right">Pts</TableHead>
                <TableHead className="w-[96px]"><span className="sr-only">Actions</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.items.map((item) => {
                const chip = typeChip(item.type);
                return (
                  <TableRow key={item.id}>
                    <TableCell>
                      <span className={cn("rounded-full px-2 py-0.5 text-2xs font-semibold", chip.className)}>{chip.label}</span>
                    </TableCell>
                    <TableCell>
                      <div className="flex min-w-0 flex-col">
                        <span className="truncate font-semibold text-foreground">{item.title}</span>
                        <span className="font-mono text-2xs text-muted-foreground">{questionMeta(item.code, item.image_count)}</span>
                      </div>
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{item.max_score}</TableCell>
                    <TableCell>
                      <div className="flex justify-end gap-1">
                        <Button variant="ghost" size="icon" aria-label={`Edit ${item.title}`} onClick={() => setEditing({ id: item.id })}>
                          <Pencil />
                        </Button>
                        <Button variant="ghost" size="icon" aria-label={`Delete ${item.title}`} onClick={() => setDeleting(item)}>
                          <Trash2 />
                        </Button>
                      </div>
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
            noun="questions"
          />
        </>
      ) : null}

      <QuestionDialog
        open={editing !== null}
        questionId={editing?.id ?? null}
        onOpenChange={(open) => { if (!open) setEditing(null); }}
      />

      <TypeToConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => { if (!open) { setDeleting(null); remove.reset(); } }}
        title="Delete question?"
        description={
          <div className="flex flex-col gap-2">
            {deleting && <span className="font-semibold text-foreground">{deleting.title}</span>}
            <span>{DELETE_TEXT}</span>
            {live === 1 && <Alert variant="warning">{LAST_QUESTION_WARNING}</Alert>}
          </div>
        }
        word="confirm"
        confirmLabel="Delete question"
        pending={remove.isPending}
        error={remove.error}
        onConfirm={() => {
          if (!deleting) return;
          remove.mutate(deleting.id, {
            onSuccess: () => {
              setDeleting(null);
              // The last row of a page went: show the page before it.
              if (data && data.items.length === 1 && page > 1) setPage(page - 1);
            },
          });
        }}
      />
    </div>
  );
}
