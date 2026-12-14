"use client";

import { useMemo, useState } from "react";

import { AIProvidersTab } from "@/components/admin/AIProvidersTab";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { EmptyState } from "@/components/ui/empty-state";
import { Switch } from "@/components/ui/switch";
import { useAdminSettings, useAIConnections, useSaveSettings } from "@/hooks/useAISettings";
import { useLeaveGuard } from "@/hooks/useLeaveGuard";
import { useRequireAdmin } from "@/hooks/useRequireAdmin";
import { draftErrors, draftFrom, isDirty, saveBody, type SettingsDraft } from "@/lib/aiSettings";
import { getErrorMessage } from "@/lib/errors";
import { cn } from "@/lib/utils";
import type { LiteracySettings } from "@/types/admin.types";

// PRD p.30: the tabs share one save bar. Web search and fetch comes with
// WP-5b (D-022).
const TABS = [
  { id: "general", name: "General" },
  { id: "ai", name: "AI providers" },
] as const;
type TabId = (typeof TABS)[number]["id"];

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
  const [tab, setTab] = useState<TabId>("general");
  // The unsaved draft of both tabs; null while it matches what is saved.
  const [draft, setDraft] = useState<SettingsDraft | null>(null);
  const [tried, setTried] = useState(false);
  const [justSaved, setJustSaved] = useState(false);

  const settings = useAdminSettings(allowed);
  const connections = useAIConnections(allowed);
  const save = useSaveSettings();

  const saved = useMemo(() => (settings.data ? draftFrom(settings.data) : null), [settings.data]);
  const current = draft ?? saved;
  const dirty = !!(draft && saved && isDirty(draft, saved));
  const errors = current ? draftErrors(current) : {};
  const leave = useLeaveGuard(dirty);

  const change = (next: SettingsDraft) => {
    setJustSaved(false);
    save.reset();
    setDraft(next);
  };
  const discard = () => {
    setDraft(null);
    setTried(false);
    save.reset();
  };
  const submit = () => {
    if (!draft || !saved) return;
    setTried(true);
    if (Object.keys(errors).length > 0) {
      setTab("ai");
      return;
    }
    save.mutate(saveBody(draft, saved), {
      onSuccess: () => {
        setDraft(null);
        setTried(false);
        setJustSaved(true);
      },
    });
  };

  const loading = !allowed || settings.isLoading || connections.isLoading;
  const failed = settings.isError || connections.isError;

  return (
    <DashboardLayout title="Settings">
      <div className="flex min-h-[calc(100vh-8rem)] flex-col gap-3">
        <header className="flex flex-col gap-1">
          <h2 className="type-page-title text-[26px]">Settings</h2>
          <p className="max-w-[820px] text-muted-foreground">
            Connect the AI services the platform uses, choose which model does each job, and decide what tutors can
            reach on the web.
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
              className={cn(
                "-mb-px border-b-[3px] px-0.5 py-2 text-sm font-semibold",
                tab === t.id ? "border-primary text-primary" : "border-transparent text-muted-foreground hover:text-foreground"
              )}
            >
              {t.name}
            </button>
          ))}
        </div>

        <div role="tabpanel" id={`panel-${tab}`} aria-labelledby={`tab-${tab}`} className="flex flex-1 flex-col gap-3 py-3">
          {loading ? (
            <EmptyState>Loading settings...</EmptyState>
          ) : failed || !settings.data || !current ? (
            <Alert variant="error">Settings could not be loaded. Please try again.</Alert>
          ) : tab === "general" ? (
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
                <Switch
                  id="require-literacy"
                  checked={current.requireLiteracyTest}
                  onCheckedChange={(on) => change({ ...current, requireLiteracyTest: on })}
                  disabled={save.isPending}
                />
              </div>
              <p className="text-xs font-medium text-ink-body">{gateNote(settings.data.general)}</p>
            </section>
          ) : (
            <AIProvidersTab
              draft={current}
              saved={settings.data}
              connections={connections.data ?? []}
              errors={tried ? errors : {}}
              onChange={change}
            />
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
            <Button variant="secondary" disabled={!dirty || save.isPending} onClick={discard}>
              Discard changes
            </Button>
            <Button disabled={!dirty || save.isPending} onClick={submit}>
              {save.isPending ? "Saving..." : "Save changes"}
            </Button>
          </div>
        </div>
      </div>

      <ConfirmDialog
        open={leave.pendingHref !== null}
        onOpenChange={(open) => !open && leave.stay()}
        title="Leave without saving?"
        description="Your changes to the settings will be lost."
        confirmLabel="Leave"
        cancelLabel="Stay"
        destructive
        onConfirm={leave.leave}
      />
    </DashboardLayout>
  );
}
