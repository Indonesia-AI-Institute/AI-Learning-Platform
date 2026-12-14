"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Check, Lock } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { RichText } from "@/components/tasks/RichText";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { useLiteracyTest, useLiteracyTestMutations } from "@/hooks/useLiteracy";
import { getErrorMessage } from "@/lib/errors";
import { choiceLetter } from "@/lib/literacy";
import {
  ESSAY_MAX_CHARS,
  answeredLabel,
  blankListLabel,
  blankPositions,
  draftOf,
  isAnswered,
  pointsLabel,
  questionGridNote,
  wordLabel,
  type DraftAnswer,
} from "@/lib/literacyTest";
import { cn } from "@/lib/utils";
import type { LiteracyTestResult, LiteracyTestView } from "@/types/literacy.types";

// The student's literacy test (designs Student-DashboardLocked and
// Student-LiteracyTest, 2026-12-11) with the PRD's rules (D-019 = A): one
// attempt, no time limit (D-015), the gate's own message, and the score
// only once it is final. Answers save as the student goes, so Save and exit
// keeps them for later.

/** The PRD's message for a student held at the test (p.22). */
export const GATE_MESSAGE = "Take the literacy test to start using your classes. You can take it once.";

const ESSAY_SAVE_DELAY = 800;

type SaveState = "idle" | "saving" | "saved" | "error";

export function StudentLiteracyTestScreen() {
  const { data, isLoading, error } = useLiteracyTest();
  const { start, save, submit } = useLiteracyTestMutations();
  // The test opens only from the card (Start or Continue), so a student
  // coming back after Save and exit lands on the card, with Logout in reach.
  const [running, setRunning] = useState(false);

  if (data?.state === "in_progress" && running) {
    return <TestRunner view={data} save={save} submit={submit} onExit={() => setRunning(false)} />;
  }

  return (
    <DashboardLayout title="Literacy test">
      {isLoading && <p className="py-16 text-center text-sm text-muted-foreground">Loading...</p>}
      {error && <Alert variant="error">{getErrorMessage(error, "The literacy test could not be loaded. Please try again.")}</Alert>}
      {data?.state === "submitted" && data.result && <TestDone result={data.result} />}
      {data && data.state !== "submitted" && (
        <GateCard
          ready={data.ready}
          inProgress={data.state === "in_progress"}
          pending={start.isPending}
          error={start.error ? getErrorMessage(start.error, "The test could not be started. Please try again.") : null}
          // Start returns the attempt in progress too, with the answers
          // saved before the student left.
          onStart={() => start.mutate(undefined, { onSuccess: () => setRunning(true) })}
        />
      )}
    </DashboardLayout>
  );
}

function GateCard({ ready, inProgress, pending, error, onStart }: {
  ready: boolean;
  inProgress: boolean;
  pending: boolean;
  error: string | null;
  onStart: () => void;
}) {
  return (
    <section aria-labelledby="gate-title" className="mx-auto mt-10 flex w-full max-w-[520px] flex-col items-start gap-4 rounded-xl border border-border bg-card p-8">
      <div className="flex size-11 items-center justify-center rounded-xl bg-primary/10 text-primary">
        <Lock className="size-[22px]" aria-hidden="true" />
      </div>
      <h2 id="gate-title" className="font-display text-xl font-semibold tracking-[-0.01em]">Literacy test</h2>
      <p className="text-sm leading-relaxed text-ink-subtle">{GATE_MESSAGE}</p>
      {error && <Alert variant="error">{error}</Alert>}
      {ready ? (
        <div className="mt-1 flex flex-wrap items-center gap-2.5">
          <Button onClick={onStart} disabled={pending}>
            {inProgress ? "Continue the literacy test" : "Start the literacy test"}
          </Button>
          <span className="text-xs text-muted-foreground">
            {inProgress ? "Your saved answers are kept." : "Everything opens as soon as you submit your answers."}
          </span>
        </div>
      ) : (
        <p className="text-sm font-semibold text-ink-body">The literacy test is not ready yet.</p>
      )}
    </section>
  );
}

