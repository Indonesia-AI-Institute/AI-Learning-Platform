"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { ArrowLeft, ArrowRight } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { UserActionButtons, useUserActionFlow } from "@/components/admin/UserActions";
import { UserRoleChange } from "@/components/admin/UserRoleChange";
import { MustChangeTag, RolePill, UserStatusBadge } from "@/components/admin/UserStatusBadge";
import { Alert } from "@/components/ui/alert";
import { EmptyState } from "@/components/ui/empty-state";
import { useRequireAdmin } from "@/hooks/useRequireAdmin";
import { literacyResult, ROLE_LABEL, whenLabel } from "@/lib/adminUsers";
import { adminService } from "@/services/admin.service";
import type { AdminUserDetail } from "@/types/admin.types";
import type { UserStatus } from "@/types/auth.types";

// The audit row records a status change, not the word for it: the verb has
// to come from the status the change left behind, so a deactivated account
// does not read as having been approved.
const STATUS_VERB: Record<UserStatus, string> = {
  active: "Approved",
  suspended: "Deactivated",
  rejected: "Rejected",
  pending: "Returned to pending",
};

function shortDate(iso: string): string {
  return new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
}

/**
 * "Approved by Ratna Dewi, 3 Sep 2026" — or null, which is normal: every
 * account created before the audit columns existed has no record of who
 * last changed it, and a half-line ("changed by —") would only look broken.
 */
function statusAudit(user: AdminUserDetail): string | null {
  if (!user.status_changed_by_name || !user.status_changed_at) return null;
  return `${STATUS_VERB[user.status]} by ${user.status_changed_by_name}, ${shortDate(user.status_changed_at)}`;
}

function Section({ id, title, aside, children }: {
  id: string;
  title: string;
  aside?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3.5 rounded-lg border border-border bg-card p-4">
      <div className="flex flex-wrap items-baseline justify-between gap-1.5">
        <h2 id={id} className="font-display text-[15px] font-semibold">{title}</h2>
        {aside}
      </div>
      {children}
    </section>
  );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1">
      <span className="type-label">{label}</span>
      <div className="min-w-0 text-foreground [overflow-wrap:anywhere]">{children}</div>
    </div>
  );
}

function Stat({ label, value, note }: { label: string; value: React.ReactNode; note?: string }) {
  return (
    <div className="flex min-w-[110px] flex-1 flex-col gap-0.5 rounded-md bg-muted px-3 py-2.5">
      <dt className="order-2 text-xs text-muted-foreground">{label}</dt>
      <dd className="order-1 font-display text-[22px] font-bold tracking-[-0.02em] tabular-nums">{value}</dd>
      {note && <dd className="order-3 text-xs font-semibold text-ink-body">{note}</dd>}
    </div>
  );
}

// Learning activity is chat activity and the literacy test, and only
// students do either. Teachers and admins would score a true zero on every
// figure, which reads as a problem rather than as "not applicable", so they
// get the sentence instead of the numbers.
function LearningActivity({ user }: { user: AdminUserDetail }) {
  if (user.role !== "student") {
    return (
      <p className="text-muted-foreground">
        {ROLE_LABEL[user.role]}s do not use the student chat or take the literacy test, so there is
        no learning activity to report for this account.
      </p>
    );
  }
  const literacy = literacyResult(user.literacy);
  return (
    <div className="flex flex-col gap-4">
      <dl className="flex flex-wrap gap-2.5">
        <Stat label="Sessions" value={user.total_sessions} />
        <Stat label="Prompts" value={user.total_prompts} />
        {/* PRD A-4 and D-021: one literacy result, with a score only once
            every essay is graded. */}
        <Stat label="Literacy test" value={literacy.value} note={literacy.note} />
      </dl>
      {user.recent_chats.length === 0 ? (
        <p className="text-sm text-muted-foreground">No chats yet.</p>
      ) : (
        // D-021 point 7: listed without "Open transcript" until the chat
        // review of WP-6 exists.
        <ul aria-label="Recent chats" className="flex flex-col rounded-md border border-border">
          {user.recent_chats.map((c) => (
            <li key={c.session_id} className="flex flex-col gap-0.5 border-b border-border px-3 py-2.5 last:border-b-0">
              <span className="font-semibold">{c.task_title}</span>
              <span className="text-xs text-muted-foreground">
                {c.class_name} · {whenLabel(c.at)} · {c.messages} {c.messages === 1 ? "message" : "messages"}
              </span>
            </li>
          ))}
        </ul>
      )}
      <Link
        href={`/analytics/student/${user.id}`}
        className="inline-flex items-center gap-1.5 self-start text-sm font-semibold text-primary underline"
      >
        View full activity
        <ArrowRight className="size-4" />
      </Link>
    </div>
  );
}

