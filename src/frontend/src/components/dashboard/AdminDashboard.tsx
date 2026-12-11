"use client";

import { useQuery } from "@tanstack/react-query";

import { DashboardPanel, DashboardRow } from "@/components/dashboard/DashboardPanel";
import { Alert } from "@/components/ui/alert";
import { figure, ROLE_LABEL, whenLabel } from "@/lib/adminUsers";
import { adminService } from "@/services/admin.service";
import type { AdminDashboardData } from "@/types/admin.types";

const NOT_YET = "Not available yet";

function Card({ label, value, note, children }: {
  label: string;
  value: string | number | null;
  note?: string;
  children?: React.ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1 rounded-lg border border-border bg-card px-4 py-3.5">
      <span className="type-label">{label}</span>
      {value === null ? (
        // D-021: a figure with no data behind it yet reads as a sentence,
        // never as 0.
        <span className="py-1.5 text-sm font-semibold text-muted-foreground">{NOT_YET}</span>
      ) : (
        <span className="type-stat tabular-nums">{value}</span>
      )}
      {note && <span className="text-xs text-muted-foreground">{note}</span>}
      {children}
    </div>
  );
}

function plural(n: number, one: string, many: string) {
  return `${n.toLocaleString()} ${n === 1 ? one : many}`;
}

function peopleNote(p: AdminDashboardData["people"]) {
  return `${plural(p.teachers, "teacher", "teachers")}, ${plural(p.students, "student", "students")}, ${plural(p.admins, "admin", "admins")} · ${p.pending.toLocaleString()} pending`;
}

function attentionItems(d: AdminDashboardData) {
  const n = d.needs_attention;
  return [
    { label: "Registrations waiting for approval", value: n.pending_registrations },
    { label: "Literacy attempts waiting for grading", value: n.attempts_waiting_grading },
    { label: "Unreachable provider connections", value: n.unreachable_providers },
    { label: "Failing classification jobs", value: n.failing_classification_jobs },
  ];
}

// PRD A-1 and DASH, in the design's look (D-021): People, Classes,
// Activity, ICAP mix and Needs attention, then the design's two panels.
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
              label="People"
              value={data.people.admins + data.people.teachers + data.people.students}
              note={peopleNote(data.people)}
            />
            <Card
              label="Classes"
              value={data.classes.active}
              note={`Active · ${data.classes.upcoming.toLocaleString()} upcoming, ${data.classes.ended.toLocaleString()} ended`}
            />
            <Card
              label="Chats, 7 days"
              value={data.activity.chats_started_7d}
              note={`Started · completed: ${figure(data.activity.chats_completed_7d)}`}
            />
            <Card label="ICAP mix, 30 days" value={null} note="Comes with prompt analysis" />
          </div>

          <section aria-labelledby="attention-h" className="rounded-lg border border-border bg-card">
            <h2 id="attention-h" className="border-b border-border px-4 py-3 font-display text-[15px] font-semibold">
              Needs attention
            </h2>
            <ul className="grid grid-cols-[repeat(auto-fit,minmax(220px,1fr))]">
              {attentionItems(data).map((item) => (
                <li key={item.label} className="flex flex-col gap-0.5 px-4 py-3">
                  <span
                    className={
                      item.value === null
                        ? "text-sm font-semibold text-muted-foreground"
                        : item.value > 0
                          ? "font-display text-xl font-bold text-warning tabular-nums"
                          : "font-display text-xl font-bold tabular-nums"
                    }
                  >
                    {figure(item.value)}
                  </span>
                  <span className="text-xs text-muted-foreground">{item.label}</span>
                </li>
              ))}
            </ul>
          </section>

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
                  side={a.score !== null ? `${a.score} / ${a.max_score}` : "Grading"}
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
