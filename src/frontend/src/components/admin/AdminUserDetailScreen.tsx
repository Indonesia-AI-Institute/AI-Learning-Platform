"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { EditUserDialog } from "@/components/admin/EditUserDialog";
import { UserActionButtons, useUserActionFlow } from "@/components/admin/UserActions";
import { RolePill } from "@/components/admin/UserStatusBadge";
import { ChatReviewDialog } from "@/components/classes/ChatReviewDialog";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/empty-state";
import { useRequireAdmin } from "@/hooks/useRequireAdmin";
import { useUserAdmin } from "@/hooks/useUserAdmin";
import { aiLiteracy, createdLine, detailStatus, ROLE_LABEL, whenLabel } from "@/lib/adminUsers";
import { getErrorMessage } from "@/lib/errors";
import { adminService } from "@/services/admin.service";
import type { AdminUserDetail, UserWithPassword } from "@/types/admin.types";
import type { UserRole } from "@/types/auth.types";

// The Admin-UserDetail design as drawn (D-036): it overrides D-021 point 7
// on this page. The API still refuses what it must (the last admin, a
// teacher who owns classes, the admin's own account), and the page shows
// that refusal as the API words it.

const ROLES: UserRole[] = ["student", "teacher", "admin"];

function Card({ id, title, aside, children, className }: {
  id: string;
  title: string;
  aside?: React.ReactNode;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <section aria-labelledby={id} className={`flex flex-col gap-3 rounded-[10px] border border-border bg-card p-[18px] ${className ?? ""}`}>
      <div className="flex flex-wrap items-baseline justify-between gap-1.5">
        <h2 id={id} className="font-display text-base font-semibold">{title}</h2>
        {aside}
      </div>
      {children}
    </section>
  );
}

function Row({ label, children }: { label: React.ReactNode; children: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-2 text-[13px]">
      {typeof label === "string" ? <span className="text-muted-foreground">{label}</span> : label}
      <div className="min-w-0 text-right [overflow-wrap:anywhere]">{children}</div>
    </div>
  );
}

// The design's Role select: it saves as soon as it changes (D-036). A
// refusal puts the select back and shows the API's words, which name the fix.
function RoleSelect({ user, onError }: { user: AdminUserDetail; onError: (msg: string | null) => void }) {
  const { changeRole } = useUserAdmin();
  const [role, setRole] = useState<UserRole>(user.role);
  const change = (next: UserRole) => {
    setRole(next);
    onError(null);
    changeRole.mutate(
      { userId: user.id, role: next },
      {
        onError: (err) => {
          setRole(user.role);
          onError(getErrorMessage(err, `${user.full_name}'s role could not be changed.`));
        },
      },
    );
  };
  return (
    <select
      id="role-select"
      value={role}
      disabled={changeRole.isPending}
      onChange={(e) => change(e.target.value as UserRole)}
      className="h-8 rounded-md border border-input bg-card px-2 text-[13px] text-foreground"
    >
      {ROLES.map((r) => (
        <option key={r} value={r}>{ROLE_LABEL[r]}</option>
      ))}
    </select>
  );
}

function Figure({ value, of, label, note }: { value: string | null; of?: string; label: string; note?: string | null }) {
  return (
    <div className="flex flex-col gap-0.5">
      <dd className="order-1 font-display text-[22px] leading-none font-bold tabular-nums">
        {value === null ? <span className="text-sm font-medium text-muted-foreground">{note ?? "—"}</span> : (
          <>
            {value}
            {of && <span className="text-[13px] font-medium text-muted-foreground"> / {of}</span>}
          </>
        )}
      </dd>
      <dt className="order-2 text-xs text-muted-foreground">{label}</dt>
    </div>
  );
}

