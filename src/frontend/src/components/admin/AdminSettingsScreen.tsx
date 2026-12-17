"use client";

import { useMemo, useState } from "react";

import { AIProvidersTab } from "@/components/admin/AIProvidersTab";
import { WebToolsTab } from "@/components/admin/WebToolsTab";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { EmptyState } from "@/components/ui/empty-state";
import { useAdminSettings, useAIConnections, useSaveSettings } from "@/hooks/useAISettings";
import { useLeaveGuard } from "@/hooks/useLeaveGuard";
import { useRequireAdmin } from "@/hooks/useRequireAdmin";
import { draftErrors, draftFrom, errorTab, isDirty, saveBody, type SettingsDraft } from "@/lib/aiSettings";
import { getErrorMessage } from "@/lib/errors";
import { cn } from "@/lib/utils";

// PRD p.30: the tabs share one save bar. Two tabs as the design (D-035):
// the literacy switch (P-0) is on the admin Literacy test page.
const TABS = [
  { id: "ai", name: "AI providers" },
  { id: "web", name: "Web search and fetch" },
] as const;
type TabId = (typeof TABS)[number]["id"];

export function AdminSettingsScreen() {
  const { allowed } = useRequireAdmin();
  const [tab, setTab] = useState<TabId>("ai");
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
    const wrong = errorTab(errors);
    if (wrong) {
      // Stay on this tab when it has an error; otherwise show the one that does.
      const here = Object.keys(errors).some((k) => (tab === "web") === k.startsWith("web."));
      if (!here) setTab(wrong);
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
          ) : tab === "web" ? (
            <WebToolsTab draft={current} errors={tried ? errors : {}} onChange={change} />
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
