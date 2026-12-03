import { ShowcaseIntro } from "@/components/auth/AuthShell";
import type { UserRole } from "@/types/auth.types";

// The showcase panel beside the sign-in form: what each role gets, with a
// sample of their screen. The sample cards are illustrations with made-up
// data, so they are hidden from assistive technology.
export function RoleShowcase({ role }: { role: UserRole }) {
  return (
    <div className="flex w-full flex-col gap-5">
      {role === "teacher" && <TeacherShowcase />}
      {role === "student" && <StudentShowcase />}
      {role === "admin" && <AdminShowcase />}
    </div>
  );
}

function SampleCard({ children }: { children: React.ReactNode }) {
  return (
    <div
      aria-hidden="true"
      className="flex flex-col gap-4 rounded-xl bg-background p-[18px] text-foreground"
    >
      {children}
    </div>
  );
}

function Bar({ value, className = "bg-primary" }: { value: number; className?: string }) {
  return (
    <div className="h-2 rounded-xs bg-border">
      <div className={`h-2 rounded-xs ${className}`} style={{ width: `${value}%` }} />
    </div>
  );
}

const ICAP = [
  { label: "I = Interactive", value: 34, color: "bg-primary" },
  { label: "C = Constructive", value: 52, color: "bg-[#8FAA5C]" },
  { label: "A = Active", value: 66, color: "bg-[#E3BC52]" },
  { label: "P = Passive", value: 21, color: "bg-[#CFC8CF]" },
];

function TeacherShowcase() {
  return (
    <>
      <ShowcaseIntro kicker="For teachers" title="See how your students think with AI.">
        Read every tutoring chat, see each student&apos;s ICAP score, and follow literacy test
        results and essay grades for your own classes.
      </ShowcaseIntro>
      <SampleCard>
        <div className="flex flex-wrap items-baseline justify-between gap-1.5">
          <span className="font-display text-base font-semibold">Physics 11-A</span>
          <span className="text-xs text-muted-foreground">32 students · 8 courses linked</span>
        </div>
        <div className="flex flex-wrap gap-4">
          <SampleStat label="Avg literacy score" value="71%" bar={71} note="28 of 32 students took the test" />
          <SampleStat label="Chats this week" value="214" bar={62} barClass="bg-[#794B77]" note="Across 14 tasks" />
        </div>
        <div className="flex flex-col gap-2">
          <span className="font-semibold">Class ICAP score</span>
          {ICAP.map((row) => (
            <div key={row.label} className="grid grid-cols-[112px_minmax(0,1fr)_40px] items-center gap-2">
              <span className="flex items-center gap-1.5 text-xs text-ink-body">
                <span className={`size-2.5 rounded-[2px] ${row.color}`} />
                {row.label}
              </span>
              <Bar value={row.value} className={row.color} />
              <span className="text-right text-xs font-semibold tabular-nums">{row.value}%</span>
            </div>
          ))}
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-border bg-card px-3 py-2.5">
          <div className="flex min-w-0 items-center gap-2">
            <div className="flex size-[30px] shrink-0 items-center justify-center rounded-full bg-accent font-bold text-accent-foreground">
              D
            </div>
            <div className="flex min-w-0 flex-col gap-0.5">
              <span className="font-semibold">Dimas Pratama</span>
              <span className="text-xs text-muted-foreground">Essay graded by AI, waiting for your review</span>
            </div>
          </div>
          <span className="rounded-full bg-accent px-2 py-[3px] text-xs font-semibold text-accent-foreground">
            Review
          </span>
        </div>
      </SampleCard>
    </>
  );
}

function SampleStat({
  label,
  value,
  bar,
  barClass,
  note,
}: {
  label: string;
  value: string;
  bar: number;
  barClass?: string;
  note: string;
}) {
  return (
    <div className="flex min-w-0 flex-[1_1_200px] flex-col gap-1.5">
      <span className="text-muted-foreground">{label}</span>
      <span className="font-display text-[26px] leading-none font-bold tabular-nums">{value}</span>
      <Bar value={bar} className={barClass} />
      <span className="text-xs text-muted-foreground">{note}</span>
    </div>
  );
}

