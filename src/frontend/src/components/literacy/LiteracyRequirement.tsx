"use client";

import { useId } from "react";

import { Alert } from "@/components/ui/alert";
import { Switch } from "@/components/ui/switch";
import { useLiteracyRequirement } from "@/hooks/useAISettings";
import { getErrorMessage } from "@/lib/errors";
import type { LiteracySettings } from "@/types/admin.types";

/** What the gate does right now, in the admin's words (D-019). */
export function gateNote(s: LiteracySettings): string {
  if (s.gate_active) return "On now: students who have not submitted the test can only open the test.";
  if (s.reason === "no_questions") {
    return "Not holding anyone yet: the question bank has no questions, so students are let through.";
  }
  return "Off: students can use the app without taking the test.";
}

/** PRD P-0 on the admin Literacy test page (D-035): saved as it is switched. */
export function LiteracyRequirement() {
  const id = useId();
  const { query, save } = useLiteracyRequirement(true);
  const s = query.data;
  return (
    <section aria-label="Literacy test requirement" className="flex flex-col gap-2 rounded-lg border border-border bg-card p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <label htmlFor={id} className="text-sm font-semibold">Require the literacy test</label>
          <span className="text-xs text-muted-foreground">
            When on, students who have not submitted the literacy test are limited to the test page.
          </span>
        </div>
        <Switch
          id={id}
          checked={save.isPending ? !!save.variables : !!s?.require_literacy_test}
          disabled={!s || save.isPending}
          onCheckedChange={(on) => save.mutate(on)}
        />
      </div>
      {s && <p className="text-xs font-medium text-ink-body">{gateNote(s)}</p>}
      {query.isError && <Alert variant="error">The literacy test setting could not be loaded. Please try again.</Alert>}
      {save.error && <Alert variant="error">{getErrorMessage(save.error, "The setting could not be saved.")}</Alert>}
    </section>
  );
}
