"use client";

import { useEffect, useRef, useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";

import { RichText } from "@/components/tasks/RichText";
import { Button } from "@/components/ui/button";
import { formatDue } from "@/lib/catalog";
import { formatLastActive } from "@/lib/studentChats";
import { cn } from "@/lib/utils";
import type { Task } from "@/types/task.types";

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex justify-between gap-2">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="font-semibold tabular-nums">{children}</dd>
    </div>
  );
}

const WIDE = "(min-width: 1024px)";

// PRD S-10: the collapsible Task info panel beside the chat, with the full
// instructions, then Due, Messages, Started and Teacher. No class materials
// here (S-11). From lg up it sits beside the chat (`open`). Below lg there is
// no room beside it (NFR "usable down to tablet", WP-17): the rail stays,
// and it opens the panel over the chat; Escape or Hide closes it and focus
// goes back to the rail.
export function ChatTaskPanel({ open, onToggle, task, className, teacher, messages, startedAt }: {
  open: boolean;
  onToggle: () => void;
  task: Task | undefined;
  className: string | undefined;
  teacher: string | undefined;
  messages: number;
  startedAt: string;
}) {
  const [overlay, setOverlay] = useState(false);
  const rail = useRef<HTMLButtonElement>(null);
  const hide = useRef<HTMLButtonElement>(null);

  const closeOverlay = () => {
    setOverlay(false);
    rail.current?.focus();
  };
  useEffect(() => {
    if (!overlay) return;
    hide.current?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      setOverlay(false);
      rail.current?.focus();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [overlay]);

  const showRail = () => {
    if (typeof window !== "undefined" && window.matchMedia?.(WIDE).matches) onToggle();
    else setOverlay(true);
  };

  const body = { task, className, teacher, messages, startedAt };
  return (
    <>
      {/* With the panel open (lg up) the rail is only the small-screen way in,
          so it is not a second "Task info" landmark. */}
      <Rail
        landmark={!open}
        className={cn("flex w-12 shrink-0 flex-col overflow-hidden rounded-xl border border-border bg-card", open && "lg:hidden")}
      >
        <button
          ref={rail}
          type="button"
          aria-expanded={overlay}
          aria-label="Show task info"
          title="Show task info"
          onClick={showRail}
          className="flex flex-1 flex-col items-center gap-3 py-3.5 text-accent-foreground"
        >
          <ChevronLeft className="size-4" />
          <span className="font-mono text-2xs tracking-[0.08em] text-muted-foreground uppercase [writing-mode:vertical-rl]">Task info</span>
        </button>
      </Rail>
      {open && (
        <aside aria-label="Task info" className="hidden w-80 shrink-0 flex-col overflow-hidden rounded-xl border border-border bg-card lg:flex">
          <PanelBody {...body} onHide={onToggle} />
        </aside>
      )}
      {overlay && (
        <div className="fixed inset-0 z-40 lg:hidden">
          <div aria-hidden className="absolute inset-0 bg-overlay" onClick={closeOverlay} />
          <aside
            role="dialog"
            aria-modal="true"
            aria-label="Task info"
            className="absolute top-2 right-2 bottom-2 flex w-80 max-w-[calc(100%-1rem)] flex-col overflow-hidden rounded-xl border border-border bg-card shadow-modal"
          >
            <PanelBody {...body} onHide={closeOverlay} hideRef={hide} />
          </aside>
        </div>
      )}
    </>
  );
}

function Rail({ landmark, className, children }: { landmark: boolean; className: string; children: React.ReactNode }) {
  return landmark
    ? <aside aria-label="Task info" className={className}>{children}</aside>
    : <div className={className}>{children}</div>;
}

function PanelBody({ task, className, teacher, messages, startedAt, onHide, hideRef }: {
  task: Task | undefined;
  className: string | undefined;
  teacher: string | undefined;
  messages: number;
  startedAt: string;
  onHide: () => void;
  hideRef?: React.Ref<HTMLButtonElement>;
}) {
  const due = task?.due_date ? formatDue(task.due_date) : "No due date";
  return (
    <>
      <div className="flex items-center justify-between gap-2 border-b border-border py-2.5 pr-3.5 pl-[18px]">
        <span className="font-mono text-2xs tracking-[0.08em] text-muted-foreground uppercase">Task info</span>
        <Button ref={hideRef} variant="secondary" size="icon-sm" aria-expanded aria-label="Hide task info" title="Hide task info" onClick={onHide}>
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
    </>
  );
}