function StudentShowcase() {
  return (
    <>
      <ShowcaseIntro kicker="For students" title="Learn with a tutor that asks first.">
        Work through each task step by step. Your tutor guides your thinking, so you understand
        the answer and not only copy it.
      </ShowcaseIntro>
      <div aria-hidden="true" className="flex flex-col gap-2.5">
        <p className="font-mono text-2xs tracking-[0.08em] text-showcase-muted uppercase">
          Physics 11-A · Task 4 · Inclined planes
        </p>
        <div className="max-w-[400px] self-end rounded-[18px_18px_4px_18px] bg-muted px-3.5 py-2.5 text-[14px] leading-normal text-foreground">
          Why does the ball slow down when it rolls up the ramp?
        </div>
        <div className="max-w-[440px] self-start rounded-[18px_18px_18px_4px] bg-showcase-raised px-3.5 py-2.5 text-[14px] leading-[1.55] text-showcase-foreground">
          Good question. Before I answer, what{" "}
          <span className="rounded-xs bg-highlight px-[5px] py-px font-semibold text-white">forces</span>{" "}
          act on the ball while it climbs? Sketch them and tell me which way each one points.
        </div>
      </div>
      <div aria-hidden="true" className="flex flex-col gap-2 rounded-xl bg-background px-[18px] py-3.5 text-foreground">
        <div className="flex flex-wrap items-baseline justify-between gap-1.5">
          <span className="font-semibold">Your AI literacy</span>
          <span className="font-display text-[17px] font-bold tabular-nums">
            68<span className="text-sm font-medium text-muted-foreground"> / 100</span>
          </span>
        </div>
        <Bar value={68} />
        <span className="text-xs leading-normal text-muted-foreground">
          You checked your own reasoning in 6 of 20 prompts this month. Try it more to raise your score.
        </span>
      </div>
    </>
  );
}

function AdminShowcase() {
  return (
    <>
      <ShowcaseIntro kicker="For school admins" title="Run the whole school from one place.">
        Approve registrations, manage classes and courses, set up tutor agents and the literacy
        test, and choose the AI models behind it all.
      </ShowcaseIntro>
      <SampleCard>
        <div className="flex flex-wrap items-center justify-between gap-1.5">
          <span className="font-display text-base font-semibold">Registrations</span>
          <span className="rounded-full bg-primary px-2 py-[3px] text-xs font-semibold text-primary-foreground">
            6 waiting for approval
          </span>
        </div>
        <SampleList
          rows={[
            { title: "Budi Santoso", sub: "Teacher · ID 198704122010", tag: <ApproveTag /> },
            { title: "Putu Ayu", sub: "Student · ID 2024-1132", tag: <ApproveTag /> },
          ]}
        />
        <div className="flex flex-col gap-2">
          <span className="font-semibold">Platform setup</span>
          <SampleList
            rows={[
              { title: "AI providers", sub: "Chat, embedding and decision models", tag: <Pill className="bg-success-soft text-success">3 connected</Pill> },
              { title: "Tutor agents", sub: "Shared agents for every teacher", tag: <Pill className="bg-accent text-accent-foreground">4 shared · 1 default</Pill> },
              { title: "Literacy test", sub: "Question bank and test settings", tag: <Pill className="bg-neutral-soft text-ink-subtle">40 questions</Pill> },
            ]}
          />
        </div>
        <div className="flex flex-wrap gap-4">
          {[
            ["12", "Teachers"],
            ["154", "Students"],
            ["18", "Classes"],
            ["2", "Admins"],
          ].map(([n, label]) => (
            <div key={label} className="flex flex-[1_1_100px] flex-col gap-0.5">
              <span className="font-display text-xl font-bold tabular-nums">{n}</span>
              <span className="text-xs text-muted-foreground">{label}</span>
            </div>
          ))}
        </div>
      </SampleCard>
    </>
  );
}

function SampleList({ rows }: { rows: { title: string; sub: string; tag: React.ReactNode }[] }) {
  return (
    <div className="flex flex-col divide-y divide-border rounded-md border border-border bg-card">
      {rows.map((row) => (
        <div key={row.title} className="flex flex-wrap items-center justify-between gap-2 px-3 py-2.5">
          <div className="flex min-w-0 flex-col gap-0.5">
            <span className="font-semibold">{row.title}</span>
            <span className="text-xs text-muted-foreground">{row.sub}</span>
          </div>
          {row.tag}
        </div>
      ))}
    </div>
  );
}

function ApproveTag() {
  return (
    <span className="rounded-md bg-primary px-2 py-[5px] text-xs font-semibold text-primary-foreground">
      Approve
    </span>
  );
}

function Pill({ className, children }: { className: string; children: React.ReactNode }) {
  return <span className={`rounded-full px-2 py-[3px] text-xs font-semibold ${className}`}>{children}</span>;
}
