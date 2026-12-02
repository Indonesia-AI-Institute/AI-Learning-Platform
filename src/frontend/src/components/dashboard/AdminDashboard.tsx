"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter } from "next/navigation";

import { StatCard } from "@/components/dashboard/StatCard";
import { CreateUserDialog } from "@/components/admin/CreateUserDialog";
import { TemporaryPasswordDialog } from "@/components/admin/TemporaryPasswordDialog";
import { UserActionButtons, useUserActionFlow } from "@/components/admin/UserActions";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/empty-state";
import { adminService } from "@/services/admin.service";
import type { UserWithPassword } from "@/types/admin.types";

const PREVIEW = 5;

export function AdminDashboard({ fullName, userId }: { fullName: string; userId: string }) {
  const router = useRouter();
  const [creating, setCreating] = useState(false);
  const [created, setCreated] = useState<UserWithPassword | null>(null);
  const flow = useUserActionFlow();

  const { data: summary, isLoading: loadingSummary } = useQuery({
    queryKey: ["adminSummary"],
    queryFn: adminService.getSummary,
  });
  const { data: pending, isLoading: loadingPending } = useQuery({
    queryKey: ["adminUsers", { status: "pending" }],
    queryFn: () => adminService.listUsers({ status: "pending" }),
  });

  const stat = (n: number | undefined) => (loadingSummary || n === undefined ? "—" : n);

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-2xl font-semibold">Welcome back, {fullName}</h2>
        <p className="mt-1 text-muted-foreground">
          Approve registrations and keep an eye on the whole school.
        </p>
      </div>

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <StatCard title="Waiting for approval" value={stat(summary?.pending)} description="Registration requests" />
        <StatCard title="Teachers" value={stat(summary?.teachers)} description="Active accounts" />
        <StatCard title="Students" value={stat(summary?.students)} description="Active accounts" />
        <StatCard
          title="Classes"
          value={stat(summary?.classes)}
          description={summary ? `In ${summary.courses} courses` : "Across all courses"}
        />
      </div>

      <section className="space-y-3 rounded-lg border border-border bg-card p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="type-section-title">Registrations</h3>
          {pending && pending.length > 0 && (
            <Badge variant="accent">{pending.length} waiting for approval</Badge>
          )}
        </div>

        {flow.error && <Alert variant="error">{flow.error}</Alert>}

        {loadingPending ? (
          <EmptyState bordered={false}>Loading requests...</EmptyState>
        ) : !pending || pending.length === 0 ? (
          <EmptyState bordered={false}>No registrations are waiting for approval.</EmptyState>
        ) : (
          <ul className="divide-y divide-border rounded-md border border-border">
            {pending.slice(0, PREVIEW).map((u) => (
              <li key={u.id} className="flex flex-wrap items-center justify-between gap-2 px-3 py-2.5">
                <div className="flex min-w-0 flex-col gap-0.5">
                  <span className="font-semibold">{u.full_name}</span>
                  <span className="text-xs text-muted-foreground">
                    {u.role === "teacher" ? "Teacher" : "Student"} · ID {u.id_number ?? "—"} · {u.email}
                  </span>
                </div>
                <UserActionButtons user={u} currentUserId={userId} busy={flow.busyId === u.id} onAction={flow.run} />
              </li>
            ))}
          </ul>
        )}
        {pending && pending.length > PREVIEW && (
          <Link href="/admin/users?status=pending" className="inline-block font-semibold text-primary underline">
            Review all {pending.length} requests
          </Link>
        )}
      </section>

      <div className="space-y-3 rounded-lg border p-4">
        <p className="text-sm font-medium">Quick actions</p>
        <div className="flex flex-wrap gap-2">
          <Button size="sm" variant="secondary" onClick={() => setCreating(true)}>Add user</Button>
          <Button size="sm" variant="secondary" onClick={() => router.push("/admin/users")}>Manage users</Button>
          <Button size="sm" variant="secondary" onClick={() => router.push("/courses/create")}>Create course</Button>
          <Button size="sm" variant="secondary" onClick={() => router.push("/analytics")}>View analytics</Button>
        </div>
      </div>

      {flow.dialogs}
      <CreateUserDialog open={creating} onOpenChange={setCreating} onCreated={setCreated} />
      <TemporaryPasswordDialog result={created} reason="created" onClose={() => setCreated(null)} />
    </div>
  );
}
