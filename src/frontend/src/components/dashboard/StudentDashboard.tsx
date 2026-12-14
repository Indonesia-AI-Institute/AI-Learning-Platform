"use client";

import { DashboardPanel as Panel, DashboardRow as Row } from "@/components/dashboard/DashboardPanel";
import { StatCard } from "@/components/dashboard/StatCard";
import { Alert } from "@/components/ui/alert";
import { useStudentDashboard } from "@/hooks/useLiteracy";
import { formatDue } from "@/lib/catalog";
import { plural, recentLabel } from "@/lib/literacy";
import { literacyTile } from "@/lib/literacyTest";

// Kept here for /analytics/me, which shows the learning time.
export function formatDuration(seconds: number): string {
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  return `${hours}h ${minutes % 60}m`;
}

// The student Dashboard (design Student-Dashboard, D-019 = A; not in the
// PRD): three tiles and two lists. The literacy tile shows the score only
// once it is final, "Grading" before that.
export function StudentDashboard({ fullName }: { fullName: string }) {
  const { data, isLoading, isError } = useStudentDashboard();
  const dash = (v: number | undefined) => (isLoading || v === undefined ? "—" : v);
  const tile = literacyTile(data?.literacy);
  const latest = data?.recent_chats[0];

  return (
    <div className="space-y-5">
      <div className="space-y-1">
        <h2 className="type-page-title">Dashboard</h2>
        <p className="text-muted-foreground">Welcome back, {fullName.split(" ")[0]}.</p>
      </div>

      {isError && <Alert variant="error">The dashboard could not be loaded. Please try again.</Alert>}

      <div className="grid grid-cols-3 gap-3 max-md:grid-cols-1">
        <StatCard title="Active classes" valueClassName="text-[28px]" value={dash(data?.active_classes)} description="Classes you have joined that are running" />
        <StatCard title="Ongoing tasks" valueClassName="text-[28px]" value={dash(data?.ongoing_tasks)} description="Tasks you are working on" />
        <StatCard title="Literacy test" valueClassName="text-[28px] text-primary" value={isLoading ? "—" : tile.value} description={tile.note || undefined} />
      </div>

      {data && (
        <div className="grid items-start gap-3 pb-3 [grid-template-columns:repeat(auto-fit,minmax(340px,1fr))]">
          <Panel id="upcoming-tasks" title="Upcoming tasks" link="My classes" href="/classes"
            empty={data.upcoming_tasks.length === 0 ? "No upcoming tasks." : null}>
            {data.upcoming_tasks.map((t) => (
              <Row key={t.id} href={`/classes/${t.class_id}`} title={t.title} sub={t.class_name} side={formatDue(t.due_date)} />
            ))}
          </Panel>
          <Panel id="recent-chats" title="Recent chats"
            link={latest ? "Continue latest chat" : "My classes"}
            href={latest ? `/chat/${latest.session_id}` : "/classes"}
            empty={data.recent_chats.length === 0 ? "No chats yet." : null}>
            {data.recent_chats.map((r) => (
              <Row key={r.session_id} href={`/chat/${r.session_id}`} title={r.task_title}
                sub={`${r.class_name} · ${plural(r.messages, "message")}`} side={recentLabel(r.at)} />
            ))}
          </Panel>
        </div>
      )}
    </div>
  );
}
