"use client";

import { useState } from "react";

import { TEXTAREA } from "@/components/admin/CatalogParts";
import { RichText } from "@/components/tasks/RichText";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { REASON_MAX, revisionErrors, totalAfterRevision } from "@/lib/literacy";
import { cn } from "@/lib/utils";
import type { LiteracyAnswer, LiteracyAttempt } from "@/types/literacy.types";

// Revise an essay grade (PRD p.17): a whole number from 0 to the
// question's maximum, and a reason of 10 to 500 characters. The AI grade
// stays visible beside it (AS-6).
export function ReviseGradeDialog({ attempt, answer, onClose, onSave, pending, error }: {
  attempt: LiteracyAttempt;
  answer: LiteracyAnswer | null;
  onClose: () => void;
  onSave: (score: number, reason: string) => void;
  pending: boolean;
  error: string | null;
}) {
  return (
    <Dialog open={answer !== null} onOpenChange={(open) => { if (!open && !pending) onClose(); }}>
      <DialogContent className="max-w-[600px] gap-3.5 p-5">
        {answer && (
          <ReviseForm key={answer.id} attempt={attempt} answer={answer} onClose={onClose}
            onSave={onSave} pending={pending} error={error} />
        )}
      </DialogContent>
    </Dialog>
  );
}

function ReviseForm({ attempt, answer, onClose, onSave, pending, error }: {
  attempt: LiteracyAttempt;
  answer: LiteracyAnswer;
  onClose: () => void;
  onSave: (score: number, reason: string) => void;
  pending: boolean;
  error: string | null;
}) {
  const [score, setScore] = useState(String(answer.score ?? answer.ai_score ?? ""));
  const [reason, setReason] = useState("");
  const [tried, setTried] = useState(false);
  const errors = revisionErrors(score, reason, answer.max_score);
  const newTotal = errors.score ? null : totalAfterRevision(attempt, answer.id, Number(score));

  const effect = errors.score
    ? errors.score
    : `Essay changes from ${answer.score ?? "no grade"} to ${Number(score)}.` +
      (newTotal === null ? " The total is final once every essay has a grade." : ` Total becomes ${newTotal}%.`);

  const save = () => {
    setTried(true);
    if (errors.score || errors.reason) return;
    onSave(Number(score), reason.trim());
  };

  return (
    <>
      <DialogHeader>
        <DialogTitle className="text-[17px] text-foreground">Revise essay grade</DialogTitle>
      </DialogHeader>
      <div className="rounded-md border border-border bg-background px-2.5 py-2 text-sm font-semibold leading-snug">
        <RichText html={answer.prompt} />
      </div>
      <div className="max-h-[110px] overflow-y-auto rounded-md border border-border bg-background px-2.5 py-2 text-sm leading-normal whitespace-pre-wrap text-ink-body">
        {answer.essay_text || "No answer."}
      </div>
      <div className="flex flex-wrap items-end gap-4">
        <div className="flex flex-col gap-1">
          <span className="text-sm font-semibold">AI grade</span>
          <span className="flex h-[34px] items-center text-sm text-ink-subtle">
            {answer.ai_score === null ? "None" : `${answer.ai_score} out of ${answer.max_score}`}
          </span>
        </div>
        <div className="flex flex-col gap-1">
          <Label htmlFor="rv-score">New score</Label>
          <Input
            id="rv-score"
            type="number"
            inputMode="numeric"
            min={0}
            max={answer.max_score}
            step={1}
            className="w-[90px]"
            value={score}
            aria-invalid={tried && !!errors.score}
            onChange={(e) => setScore(e.target.value)}
          />
        </div>
        <span className={cn("flex-[1_1_200px] pb-2 text-xs", tried && errors.score ? "text-destructive" : "text-muted-foreground")}>
          {effect}
        </span>
      </div>
      <div className="flex flex-col gap-1">
        <Label htmlFor="rv-reason">Reason for the change</Label>
        <textarea
          id="rv-reason"
          rows={3}
          maxLength={REASON_MAX}
          className={TEXTAREA}
          placeholder="Explain what the AI missed or over-credited. Other staff can see this."
          value={reason}
          aria-invalid={tried && !!errors.reason}
          aria-describedby={tried && errors.reason ? "rv-reason-error" : undefined}
          onChange={(e) => setReason(e.target.value)}
        />
        {tried && errors.reason && (
          <span id="rv-reason-error" className="text-xs text-destructive">{errors.reason}</span>
        )}
      </div>
      {error && <Alert variant="error">{error}</Alert>}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="secondary" onClick={onClose} disabled={pending}>Cancel</Button>
        <Button onClick={save} disabled={pending}>{pending ? "Saving..." : "Save revised grade"}</Button>
      </div>
    </>
  );
}
