"use client";

import { useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { ArrowLeft, ArrowRight } from "lucide-react";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { UserActionButtons, useUserActionFlow } from "@/components/admin/UserActions";
import { UserRoleChange } from "@/components/admin/UserRoleChange";
import { UserStatusBadge } from "@/components/admin/UserStatusBadge";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Card, CardContent, CardDescription, CardHeader, CardTitle,
} from "@/components/ui/card";
import { EmptyState } from "@/components/ui/empty-state";
import { useRequireAdmin } from "@/hooks/useRequireAdmin";
import { adminService } from "@/services/admin.service";
import type { AdminUserDetail } from "@/types/admin.types";
import type { UserRole, UserStatus } from "@/types/auth.types";

const ROLE_LABEL: Record<UserRole, string> = {
  student: "Student",
  teacher: "Teacher",
  admin: "Admin",
};

// The audit row records a status change, not the word for it: the verb has
// to come from the status the change left behind, so a suspended account
// does not read as having been approved.
const STATUS_VERB: Record<UserStatus, string> = {
  active: "Approved",
  suspended: "Suspended",
  rejected: "Rejected",
  pending: "Returned to pending",
};

function shortDate(iso: string): string {
  return new Date(iso).toLocaleDateString(undefined, {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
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

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1">
      <span className="type-label">{label}</span>
      <span className="text-foreground">{children}</span>
    </div>
  );
}

// `measured: false` is for a figure nothing has produced yet: it reads as a
// sentence, not as a number, so it cannot be mistaken for a result.
function Stat({ label, value, measured = true }: {
  label: string;
  value: React.ReactNode;
  measured?: boolean;
}) {
  return (
    <div className="flex flex-col gap-1">
      <dt className="type-label">{label}</dt>
      <dd className={measured ? "type-stat" : "text-sm font-medium text-muted-foreground"}>
        {value}
      </dd>
    </div>
  );
}

function LiteracyStat({ label, score }: { label: string; score: number | null }) {
  return (
    <Stat
      label={label}
      value={score ?? "Not measured yet"}
      measured={score !== null}
    />
  );
}

// Learning activity is chat activity, and only students chat. Teachers and
// admins would score a true zero on every figure here, which reads as a
// problem rather than as "not applicable", so they get the sentence instead
// of the numbers.
function LearningActivity({ user }: { user: AdminUserDetail }) {
  if (user.role !== "student") {
    return (
      <p className="text-muted-foreground">
        {ROLE_LABEL[user.role]}s do not use the student chat, so there is no learning
        activity to report for this account.
      </p>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <dl className="grid grid-cols-2 gap-4 sm:grid-cols-4">
        <Stat label="Chat sessions" value={user.total_sessions} />
        <Stat label="Prompts sent" value={user.total_prompts} />
        {/* Both scores are null for every account today: there is no literacy
            backend yet. Null is not zero — a 0 would read as a measured
            result — so the absence is spelled out instead. `??` keeps a real
            0 once something does measure one. */}
        <LiteracyStat label="AI literacy" score={user.ai_literacy_score} />
        <LiteracyStat label="General literacy" score={user.general_literacy_score} />
      </dl>
      <div>
        <Link
          href={`/analytics/student/${user.id}`}
          className="inline-flex items-center gap-1.5 font-semibold text-primary underline"
        >
          View full activity and transcripts
          <ArrowRight className="size-4" />
        </Link>
      </div>
    </div>
  );
}

// One account, everything an admin may do to it. The status actions and the
// temporary-password panel are the same flow the users table uses.
export function AdminUserDetailScreen({ userId }: { userId: string }) {
  const router = useRouter();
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
      <div className="max-w-3xl space-y-5">
        <Button
          variant="ghost"
          size="sm"
          className="-ml-2"
          onClick={() => router.push("/admin/users")}
        >
          <ArrowLeft />
          Back to users
        </Button>

        {isLoading || !allowed ? (
          <EmptyState>Loading this account...</EmptyState>
        ) : isError || !user ? (
          <Alert variant="error">This account could not be loaded. Please try again.</Alert>
        ) : (
          <>
            <div>
              <h2 className="type-page-title">{user.full_name}</h2>
              <p className="mt-1 text-muted-foreground">
                {ROLE_LABEL[user.role]} account{user.class_count > 0 && user.role === "teacher"
                  ? ` · ${user.class_count} ${user.class_count === 1 ? "class" : "classes"}`
                  : ""}
              </p>
            </div>

            {flow.error && <Alert variant="error">{flow.error}</Alert>}

            <Card>
              <CardHeader>
                <CardTitle>Account</CardTitle>
              </CardHeader>
              <CardContent className="grid grid-cols-2 gap-4 sm:grid-cols-3">
                <Field label="Email">{user.email}</Field>
                <Field label="School ID">
                  <span className="font-mono text-xs">{user.id_number ?? "—"}</span>
                </Field>
                <Field label="Role">{ROLE_LABEL[user.role]}</Field>
                <Field label="Status">
                  <UserStatusBadge status={user.status} />
                  {/* Omitted entirely when either half is missing — true for
                      every account that predates the audit columns. */}
                  {audit && (
                    <span className="mt-1 block text-xs text-muted-foreground">{audit}</span>
                  )}
                </Field>
                <Field label="Created">{shortDate(user.created_at)}</Field>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Role</CardTitle>
                <CardDescription>
                  What this account may do in the school. The change is refused while the
                  account still owns anything the new role cannot hold.
                </CardDescription>
              </CardHeader>
              <CardContent>
                <UserRoleChange user={user} />
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Password and access</CardTitle>
                <CardDescription>
                  A reset hands you a temporary password to give them, once. Suspending
                  ends every open session at once.
                </CardDescription>
              </CardHeader>
              <CardContent className="flex flex-col gap-3">
                <div className="flex">
                  <UserActionButtons
                    user={user}
                    currentUserId={me?.id}
                    busy={flow.busyId === user.id}
                    onAction={flow.run}
                  />
                </div>
                {user.must_change_password && (
                  <p className="text-xs text-muted-foreground">
                    They must set a new password the next time they sign in.
                  </p>
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Learning activity</CardTitle>
              </CardHeader>
              <CardContent>
                <LearningActivity user={user} />
              </CardContent>
            </Card>
          </>
        )}

        {flow.dialogs}
      </div>
    </DashboardLayout>
  );
}
