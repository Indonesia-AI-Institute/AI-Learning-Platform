import Link from "next/link";

// A dashboard list: a titled card with a link and rows, or an empty
// state. Shared by the teacher and student dashboards (same design).

export function DashboardPanel({ id, title, link, href, empty, children }: {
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

export function DashboardRow({ title, sub, side, href }: { title: string; sub: string; side: string; href?: string }) {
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
