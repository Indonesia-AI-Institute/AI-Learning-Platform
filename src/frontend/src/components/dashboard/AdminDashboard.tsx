"use client";

import { useQuery } from "@tanstack/react-query";

import { DashboardPanel, DashboardRow } from "@/components/dashboard/DashboardPanel";
import { Alert } from "@/components/ui/alert";
import { ROLE_LABEL, whenLabel } from "@/lib/adminUsers";
import { adminService } from "@/services/admin.service";

function Card({ label, value, note }: { label: string; value: string; note: string }) {
  return (
    <div className="flex flex-col gap-1 rounded-lg border border-border bg-card px-4 py-3.5">
      <span className="type-label">{label}</span>
      <span className="type-stat tabular-nums">{value}</span>
      <span className="text-xs text-muted-foreground">{note}</span>
    </div>
  );
}

// The admin Dashboard exactly as the design draws it (D-034, overriding
// D-021's PRD cards): Users, Active classes, Literacy attempts and Average
// score, then Pending registrations and Recent literacy attempts. The API
// still sends the PRD's Activity, ICAP mix and Needs attention (D-032);
// this screen does not show them.
export function AdminDashboard() {
  const { data, isLoading, isError } = useQuery({
    queryKey: ["adminDashboard"],
    queryFn: adminService.getDashboard,
  });

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-1">
        <h2 className="type-page-title">Dashboard</h2>
        <p className="text-muted-foreground">Overview of people, classes and literacy test activity.</p>
      </div>

      {isError ? (
        <Alert variant="error">The dashboard could not be loaded. Please try again.</Alert>
      ) : isLoading || !data ? (
        <p className="text-sm text-muted-foreground">Loading...</p>
      ) : (
        <>
          <div className="grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-3">
            <Card
              label="Users"
              value={data.people.total.toLocaleString()}
              note={`${(data.people.admins + data.people.teachers + data.people.students).toLocaleString()} approved, ${data.people.pending.toLocaleString()} pending`}
            />
            <Card label="Active classes" value={data.classes.active.toLocaleString()} note="This term" />
            <Card label="Literacy attempts" value={data.literacy.attempts_7d.toLocaleString()} note="In the last 7 days" />
            <Card
              label="Average score"
              value={data.literacy.average_score === null ? "—" : data.literacy.average_score.toLocaleString()}
              note="Best score per student"
            />
          </div>

          <div className="grid grid-cols-[repeat(auto-fit,minmax(340px,1fr))] items-start gap-3 pb-3">
            <DashboardPanel
              id="pending-h"
              title="Pending registrations"
              link="Review all"
              href="/admin/users?status=pending"
              empty={data.pending_registrations.length === 0 ? "No registrations are waiting for approval." : null}
            >
              {data.pending_registrations.map((u) => (
                <DashboardRow
                  key={u.id}
                  title={u.full_name}
                  sub={`${ROLE_LABEL[u.role]} · ${u.id_number ? `ID ${u.id_number}` : "No ID"}`}
                  side={whenLabel(u.created_at)}
                  href={`/admin/users/${u.id}`}
                />
              ))}
            </DashboardPanel>
            <DashboardPanel
              id="attempts-h"
              title="Recent literacy attempts"
              link="Open literacy test"
              href="/literacy/results"
              empty={data.recent_attempts.length === 0 ? "No literacy attempts submitted yet." : null}
            >
              {data.recent_attempts.map((a) => (
                <DashboardRow
                  key={a.attempt_id}
                  title={a.student_name}
                  sub={a.class_names.length > 0 ? a.class_names.join(", ") : "No class"}
                  // The design draws the final score out of 100, as on the user detail (D-034).
                  side={a.percent !== null ? `${Math.round(a.percent)} / 100` : "Grading"}
                  href={`/literacy/results/${a.attempt_id}`}
                />
              ))}
            </DashboardPanel>
          </div>
        </>
      )}
    </div>
  );
}
