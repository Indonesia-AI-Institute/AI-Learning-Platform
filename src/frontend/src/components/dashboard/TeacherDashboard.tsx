"use client";

import { useQuery } from "@tanstack/react-query";

import { DashboardPanel as Panel, DashboardRow as Row } from "@/components/dashboard/DashboardPanel";
import { StatCard } from "@/components/dashboard/StatCard";
import { Alert } from "@/components/ui/alert";
import { literacyService } from "@/services/literacy.service";
import { classesNote, plural, recentLabel } from "@/lib/literacy";

// The teacher dashboard (Teacher-Dashboard design, D-013 = A): four tiles,
// the teacher's newest classes and the latest student chats. The literacy
// tile is the average of final scores, one per student (one attempt each,
// A-9), not a "best score".

const STATE_LABEL = { active: "Active", upcoming: "Upcoming", ended: "Ended" } as const;

export function TeacherDashboard() {
  const { data, isLoading, isError } = useQuery({
    queryKey: ["teacherDashboard"],
    queryFn: literacyService.teacherDashboard,
  });

  const dash = (v: string | number | undefined) => (isLoading || v === undefined ? "—" : v);

  return (
    <div className="space-y-5">
      <div className="space-y-1">
        <h2 className="type-page-title">Dashboard</h2>
        <p className="text-muted-foreground">Your classes and what your students did lately.</p>
      </div>

      {isError && <Alert variant="error">The dashboard could not be loaded. Please try again.</Alert>}

      <div className="grid gap-3 [grid-template-columns:repeat(auto-fit,minmax(200px,1fr))]">
        <StatCard
          title="My classes"
          value={dash(data?.classes)}
          description={data ? classesNote(data.classes, data.classes_by_state) : undefined}
        />
        <StatCard title="Students" value={dash(data?.students)} description="Across your classes" />
        <StatCard title="Chats today" value={dash(data?.chats_today)} description="Tutor sessions started" />
        <StatCard
          title="Literacy average"
          value={data ? (data.literacy_average === null ? "—" : data.literacy_average) : dash(undefined)}
          description={data && data.literacy_count > 0 ? `${plural(data.literacy_count, "submitted test")}` : "Submitted tests"}
        />
      </div>

      {data && (
        <div className="grid items-start gap-3 pb-3 [grid-template-columns:repeat(auto-fit,minmax(340px,1fr))]">
          <Panel id="my-classes" title="My classes" link="View all" href="/classes"
            empty={data.my_classes.length === 0 ? "No classes yet." : null}>
            {data.my_classes.map((c) => (
              <Row
                key={c.id}
                href={`/classes/${c.id}`}
                title={c.name}
                sub={`${c.description?.trim() || STATE_LABEL[c.state]} · ${plural(c.tasks, "task")}`}
                side={plural(c.students, "student")}
              />
            ))}
          </Panel>
          <Panel id="recent-chats" title="Recent student chats" link="Open classes" href="/classes"
            empty={data.recent_chats.length === 0 ? "No student chats yet." : null}>
            {data.recent_chats.map((r) => (
              <Row key={r.session_id} title={r.student_name} sub={r.task_title} side={recentLabel(r.at)} />
            ))}
          </Panel>
        </div>
      )}
    </div>
  );
}
