"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";

import { StatCard } from "@/components/dashboard/StatCard";
import { Alert } from "@/components/ui/alert";
import { literacyService } from "@/services/literacy.service";
import { classesNote, plural, recentLabel } from "@/lib/literacy";

// The teacher dashboard (Teacher-Dashboard design, D-013 = A): four tiles,
// the teacher's newest classes and the latest student chats. The literacy
// tile is the average of final scores, one per student (one attempt each,
// A-9), not a "best score".

function Panel({ id, title, link, href, empty, children }: {
  id: string;
  title: string;
  link: string;
  href: string;
  empty: string | null;
  children: React.ReactNode;
}) {
  return (
    <section aria-labelledby={id} className="flex min-w-0 flex-col overflow-hidden rounded-lg border border-border bg-card">
      <div className="flex items-center justify-between gap-2 border-b border-border px-4 py-3">
        <h2 id={id} className="font-display text-[15px] font-semibold">{title}</h2>
        <Link href={href} className="text-sm font-semibold text-primary hover:underline">{link}</Link>
      </div>
      {empty ? <p className="px-4 py-6 text-center text-sm text-muted-foreground">{empty}</p> : <ul>{children}</ul>}
    </section>
  );
}

function Row({ title, sub, side, href }: { title: string; sub: string; side: string; href?: string }) {
  const body = (
    <>
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="font-semibold [overflow-wrap:anywhere]">{title}</span>
        <span className="text-xs text-muted-foreground [overflow-wrap:anywhere]">{sub}</span>
      </span>
      <span className="shrink-0 text-xs text-ink-body tabular-nums">{side}</span>
    </>
  );
  const cls = "flex items-center gap-3 border-b border-border px-4 py-[11px] text-sm last:border-b-0";
  return (
    <li>
      {href ? <Link href={href} className={`${cls} hover:bg-muted/50`}>{body}</Link> : <div className={cls}>{body}</div>}
    </li>
  );
}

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
