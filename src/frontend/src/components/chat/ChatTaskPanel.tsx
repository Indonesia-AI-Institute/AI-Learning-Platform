"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";

import { RichText } from "@/components/tasks/RichText";
import { Button } from "@/components/ui/button";
import { formatDue } from "@/lib/catalog";
import { formatLastActive } from "@/lib/studentChats";
import type { Task } from "@/types/task.types";

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex justify-between gap-2">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="font-semibold tabular-nums">{children}</dd>
    </div>
  );
}

// PRD S-10: the collapsible Task info panel beside the chat, with the full
// instructions, then Due, Messages, Started and Teacher. No class materials
// here (S-11).
export function ChatTaskPanel({ open, onToggle, task, className, teacher, messages, startedAt }: {
  open: boolean;
  onToggle: () => void;
  task: Task | undefined;
  className: string | undefined;
  teacher: string | undefined;
  messages: number;
  startedAt: string;
}) {
  if (!open) {
    return (
      <aside aria-label="Task info" className="flex w-12 shrink-0 flex-col overflow-hidden rounded-xl border border-border bg-card">
        <button
          type="button"
          aria-expanded={false}
          aria-label="Show task info"
          title="Show task info"
          onClick={onToggle}
          className="flex flex-1 flex-col items-center gap-3 py-3.5 text-accent-foreground"
        >
          <ChevronLeft className="size-4" />
          <span className="font-mono text-2xs tracking-[0.08em] text-muted-foreground uppercase [writing-mode:vertical-rl]">Task info</span>
        </button>
      </aside>
    );
  }

  const due = task?.due_date ? formatDue(task.due_date) : "No due date";
  return (
    <aside aria-label="Task info" className="flex w-80 shrink-0 flex-col overflow-hidden rounded-xl border border-border bg-card max-lg:hidden">
      <div className="flex items-center justify-between gap-2 border-b border-border py-2.5 pr-3.5 pl-[18px]">
        <span className="font-mono text-2xs tracking-[0.08em] text-muted-foreground uppercase">Task info</span>
        <Button variant="secondary" size="icon-sm" aria-expanded aria-label="Hide task info" title="Hide task info" onClick={onToggle}>
          <ChevronRight />
        </Button>
      </div>
      <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-[18px] py-4">
        <div className="flex flex-col gap-[5px]">
          <h2 className="font-display text-[17px] leading-[1.2] font-semibold">{task?.title ?? ""}</h2>
          <span className="text-muted-foreground">{[className, task?.due_date ? `Due ${due}` : null].filter(Boolean).join(" · ")}</span>
        </div>
        <RichText html={task?.description} className="text-sm leading-[1.55]" />
        <dl className="flex flex-col gap-2 border-t border-border pt-3.5">
          <Row label="Due">{due}</Row>
          <Row label="Messages">{messages}</Row>
          <Row label="Started">{formatLastActive(startedAt)}</Row>
          <Row label="Teacher">{teacher ?? "—"}</Row>
        </dl>
      </div>
    </aside>
  );
}