// One account, everything an admin may do to it. The status actions and the
// temporary-password dialog are the same flow the users table uses.
export function AdminUserDetailScreen({ userId }: { userId: string }) {
  const { user: me, allowed } = useRequireAdmin();
  const flow = useUserActionFlow();

  const { data: user, isLoading, isError } = useQuery({
    queryKey: ["adminUser", userId],
    queryFn: () => adminService.getUser(userId),
    enabled: allowed,
  });

  const audit = user ? statusAudit(user) : null;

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
        ) : isError || !user ? (
          <Alert variant="error">This account could not be loaded. Please try again.</Alert>
        ) : (
          <>
            <header className="flex items-center gap-3">
              <div
                aria-hidden="true"
                className="flex size-12 shrink-0 items-center justify-center rounded-full bg-accent font-display text-lg font-bold text-accent-foreground"
              >
                {user.full_name.charAt(0).toUpperCase()}
              </div>
              <div className="flex min-w-0 flex-col gap-1">
                <h2 className="type-page-title [overflow-wrap:anywhere]">{user.full_name}</h2>
                <div className="flex flex-wrap items-center gap-1.5">
                  <RolePill role={user.role} />
                  <UserStatusBadge status={user.status} />
                  {user.must_change_password && user.status === "active" && <MustChangeTag />}
                </div>
              </div>
            </header>

            {flow.error && <Alert variant="error">{flow.error}</Alert>}

            <div className="flex flex-wrap items-start gap-4">
              <div className="flex min-w-0 flex-[1_1_320px] flex-col gap-4">
                <Section id="acct-h" title="Account">
                  <Row label="Email">{user.email}</Row>
                  <Row label="ID">
                    {user.id_number ? (
                      <span className="font-mono text-xs">{user.id_number}</span>
                    ) : (
                      <span className="text-muted-foreground">No ID</span>
                    )}
                  </Row>
                  <Row label="Role">
                    <UserRoleChange user={user} options={user.role_options} />
                  </Row>
                  <Row label="Created">
                    {shortDate(user.created_at)}
                    {/* Omitted entirely when either half is missing — true for
                        every account that predates the audit columns. */}
                    {audit && <span className="block text-xs text-muted-foreground">{audit}</span>}
                  </Row>
                </Section>

                <Section id="sec-h" title="Password and access">
                  <p className="text-sm text-muted-foreground">
                    Reset the password if the user forgot it. We generate a random one, shown once,
                    and the user must change it after signing in. Deactivating signs them out at
                    once and keeps their data.
                  </p>
                  {user.must_change_password && user.status === "active" && (
                    <p className="text-xs text-muted-foreground">
                      They must set a new password the next time they sign in.
                    </p>
                  )}
                  <div className="flex">
                    <UserActionButtons
                      user={user}
                      currentUserId={me?.id}
                      busy={flow.busyId === user.id}
                      onAction={flow.run}
                    />
                  </div>
                </Section>
              </div>

              <div className="flex min-w-0 flex-[1.4_1_380px] flex-col">
                <Section
                  id="act-h"
                  title="Learning activity"
                  aside={<span className="text-xs text-muted-foreground">Admins can see everything</span>}
                >
                  <LearningActivity user={user} />
                </Section>
              </div>
            </div>
          </>
        )}

        {flow.dialogs}
      </div>
    </DashboardLayout>
  );
}