// Learning activity is chat activity and the literacy test, and only
// students do either. Teachers and admins would score a true zero on every
// figure, so they get the sentence instead of the numbers.
function LearningActivity({ user, onOpen }: { user: AdminUserDetail; onOpen: (chatId: string) => void }) {
  if (user.role !== "student") {
    return (
      <p className="text-[13px] text-muted-foreground">
        {ROLE_LABEL[user.role]}s do not use the student chat or take the literacy test, so there is
        no learning activity to report for this account.
      </p>
    );
  }
  const ai = aiLiteracy(user.literacy);
  return (
    <>
      <dl className="flex flex-wrap gap-4">
        <Figure value={String(user.total_sessions)} label="Sessions" />
        <Figure value={String(user.total_prompts)} label="Prompts" />
        <Figure value={ai.value} of="100" label="AI literacy" note={ai.note} />
        {/* The bank has no categories yet, so there is no general score (D-036). */}
        <Figure value={null} label="General literacy" note="Not available yet" />
      </dl>
      {user.recent_chats.length === 0 ? (
        <p className="text-[13px] text-muted-foreground">No chats yet.</p>
      ) : (
        <ul aria-label="Recent chats" className="flex flex-col rounded-md border border-border">
          {user.recent_chats.map((c) => (
            <li
              key={c.session_id}
              className="flex flex-wrap items-center justify-between gap-1.5 border-b border-border px-3 py-2.5 last:border-b-0"
            >
              <div className="flex min-w-0 flex-col gap-0.5">
                <span className="text-[13px] font-semibold">{c.task_title}</span>
                <span className="text-xs text-muted-foreground">
                  {c.class_name} · {whenLabel(c.at)} · {c.messages} {c.messages === 1 ? "message" : "messages"}
                </span>
              </div>
              <button
                type="button"
                onClick={() => onOpen(c.session_id)}
                aria-label={`Open transcript: ${c.task_title}`}
                className="text-[13px] font-semibold text-primary underline"
              >
                Open transcript
              </button>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

// The design's Password and access card: Reset password shows the new
// password here, once; Suspend and Reactivate act at once (D-036).
function PasswordAndAccess({ user, self, onError }: { user: AdminUserDetail; self: boolean; onError: (msg: string | null) => void }) {
  const { resetPassword, changeStatus } = useUserAdmin();
  const [reset, setReset] = useState<UserWithPassword | null>(null);
  const [copied, setCopied] = useState(false);
  const busy = resetPassword.isPending || changeStatus.isPending;

  const doReset = () => {
    onError(null);
    setCopied(false);
    resetPassword.mutate(user.id, {
      onSuccess: setReset,
      onError: (err) => onError(getErrorMessage(err, `Could not reset ${user.full_name}'s password.`)),
    });
  };
  const toggle = () => {
    onError(null);
    const action = user.status === "suspended" ? "reactivate" : "suspend";
    changeStatus.mutate(
      { userId: user.id, action },
      { onError: (err) => onError(getErrorMessage(err, `Could not ${action} ${user.full_name}.`)) },
    );
  };
  const copy = async () => {
    if (!reset) return;
    await navigator.clipboard.writeText(reset.temporary_password);
    setCopied(true);
  };

  return (
    <>
      {reset ? (
        <div className="flex flex-col gap-2">
          <span className="text-[13px] text-muted-foreground">New temporary password. It is shown only once.</span>
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-md bg-[#24182A] px-3 py-2.5">
            <code data-testid="temporary-password" className="font-mono text-base tracking-[0.04em] text-[#FAF8FA]">
              {reset.temporary_password}
            </code>
            <button
              type="button"
              onClick={copy}
              className="h-[30px] rounded-md bg-[#FAF8FA] px-2.5 text-[13px] font-semibold text-foreground"
            >
              {copied ? "Copied" : "Copy"}
            </button>
          </div>
          <p className="rounded-md bg-accent px-2.5 py-2 text-xs leading-normal text-accent-foreground">
            {user.full_name} must set a new password the next time they sign in.
          </p>
        </div>
      ) : (
        <p className="text-[13px] leading-normal text-muted-foreground">
          Reset the password if the user forgot it. We generate a random one and the user must change it after signing in.
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button disabled={busy} onClick={doReset}>Reset password</Button>
        {!self && (
          <Button
            variant="secondary"
            disabled={busy}
            onClick={toggle}
            className="border-[#E8B9B3] text-[#8A2A1F] hover:bg-destructive-soft hover:text-[#8A2A1F]"
          >
            {user.status === "suspended" ? "Reactivate account" : "Suspend account"}
          </Button>
        )}
      </div>
    </>
  );
}

export function AdminUserDetailScreen({ userId }: { userId: string }) {
  const { user: me, allowed } = useRequireAdmin();
  // Pending and rejected accounts are not in the design: they keep the
  // Approve and Reject flow of the users table.
  const flow = useUserActionFlow();
  const [error, setError] = useState<string | null>(null);
  const [transcript, setTranscript] = useState<string | null>(null);
  const [editing, setEditing] = useState(false);

  const { data: user, isLoading, isError } = useQuery({
    queryKey: ["adminUser", userId],
    queryFn: () => adminService.getUser(userId),
    enabled: allowed,
  });

  const status = user ? detailStatus(user) : null;
  const decided = user?.status === "active" || user?.status === "suspended";

  return (
    <DashboardLayout title={user?.full_name ?? "User"}>
      <div className="flex flex-col gap-4">
        <Link
          href="/admin/users"
          className="inline-flex items-center gap-1.5 self-start text-sm font-semibold text-ink-subtle hover:text-foreground"
        >
          <ArrowLeft className="size-4" />
          All users
        </Link>

        {isLoading || !allowed ? (
          <EmptyState>Loading this account...</EmptyState>
        ) : isError || !user || !status ? (
          <Alert variant="error">This account could not be loaded. Please try again.</Alert>
        ) : (
          <>
            <header className="flex items-center gap-3">
              <div
                aria-hidden="true"
                className="flex size-11 shrink-0 items-center justify-center rounded-full bg-accent font-display text-[17px] font-bold text-accent-foreground"
              >
                {user.full_name.charAt(0).toUpperCase()}
              </div>
              <div className="flex min-w-0 flex-col gap-1.5">
                <h2 className="font-display text-[22px] leading-[1.1] font-bold tracking-[-0.02em] text-primary [overflow-wrap:anywhere]">
                  {user.full_name}
                </h2>
                <div className="flex flex-wrap items-center gap-1.5">
                  <RolePill role={user.role} />
                  <Badge variant={status.variant}>{status.label}</Badge>
                </div>
              </div>
            </header>

            {(error || flow.error) && <Alert variant="error">{error ?? flow.error}</Alert>}

            <div className="flex flex-wrap items-start gap-4">
              <div className="flex min-w-0 flex-[1_1_380px] flex-col gap-4">
                <Card
                  id="acct-h"
                  title="Account"
                  aside={<Button variant="secondary" size="sm" onClick={() => setEditing(true)}>Edit</Button>}
                >
                  <Row label="Email">{user.email}</Row>
                  <Row label="ID">
                    {user.id_number ? (
                      <span className="font-mono text-[13px]">{user.id_number}</span>
                    ) : (
                      <span className="text-muted-foreground">No ID</span>
                    )}
                  </Row>
                  <Row label={<label htmlFor="role-select" className="text-muted-foreground">Role</label>}>
                    <RoleSelect key={user.role} user={user} onError={setError} />
                  </Row>
                  <Row label="Created">{createdLine(user)}</Row>
                </Card>

                <Card id="sec-h" title="Password and access">
                  {decided ? (
                    <PasswordAndAccess user={user} self={me?.id === user.id} onError={setError} />
                  ) : (
                    <div className="flex">
                      <UserActionButtons user={user} currentUserId={me?.id} busy={flow.busyId === user.id} onAction={flow.run} />
                    </div>
                  )}
                </Card>
              </div>

              <Card
                id="act-h"
                title="Learning activity"
                aside={<span className="text-xs text-muted-foreground">Admins can see everything</span>}
                className="min-w-0 flex-[1.3_1_420px] gap-3.5"
              >
                <LearningActivity user={user} onOpen={setTranscript} />
              </Card>
            </div>
          </>
        )}

        {flow.dialogs}
        {user && <EditUserDialog user={user} open={editing} onOpenChange={setEditing} />}
        <ChatReviewDialog chatId={transcript} onOpenChange={(open) => !open && setTranscript(null)} />
      </div>
    </DashboardLayout>
  );
}