function TestDone({ result }: { result: LiteracyTestResult }) {
  const hasEssays = result.essay_max > 0;
  return (
    <section aria-labelledby="done-title" className="mx-auto mt-6 flex w-full max-w-[560px] flex-col gap-4 rounded-xl border border-border bg-card p-7">
      <div className="flex size-10 items-center justify-center rounded-full bg-success-soft text-success">
        <Check className="size-5" aria-hidden="true" />
      </div>
      <h2 id="done-title" className="font-display text-2xl font-bold tracking-[-0.02em] text-primary">Test submitted</h2>
      <p className="text-sm leading-normal text-ink-body">
        Thank you. Your multiple choice answers are graded.
        {hasEssays && " Your essays are being graded by AI and a teacher may adjust the grade."}
      </p>
      <dl className="flex flex-col rounded-lg border border-border text-sm">
        <div className="flex justify-between border-b border-border px-3.5 py-3">
          <dt className="text-muted-foreground">Multiple choice</dt>
          <dd className="font-bold tabular-nums">{result.mc_score} / {result.mc_max}</dd>
        </div>
        {hasEssays && (
          <div className="flex justify-between border-b border-border px-3.5 py-3">
            <dt className="text-muted-foreground">Essay</dt>
            <dd>
              {result.final && result.essay_score !== null ? (
                <span className="font-bold tabular-nums">{result.essay_score} / {result.essay_max}</span>
              ) : (
                <span className="rounded-full bg-warning-soft px-2 py-0.5 text-xs font-semibold text-warning">Grading</span>
              )}
            </dd>
          </div>
        )}
        <div className="flex justify-between px-3.5 py-3">
          <dt className="text-muted-foreground">Unanswered</dt>
          <dd className="tabular-nums">{result.blank}</dd>
        </div>
      </dl>
      <div>
        <Button asChild>
          <Link href="/dashboard">Go to dashboard</Link>
        </Button>
      </div>
    </section>
  );
}

type Mutations = ReturnType<typeof useLiteracyTestMutations>;

