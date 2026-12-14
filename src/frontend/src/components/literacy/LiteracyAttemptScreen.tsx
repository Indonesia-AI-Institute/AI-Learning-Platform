"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { BackLink, Initial } from "@/components/admin/CatalogParts";
import { ReviseGradeDialog } from "@/components/literacy/ReviseGradeDialog";
import { RichText } from "@/components/tasks/RichText";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { EmptyState } from "@/components/ui/empty-state";
import { literacyKeys, useGradeMutations } from "@/hooks/useLiteracy";
import { getErrorMessage } from "@/lib/errors";
import { choiceLetter, gradingStatus, isWrongChoice, plural, submittedLabel, totalLabel } from "@/lib/literacy";
import { cn } from "@/lib/utils";
import { literacyService } from "@/services/literacy.service";
import type { LiteracyAnswer } from "@/types/literacy.types";

// The attempt page for graders and admins (Teacher-LiteracyAttempt design,
// AS-6): every question with the student's answer, auto-scored choices,
// and each essay's AI grade, feedback and status, with Revise and Restore.

type Filter = "all" | "wrong" | "essay";

function Summary({ label, value, note, accent }: { label: string; value: string; note: string; accent?: boolean }) {
  return (
    <div className="flex min-w-0 flex-[1_1_140px] flex-col gap-0.5 border-r border-border px-3.5 py-2.5 last:border-r-0">
      <span className="text-xs text-muted-foreground">{label}</span>
      <span className={cn("font-display text-[22px] leading-tight font-bold tabular-nums", accent && "text-primary")}>{value}</span>
      <span className="text-2xs text-muted-foreground">{note}</span>
    </div>
  );
}

function ChoiceCard({ a }: { a: LiteracyAnswer }) {
  const right = !isWrongChoice(a);
  const option = (i: number | null) => (i === null ? "No answer" : `${choiceLetter(i)}. ${a.options[i] ?? ""}`);
  return (
    <div className="flex flex-col gap-1.5">
      <div className={cn(
        "rounded-md border px-2.5 py-2 text-sm",
        right ? "border-[#C9D6B0] bg-[#F2F6EA]" : "border-[#EBC4BE] bg-[#FDF1EF]",
      )}>
        <span className="text-muted-foreground">Student answered </span>
        <strong>{option(a.chosen_index)}</strong>
      </div>
      {!right && (
        <div className="rounded-md border border-[#C9D6B0] bg-[#F2F6EA] px-2.5 py-2 text-sm">
          <span className="text-muted-foreground">Correct answer </span>
          <strong>{option(a.correct_index)}</strong>
        </div>
      )}
    </div>
  );
}

function EssayCard({ a, onRevise, onRestore }: { a: LiteracyAnswer; onRevise: () => void; onRestore: () => void }) {
  const revised = a.revised_score !== null;
  return (
    <div className="flex flex-col gap-2">
      <div className="rounded-md border border-border bg-background px-3 py-2.5 text-sm leading-relaxed whitespace-pre-wrap text-ink-body">
        {a.essay_text || "No answer."}
      </div>
      <div className="flex flex-col gap-0.5 rounded-md bg-sidebar px-3 py-2.5">
        <span className="font-mono text-2xs tracking-[0.06em] text-muted-foreground uppercase">
          {a.ai_score !== null
            ? `AI grade ${a.ai_score} / ${a.max_score}`
            : a.grading_status === "FAILED"
              ? "AI grading failed"
              : "AI grading in progress"}
        </span>
        <span className="text-sm leading-normal text-ink-body">
          {a.ai_feedback ??
            (a.grading_status === "FAILED"
              ? "The AI could not grade this essay. Enter a score with Revise grade."
              : "The AI has not graded this essay yet.")}
        </span>
      </div>
      {revised && (
        <div className="rounded-md bg-warning-soft px-3 py-2 text-sm leading-normal text-warning">
          Revised by {a.revised_by_name ?? "a grader"} from {a.ai_score ?? "no grade"} to {a.revised_score}. Reason:{" "}
          {a.revision_reason}
        </div>
      )}
      <div className="flex gap-2">
        <Button variant="secondary" onClick={onRevise}>Revise grade</Button>
        {revised && a.ai_score !== null && (
          <Button variant="secondary" onClick={onRestore}>Restore AI grade</Button>
        )}
      </div>
    </div>
  );
}

