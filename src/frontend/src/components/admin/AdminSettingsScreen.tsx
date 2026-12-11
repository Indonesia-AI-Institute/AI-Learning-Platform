"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/empty-state";
import { Switch } from "@/components/ui/switch";
import { useRequireAdmin } from "@/hooks/useRequireAdmin";
import { getErrorMessage } from "@/lib/errors";
import { adminService } from "@/services/admin.service";
import type { LiteracySettings } from "@/types/admin.types";

// PRD p.30 has three tabs. D-022 Q-1 = A: this page is the shell (tab bar,
// save bar) with General only; WP-5a adds AI providers, 5b Web search and
// fetch.
const TABS = [{ id: "general", name: "General" }] as const;

/** What the gate does right now, in the admin's words (D-019). */
export function gateNote(s: LiteracySettings): string {
  if (s.gate_active) return "On now: students who have not submitted the test can only open the test.";
  if (s.reason === "no_questions") {
    return "Not holding anyone yet: the question bank has no questions, so students are let through.";
  }
  return "Off: students can use the app without taking the test.";
}

export function AdminSettingsScreen() {
  const { allowed } = useRequireAdmin();
  const queryClient = useQueryClient();
  const [tab, setTab] = useState<(typeof TABS)[number]["id"]>("general");
  // The switch's unsaved value; null while it matches what is saved.
  const [draft, setDraft] = useState<boolean | null>(null);
  const [justSaved, setJustSaved] = useState(false);

  const { data, isLoading, isError } = useQuery({
    queryKey: ["literacySettings"],
    queryFn: adminService.getLiteracySettings,
    enabled: allowed,
  });

  const save = useMutation({
    mutationFn: (on: boolean) => adminService.setLiteracySettings(on),
    onSuccess: (saved) => {
      queryClient.setQueryData(["literacySettings"], saved);
      setDraft(null);
      setJustSaved(true);
    },
  });

  const saved = data?.require_literacy_test ?? false;
  const value = draft ?? saved;
  const dirty = data !== undefined && value !== saved;

  const change = (on: boolean) => {
    setJustSaved(false);
    save.reset();
    setDraft(on === saved ? null : on);
  };

  return (
    <DashboardLayout title="Settings">
      <div className="flex min-h-[calc(100vh-8rem)] flex-col gap-3">
        <header className="flex flex-col gap-1">
          <h2 className="type-page-title text-[26px]">Settings</h2>
          <p className="max-w-[820px] text-muted-foreground">
            Decide how the school uses the platform. AI providers and web search come next.
          </p>
        </header>

        <div role="tablist" aria-label="Settings sections" className="flex gap-4 border-b border-border">
          {TABS.map((t) => (
            <button
              key={t.id}
              type="button"
              role="tab"
              id={`tab-${t.id}`}
              aria-selected={tab === t.id}
              aria-controls={`panel-${t.id}`}
              onClick={() => setTab(t.id)}
              className="-mb-px border-b-[3px] border-primary px-0.5 py-2 text-sm font-semibold text-accent-foreground"
            >
              {t.name}
            </button>
          ))}
        </div>

        <div role="tabpanel" id="panel-general" aria-labelledby="tab-general" className="flex flex-1 flex-col gap-3 py-3">
          {isLoading || !allowed ? (
            <EmptyState>Loading settings...</EmptyState>
          ) : isError || !data ? (
            <Alert variant="error">Settings could not be loaded. Please try again.</Alert>
          ) : (
            <section aria-labelledby="literacy-h" className="flex flex-col gap-3.5 rounded-lg border border-border bg-card p-4">
              <div className="flex flex-col gap-0.5">
                <h2 id="literacy-h" className="font-display text-[15px] font-semibold">Literacy test</h2>
                <span className="max-w-[640px] text-xs leading-normal text-muted-foreground">
                  Measure each student&apos;s baseline once, before they use the tutor.
                </span>
              </div>
              <div className="flex items-start justify-between gap-3">
                <div className="flex flex-col gap-0.5">
                  <label htmlFor="require-literacy" className="text-sm font-semibold">
                    Require the literacy test
                  </label>
                  <span className="text-xs text-muted-foreground">
                    When on, students who have not submitted the literacy test are limited to the
                    test page.
                  </span>
                </div>
                <Switch id="require-literacy" checked={value} onCheckedChange={change} disabled={save.isPending} />
              </div>
              <p className="text-xs font-medium text-ink-body">{gateNote(data)}</p>
            </section>
          )}
        </div>

        {save.error && (
          <Alert variant="error">{getErrorMessage(save.error, "The settings could not be saved.")}</Alert>
        )}

        <div className="sticky bottom-0 flex flex-wrap items-center justify-between gap-2 border-t border-border bg-background pt-2.5 pb-3.5">
          <span
            role="status"
            className={
              dirty ? "text-xs font-semibold text-warning" : justSaved ? "text-xs font-semibold text-success" : "text-xs font-semibold text-muted-foreground"
            }
          >
            {dirty ? "You have unsaved changes." : justSaved ? "All changes saved." : "No unsaved changes."}
          </span>
          <div className="flex gap-2">
            <Button variant="secondary" disabled={!dirty || save.isPending} onClick={() => change(saved)}>
              Discard changes
            </Button>
            <Button disabled={!dirty || save.isPending} onClick={() => save.mutate(value)}>
              {save.isPending ? "Saving..." : "Save changes"}
            </Button>
          </div>
        </div>
      </div>
    </DashboardLayout>
  );
}