function TestRunner({ view, save, submit, onExit }: {
  view: LiteracyTestView;
  save: Mutations["save"];
  submit: Mutations["submit"];
  onExit: () => void;
}) {
  const questions = view.questions;
  const total = questions.length;
  const [cur, setCur] = useState(0);
  const [answers, setAnswers] = useState<Record<number, DraftAnswer>>(() =>
    Object.fromEntries(questions.map((q) => [q.position, draftOf(q)])));
  const [saveState, setSaveState] = useState<SaveState>("idle");
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [exitOpen, setExitOpen] = useState(false);

  // Essays save after a pause in typing, and at once on leaving the
  // question; every save in flight is awaited before submit or exit.
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const pendingEssay = useRef<{ position: number; text: string } | null>(null);
  const inFlight = useRef(new Set<Promise<unknown>>());

  const send = useCallback((position: number, answer: DraftAnswer, type: "MCQ" | "ESSAY") => {
    setSaveState("saving");
    const body = type === "MCQ"
      ? { chosen_index: typeof answer === "number" ? answer : null }
      : { essay_text: typeof answer === "string" && answer.trim() ? answer : null };
    const p = save.mutateAsync({ position, answer: body })
      .then(() => setSaveState("saved"))
      .catch(() => setSaveState("error"))
      .finally(() => inFlight.current.delete(p));
    inFlight.current.add(p);
    return p;
  }, [save]);

  const flush = useCallback(async () => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
    const p = pendingEssay.current;
    pendingEssay.current = null;
    if (p) send(p.position, p.text, "ESSAY");
    await Promise.all([...inFlight.current]);
  }, [send]);

  useEffect(() => () => { if (timer.current) clearTimeout(timer.current); }, []);

  const q = questions[cur];
  const answered = useMemo(() => questions.filter((x) => isAnswered(x, answers[x.position] ?? null)).length, [questions, answers]);
  const blanks = blankPositions(questions, answers);
  const last = cur === total - 1;

  const go = (i: number) => {
    void flush();
    setCur(Math.max(0, Math.min(total - 1, i)));
  };

  const pick = (index: number) => {
    setAnswers((a) => ({ ...a, [q.position]: index }));
    void send(q.position, index, "MCQ");
  };

  const type = (text: string) => {
    setAnswers((a) => ({ ...a, [q.position]: text }));
    pendingEssay.current = { position: q.position, text };
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => void flush(), ESSAY_SAVE_DELAY);
  };

  const doSubmit = async () => {
    await flush();
    submit.mutate();
  };

  const leave = async () => {
    await flush();
    onExit();
  };

  const statusText = { idle: "", saving: "Saving…", saved: "Saved", error: "Not saved. Check your connection." }[saveState];
  const essayText = typeof answers[q.position] === "string" ? (answers[q.position] as string) : "";

  return (
    <div className="flex h-screen flex-col overflow-hidden bg-background">
      <header className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-b border-border bg-sidebar px-6 py-2.5">
        <span className="font-display text-[15px] font-bold">Literacy test</span>
        <div className="flex flex-wrap items-center gap-4">
          <div className="flex items-center gap-2.5">
            <span className="text-sm tabular-nums text-ink-body">{answeredLabel(answered, total)}</span>
            <div role="progressbar" aria-label="Questions answered" aria-valuemin={0} aria-valuemax={total} aria-valuenow={answered}
              className="h-1.5 w-[140px] overflow-hidden rounded-full bg-muted">
              <div className="h-full bg-primary" style={{ width: `${total ? Math.round((answered / total) * 100) : 0}%` }} />
            </div>
          </div>
          {statusText && (
            <span role="status" className={cn("flex items-center gap-1 text-xs", saveState === "error" ? "font-semibold text-destructive" : "text-muted-foreground")}>
              {saveState === "saved" && <Check className="size-3.5 text-success" aria-hidden="true" />}
              {statusText}
            </span>
          )}
          <Button variant="secondary" size="sm" onClick={() => setExitOpen(true)}>Save and exit</Button>
        </div>
      </header>

      <div className="flex min-h-0 flex-1 flex-wrap">
        <main className="flex min-h-0 min-w-0 flex-[999_1_520px] flex-col items-center overflow-y-auto px-8 py-6">
          <div className="flex w-full max-w-[1240px] flex-wrap items-start gap-4">
            <section aria-labelledby="q-title" className="flex min-w-0 flex-[1_1_440px] flex-col gap-3.5 rounded-xl border border-border bg-card p-6">
              <div className="flex flex-wrap items-center gap-2">
                <span className="type-label">Question {q.position} of {total}</span>
                <span className={cn("rounded-full px-2 py-0.5 text-xs font-semibold",
                  q.type === "MCQ" ? "bg-primary/10 text-primary" : "bg-warning-soft text-warning")}>
                  {q.type === "MCQ" ? "Multiple choice" : "Essay"}
                </span>
                <span className="text-xs text-muted-foreground">{pointsLabel(q.max_score)}</span>
              </div>
              <h1 id="q-title" className="sr-only">Question {q.position}</h1>
              <RichText variant="literacy" html={q.prompt} className="text-[15px] leading-7 text-foreground" />
            </section>

            <section aria-label="Your answer" className="flex min-w-0 flex-[1_1_380px] flex-col gap-3.5 rounded-xl border border-border bg-card p-6">
              <h2 className="type-label">{q.type === "MCQ" ? "Choose one answer" : "Write your answer"}</h2>
              {q.type === "MCQ" ? (
                <div role="radiogroup" aria-labelledby="q-title" className="flex flex-col gap-2">
                  {q.options.map((opt, i) => {
                    const on = answers[q.position] === i;
                    return (
                      <button key={i} type="button" role="radio" aria-checked={on} onClick={() => pick(i)}
                        className={cn("flex w-full items-start gap-3 rounded-lg border px-3.5 py-3 text-left text-sm leading-normal",
                          on ? "border-primary bg-primary/10" : "border-input bg-card hover:bg-muted/50")}>
                        <span className={cn("flex size-6 shrink-0 items-center justify-center rounded-full text-xs font-bold",
                          on ? "bg-primary text-primary-foreground" : "bg-muted text-ink-subtle")}>{choiceLetter(i)}</span>
                        <span className="min-w-0 flex-1 pt-0.5 [overflow-wrap:anywhere]">{opt}</span>
                      </button>
                    );
                  })}
                </div>
              ) : (
                <div className="flex flex-col gap-2">
                  <label htmlFor="essay" className="sr-only">Your answer</label>
                  <textarea id="essay" rows={14} maxLength={ESSAY_MAX_CHARS} placeholder="Write your answer here"
                    value={essayText} onChange={(e) => type(e.target.value)} onBlur={() => void flush()}
                    className="w-full resize-y rounded-lg border border-input bg-card px-3.5 py-3 text-sm leading-normal" />
                  <div className="flex flex-wrap justify-between gap-2 text-xs text-muted-foreground">
                    <span>Write in your own words. A few clear sentences is enough.</span>
                    <span className="tabular-nums">{wordLabel(essayText)}</span>
                  </div>
                </div>
              )}
              <div className="mt-auto flex items-center justify-between gap-2 border-t border-border pt-3.5">
                <Button variant="secondary" onClick={() => go(cur - 1)} disabled={cur === 0}>Previous</Button>
                <Button onClick={() => (last ? setConfirmOpen(true) : go(cur + 1))}>{last ? "Submit answers" : "Next"}</Button>
              </div>
            </section>
          </div>
        </main>

        <aside aria-label="Question list" className="flex min-h-0 flex-[0_0_300px] flex-col gap-4 overflow-y-auto border-l border-border bg-card px-5 py-6">
          <h2 className="font-display text-[15px] font-semibold">Questions</h2>
          <div className="grid grid-cols-6 gap-1.5">
            {questions.map((x, i) => {
              const isCur = i === cur;
              const done = isAnswered(x, answers[x.position] ?? null);
              return (
                <button key={x.position} type="button" onClick={() => go(i)}
                  aria-label={`Question ${x.position}, ${done ? "answered" : "not answered"}`}
                  aria-current={isCur ? "step" : undefined}
                  className={cn("h-[34px] rounded-md border text-sm font-semibold tabular-nums",
                    isCur ? "border-primary bg-primary text-primary-foreground"
                      : done ? "border-primary/40 bg-primary/10 text-primary" : "border-input bg-card text-ink-body")}>
                  {x.position}
                </button>
              );
            })}
          </div>
          <p className="text-xs leading-normal text-muted-foreground">{questionGridNote(questions)}</p>
          <ul className="flex flex-col gap-1.5 text-xs text-ink-body">
            <li className="flex items-center gap-2"><span className="size-3.5 rounded bg-primary" />Current</li>
            <li className="flex items-center gap-2"><span className="size-3.5 rounded border border-primary/40 bg-primary/10" />Answered</li>
            <li className="flex items-center gap-2"><span className="size-3.5 rounded border border-input bg-card" />Not answered</li>
          </ul>
          <div className="mt-auto flex flex-col gap-2">
            <Button className="border-foreground bg-foreground hover:border-foreground/90 hover:bg-foreground/90" onClick={() => setConfirmOpen(true)}>Submit answers</Button>
            <span className="text-xs leading-normal text-muted-foreground">You can submit with unanswered questions, but they score zero.</span>
          </div>
        </aside>
      </div>

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={(o) => { setConfirmOpen(o); if (!o) submit.reset(); }}
        title="Submit your answers?"
        description={
          <span className="flex flex-col gap-2.5">
            <span>{answeredLabel(answered, total)}. After you submit you cannot change your answers or take the test again.</span>
            {blanks.length > 0 && (
              <span className="rounded-md bg-warning-soft px-2.5 py-2 text-xs text-warning">
                Not answered: {blankListLabel(blanks)}. These score zero.
              </span>
            )}
            {submit.error && (
              <span className="text-xs font-semibold text-destructive">
                {getErrorMessage(submit.error, "Your answers could not be submitted. Please try again.")}
              </span>
            )}
          </span>
        }
        cancelLabel="Keep working"
        confirmLabel="Submit answers"
        pending={submit.isPending}
        onConfirm={() => void doSubmit()}
      />

      <ConfirmDialog
        open={exitOpen}
        onOpenChange={setExitOpen}
        title="Leave the test?"
        description="Your answers are saved. You can come back and finish later."
        cancelLabel="Stay in the test"
        confirmLabel="Save and exit"
        onConfirm={() => { setExitOpen(false); void leave(); }}
      />
    </div>
  );
}
