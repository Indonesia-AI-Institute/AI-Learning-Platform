"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { BackLink, Initial } from "@/components/admin/CatalogParts";
import { ReviseGradeDialog } from "@/components/literacy/ReviseGradeDialog";
import { RichText } from "@/components/tasks/RichText";
import { NoAccess } from "@/components/layout/NoAccess";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { EmptyState } from "@/components/ui/empty-state";
import { literacyKeys, useGradeMutations } from "@/hooks/useLiteracy";
import axios from "axios";
import { Lock } from "lucide-react";
import { getErrorMessage } from "@/lib/errors";
import { choiceLetter, gradingStatus, isWrongChoice, plural, submittedLabel, totalLabel } from "@/lib/literacy";
import { cn } from "@/lib/utils";
import { literacyService } from "@/services/literacy.service";
import type { LiteracyAnswer } from "@/types/literacy.types";

// The attempt page (Teacher-LiteracyAttempt design, AS-6): every question
// with the student's answer, auto-scored choices, and each essay's AI grade,
// feedback and status. Graders and admins get Revise and Restore; a teacher
// who is not a grader reads it only (Teacher-LiteracyView design, D-037).
// A 403 is the shared no-access page (PRD p.35).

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

/** What the essay's AI box says. A grader's score on an essay the AI never
 * graded is not "in progress" (it was the bug of 21 Dec, WP-13). */
export function aiGradeLine(a: Pick<LiteracyAnswer, "ai_score" | "ai_feedback" | "grading_status" | "max_score">): {
  title: string;
  text: string;
} {
  if (a.ai_score !== null) return { title: `AI grade ${a.ai_score} / ${a.max_score}`, text: a.ai_feedback ?? "" };
  switch (a.grading_status) {
    case "FAILED":
      return { title: "AI grading failed", text: a.ai_feedback ?? "The AI could not grade this essay. Enter a score with Revise grade." };
    case "REVISED":
      return { title: "No AI grade", text: "A grader scored this essay without an AI grade." };
    default:
      return { title: "AI grading in progress", text: a.ai_feedback ?? "The AI has not graded this essay yet." };
  }
}

function EssayCard({ a, canRevise, onRevise, onRestore }: {
  a: LiteracyAnswer; canRevise: boolean; onRevise: () => void; onRestore: () => void;
}) {
  const revised = a.revised_score !== null;
  const ai = aiGradeLine(a);
  return (
    <div className="flex flex-col gap-2">
      <div className="rounded-md border border-border bg-background px-3 py-2.5 text-sm leading-relaxed whitespace-pre-wrap text-ink-body">
        {a.essay_text || "No answer."}
      </div>
      <div className="flex flex-col gap-0.5 rounded-md bg-sidebar px-3 py-2.5">
        <span className="font-mono text-2xs tracking-[0.06em] text-muted-foreground uppercase">{ai.title}</span>
        {ai.text && <span className="text-sm leading-normal text-ink-body">{ai.text}</span>}
      </div>
      {revised && (
        <div className="rounded-md bg-warning-soft px-3 py-2 text-sm leading-normal text-warning">
          Revised by {a.revised_by_name ?? "a grader"} from {a.ai_score ?? "no grade"} to {a.revised_score}. Reason:{" "}
          {a.revision_reason}
        </div>
      )}
      {canRevise ? (
        <div className="flex gap-2">
          <Button variant="secondary" onClick={onRevise}>Revise grade</Button>
          {revised && a.ai_score !== null && (
            <Button variant="secondary" onClick={onRestore}>Restore AI grade</Button>
          )}
        </div>
      ) : (
        <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
          <Lock className="size-3.5" aria-hidden />View only. Only graders can revise this grade.
        </p>
      )}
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

  if (axios.isAxiosError(error) && error.response?.status === 403) {
    return (
      <DashboardLayout title="Literacy test">
        <NoAccess />
      </DashboardLayout>
    );
  }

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

        {!attempt.can_revise && (
          <div role="note" className="flex items-start gap-2.5 rounded-lg border border-border bg-sidebar px-3.5 py-2.5 text-sm leading-normal text-ink-body">
            <Lock className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden />
            <span>
              You can read this student&apos;s answers, but you are not a grader for the literacy test. Ask an admin if
              you need grading access.
            </span>
          </div>
        )}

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
                  ? <EssayCard a={a} canRevise={attempt.can_revise} onRevise={() => { revise.reset(); setRevising(a); }} onRestore={() => { restore.reset(); setRestoring(a); }} />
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