export function LiteracyAttemptScreen({ attemptId }: { attemptId: string }) {
  const { data: attempt, isLoading, error } = useQuery({
    queryKey: literacyKeys.attempt(attemptId),
    queryFn: () => literacyService.attempt(attemptId),
    retry: false,
  });
  const { revise, restore } = useGradeMutations(attemptId);
  const [filter, setFilter] = useState<Filter>("all");
  const [revising, setRevising] = useState<LiteracyAnswer | null>(null);
  const [restoring, setRestoring] = useState<LiteracyAnswer | null>(null);

  if (isLoading || !attempt) {
    return (
      <DashboardLayout title="Literacy test">
        <div className="space-y-3">
          <BackLink href="/literacy/results">Literacy test results</BackLink>
          {error
            ? <Alert variant="error">{getErrorMessage(error, "This attempt could not be loaded.")}</Alert>
            : <EmptyState>Loading attempt...</EmptyState>}
        </div>
      </DashboardLayout>
    );
  }

  const choices = attempt.answers.filter((a) => a.type === "MCQ");
  const essays = attempt.answers.filter((a) => a.type === "ESSAY");
  const wrong = choices.filter(isWrongChoice);
  const revisedCount = essays.filter((a) => a.revised_score !== null).length;
  const shown = filter === "wrong" ? wrong : filter === "essay" ? essays : attempt.answers;
  const filters: { value: Filter; label: string; n: number }[] = [
    { value: "all", label: "All questions", n: attempt.answers.length },
    { value: "wrong", label: "Incorrect answers", n: wrong.length },
    { value: "essay", label: "Essays", n: essays.length },
  ];

  const essayNote = revisedCount > 0
    ? `${revisedCount} revised by staff`
    : essays.some((a) => a.grading_status === "PENDING" || a.grading_status === "FAILED")
      ? "Not every essay is graded"
      : "Graded by AI";

  return (
    <DashboardLayout title="Literacy test">
      <div className="flex flex-col gap-3">
        <header className="flex flex-col gap-1.5">
          <BackLink href="/literacy/results">Literacy test results</BackLink>
          <div className="flex flex-wrap items-center gap-3">
            <Initial name={attempt.student.full_name} className="size-10 text-base font-bold" />
            <div className="flex flex-col gap-0.5">
              <h2 className="type-page-title">{attempt.student.full_name}</h2>
              <span className="text-sm text-muted-foreground">
                <span className="font-mono text-xs">{attempt.student.id_number ?? "—"}</span>
                {attempt.class_names.length > 0 && ` · ${attempt.class_names.join(", ")}`}
                {attempt.submitted_at && ` · Submitted ${submittedLabel(attempt.submitted_at)}`}
              </span>
            </div>
          </div>
        </header>

        <div className="flex flex-wrap rounded-lg border border-border bg-card">
          <Summary
            label="Total score"
            value={totalLabel(attempt.total)}
            note={attempt.is_final
              ? `${attempt.mc_score + attempt.essay_score} of ${plural(attempt.mc_max + attempt.essay_max, "point")}`
              : "Final once every essay is graded"}
            accent
          />
          <Summary label="Multiple choice" value={`${attempt.mc_score} / ${attempt.mc_max}`} note="Graded automatically" />
          <Summary label="Essay" value={`${attempt.essay_score} / ${attempt.essay_max}`} note={essayNote} />
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <div role="group" aria-label="Filter questions" className="flex flex-wrap gap-1.5">
            {filters.map((f) => (
              <button
                key={f.value}
                type="button"
                aria-pressed={filter === f.value}
                onClick={() => setFilter(f.value)}
                className={cn(
                  "h-[30px] rounded-full border px-3 text-sm font-semibold",
                  filter === f.value ? "border-primary bg-accent text-accent-foreground" : "border-input bg-card text-ink-body hover:bg-muted",
                )}
              >
                {f.label} <span className="font-medium opacity-80">{f.n}</span>
              </button>
            ))}
          </div>
          {revisedCount > 0 && (
            <span className="rounded-md bg-warning-soft px-2.5 py-1 text-xs font-semibold text-warning">
              {plural(revisedCount, "essay grade")} revised. Totals above already include the changes.
            </span>
          )}
        </div>

        <div className="flex flex-col gap-2.5 pb-6">
          {shown.length === 0 && <EmptyState>No questions here.</EmptyState>}
          {shown.map((a) => {
            const isEssay = a.type === "ESSAY";
            const verdict = isEssay
              ? gradingStatus(a.grading_status)
              : isWrongChoice(a) ? { label: "Incorrect", variant: "error" as const } : { label: "Correct", variant: "success" as const };
            return (
              <article key={a.id} aria-label={`Question ${a.position}`}
                className="flex flex-col gap-2.5 rounded-lg border border-border bg-card px-4 py-3.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <span className="font-mono text-2xs tracking-[0.06em] text-muted-foreground uppercase">Question {a.position}</span>
                    <Badge variant={isEssay ? "warning" : "accent"}>{isEssay ? "Essay" : "Multiple choice"}</Badge>
                  </div>
                  <div className="flex items-center gap-2">
                    <strong className="text-sm tabular-nums">{a.score ?? "—"} / {a.max_score}</strong>
                    <Badge variant={verdict.variant}>{verdict.label}</Badge>
                  </div>
                </div>
                <div className="text-[14px] font-semibold leading-snug"><RichText variant="literacy" html={a.prompt} /></div>
                {isEssay
                  ? <EssayCard a={a} onRevise={() => { revise.reset(); setRevising(a); }} onRestore={() => { restore.reset(); setRestoring(a); }} />
                  : <ChoiceCard a={a} />}
              </article>
            );
          })}
        </div>
      </div>

      <ReviseGradeDialog
        attempt={attempt}
        answer={revising}
        onClose={() => setRevising(null)}
        pending={revise.isPending}
        error={revise.error ? getErrorMessage(revise.error, "The grade could not be saved. Please try again.") : null}
        onSave={(score, reason) => {
          if (!revising) return;
          revise.mutate({ answerId: revising.id, score, reason }, { onSuccess: () => setRevising(null) });
        }}
      />
      <ConfirmDialog
        open={restoring !== null}
        onOpenChange={(open) => { if (!open && !restore.isPending) setRestoring(null); }}
        title="Restore the AI grade?"
        description={
          <>
            The score goes back to what the AI gave ({restoring?.ai_score} out of {restoring?.max_score}) instead of
            your revised {restoring?.revised_score}. The total updates, and the reason is removed.
            {restore.error && (
              <span className="mt-2 block text-destructive">
                {getErrorMessage(restore.error, "The AI grade could not be restored. Please try again.")}
              </span>
            )}
          </>
        }
        confirmLabel="Restore AI grade"
        pending={restore.isPending}
        onConfirm={() => {
          if (!restoring) return;
          restore.mutate(restoring.id, { onSuccess: () => setRestoring(null) });
        }}
      />
    </DashboardLayout>
  );
}
