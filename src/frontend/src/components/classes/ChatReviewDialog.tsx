"use client";

import { useState } from "react";
import { Bot } from "lucide-react";

import { Initial, TEXTAREA } from "@/components/admin/CatalogParts";
import { ChatImages } from "@/components/chat/ChatImages";
import { ChatSources } from "@/components/chat/ChatSources";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { EmptyState } from "@/components/ui/empty-state";
import { useChatReview, useReviseChat } from "@/hooks/useIcap";
import { formatDateTime } from "@/lib/catalog";
import { getErrorMessage } from "@/lib/errors";
import {
  ICAP_LEVEL_STYLES, levelBadge, levelName, MSG_AI_PENDING, MSG_NOT_REVISED, MSG_RUNNING, revisionError, statusTone,
} from "@/lib/icap";
import { cn } from "@/lib/utils";
import type { ChatReview, IcapLevel } from "@/types/icap.types";

// The chat review modal (PRD I-5..I-10, Revision rules; Teacher-ClassDetail
// layout, D-030). The chat is classified once as a whole (I-2): there are
// no per-prompt labels (D-017 point 3).
export function ChatReviewDialog({ chatId, onOpenChange }: { chatId: string | null; onOpenChange: (open: boolean) => void }) {
  const review = useChatReview(chatId);
  const r = review.data;
  return (
    <Dialog open={chatId !== null} onOpenChange={onOpenChange}>
      <DialogContent className="h-full max-h-[min(720px,calc(100%-2rem))] max-w-[1080px] overflow-hidden p-0">
        {review.isLoading || !r ? (
          <div className="p-5">
            <DialogHeader><DialogTitle>Chat</DialogTitle></DialogHeader>
            {review.isError
              ? <Alert variant="error">{getErrorMessage(review.error, "The chat could not be loaded.")}</Alert>
              : <EmptyState bordered={false}>Loading the chat...</EmptyState>}
          </div>
        ) : (
          <ReviewBody key={r.chat_id} review={r} onClose={() => onOpenChange(false)} />
        )}
      </DialogContent>
    </Dialog>
  );
}

function ReviewBody({ review: r, onClose }: { review: ChatReview; onClose: () => void }) {
  const [tab, setTab] = useState<"prompts" | "chats">("prompts");
  const pending = r.ai.status === "Pending";
  let promptNo = 0;
  const messages = r.messages.map((m) => ({ ...m, n: m.role === "user" ? ++promptNo : 0 }))
    .filter((m) => tab === "chats" || m.role === "user");

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex items-start gap-2.5 px-4 pt-3.5 pb-3">
        <Initial name={r.student.name} className="size-[34px] text-[13px]" />
        <DialogHeader className="flex-1">
          <DialogTitle className="flex items-baseline gap-2 text-base text-foreground">
            {r.student.name}
            {r.student.id_number && <span className="font-mono text-2xs font-medium text-ink-subtle">{r.student.id_number}</span>}
          </DialogTitle>
        </DialogHeader>
      </div>
      <dl className="grid grid-cols-[minmax(0,1fr)_160px_100px] gap-4 px-4 pb-3">
        <Meta label="Task" value={r.task.title} strong />
        <Meta label="Last active" value={formatDateTime(r.last_active)} />
        <Meta label="Prompts" value={String(r.prompts)} />
      </dl>

      <div className="flex min-h-0 flex-1 border-t border-border">
        <div className="flex min-w-0 flex-1 flex-col">
          <div role="tablist" aria-label="Chat view" className="flex gap-4 border-b border-border px-4">
            {(["prompts", "chats"] as const).map((t) => (
              <button
                key={t}
                type="button"
                role="tab"
                aria-selected={tab === t}
                onClick={() => setTab(t)}
                className={cn(
                  "-mb-px border-b-[3px] px-0.5 py-2 text-sm font-semibold",
                  tab === t ? "border-primary text-primary" : "border-transparent text-ink-body"
                )}
              >
                {t === "prompts" ? "Prompts" : "Chats"}
              </button>
            ))}
          </div>
          <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-4 py-3.5" data-testid="review-messages">
            {messages.length === 0 && <EmptyState bordered={false}>This chat has no messages.</EmptyState>}
            {messages.map((m, i) => {
              const student = m.role === "user";
              return (
                <div key={i} className={cn("flex items-start gap-2.5", student && "flex-row-reverse")}>
                  {student
                    ? <Initial name={r.student.name} className="size-[26px] text-[11px]" />
                    : <span className="flex size-[26px] shrink-0 items-center justify-center rounded-full bg-[#24182A] text-white"><Bot className="size-3.5" /></span>}
                  <div className={cn("flex max-w-[78%] min-w-0 flex-col gap-1", student ? "items-end" : "items-start")}>
                    <span className="text-2xs text-ink-subtle">
                      <strong className="font-semibold text-ink-body">{student ? r.student.name : "AI tutor"}</strong>
                      {student && ` · Prompt ${m.n}`}
                    </span>
                    <ChatImages images={m.images} />
                    <div className={cn(
                      "rounded-xl border px-2.5 py-2 text-[12.5px] leading-normal whitespace-pre-wrap",
                      student ? "rounded-tr-sm border-[#E5CCE3] bg-accent" : "rounded-tl-sm border-border bg-card"
                    )}>
                      {m.content}
                      {!student && <ChatSources sources={m.sources} />}
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        </div>

        <aside aria-label="Classification" className="flex w-[320px] shrink-0 flex-col gap-3 overflow-y-auto border-l border-border bg-background px-4 py-3.5">
          <AISection review={r} />
          <RevisionSection review={r} />
        </aside>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border bg-background px-4 py-2">
        <span className="text-xs text-ink-subtle">{pending ? MSG_RUNNING : ""}</span>
        <Button variant="secondary" size="sm" onClick={onClose}>Close</Button>
      </div>
    </div>
  );
}

function Meta({ label, value, strong }: { label: string; value: string; strong?: boolean }) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <dt className="font-mono text-[10px] tracking-[0.06em] text-ink-subtle uppercase">{label}</dt>
      <dd className={cn("text-sm break-words", strong && "font-semibold")}>{value}</dd>
    </div>
  );
}

function Badge({ level }: { level: IcapLevel | null }) {
  return <span className={cn("rounded-full px-2.5 py-0.5 text-xs font-semibold", levelBadge(level))}>{level ? levelName(level) : "Not ready"}</span>;
}

// I-7: the AI result in its own section, kept after a revision (I-10).
function AISection({ review: r }: { review: ChatReview }) {
  const tone = statusTone(r.ai.status);
  const ready = r.ai.level !== null;
  return (
    <section aria-label="AI classification" className="flex flex-col gap-2 rounded-lg border border-border bg-card p-3">
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-sm font-bold">AI classification</h3>
        <span className={cn("inline-flex items-center gap-1.5 text-xs font-semibold", tone.text)}>
          <span aria-hidden className={cn("size-[7px] rounded-full", tone.dot)} />{r.ai.status}
        </span>
      </div>
      <div><Badge level={r.ai.level} /></div>
      <span className="font-mono text-[10px] tracking-[0.06em] text-ink-subtle uppercase">Reasoning</span>
      <p className="text-[12.5px] leading-relaxed text-ink-body">{ready ? r.ai.reason : MSG_AI_PENDING}</p>
    </section>
  );
}

// I-8, I-9 and the Revision rules: a level and a reason of 10–500
// characters, saved while Pending too (Flow 7); each save is audited.
function RevisionSection({ review: r }: { review: ChatReview }) {
  const [editing, setEditing] = useState(false);
  const [level, setLevel] = useState<IcapLevel | "">("");
  const [reason, setReason] = useState("");
  const [tried, setTried] = useState(false);
  const revise = useReviseChat(r.chat_id);
  const problem = revisionError(level, reason);

  const start = () => {
    setLevel(r.revision?.level ?? r.ai.level ?? "");
    setReason(r.revision?.reason ?? "");
    setTried(false);
    revise.reset();
    setEditing(true);
  };
  const save = () => {
    setTried(true);
    if (problem || !level) return;
    revise.mutate({ level, reason: reason.trim() }, { onSuccess: () => setEditing(false) });
  };

  return (
    <section aria-label="Teacher revision" className="flex flex-col gap-2 rounded-lg border border-border bg-card p-3">
      <h3 className="text-sm font-bold">Teacher revision</h3>
      {r.revision ? (
        <div className="flex flex-col gap-2">
          <div><Badge level={r.revision.level} /></div>
          <span className="font-mono text-[10px] tracking-[0.06em] text-ink-subtle uppercase">Reason</span>
          <p className="text-[12.5px] leading-relaxed text-ink-body">{r.revision.reason}</p>
          {r.revision.revised_by_name && (
            <p className="text-2xs text-ink-subtle">
              {r.revision.revised_by_name}{r.revision.revised_at ? ` · ${formatDateTime(r.revision.revised_at)}` : ""}
            </p>
          )}
        </div>
      ) : (
        <p className="text-[12.5px] leading-relaxed text-ink-subtle">{MSG_NOT_REVISED}</p>
      )}
      {!editing ? (
        <Button variant="secondary" size="sm" className="self-start" onClick={start}>
          {r.revision ? "Edit revision" : "Revise classification"}
        </Button>
      ) : (
        <div className="flex flex-col gap-2.5 rounded-lg border border-border bg-background p-2.5">
          <span className="text-sm font-semibold">Revise classification</span>
          <div role="radiogroup" aria-label="ICAP level" className="flex flex-col gap-1">
            {ICAP_LEVEL_STYLES.map((o) => (
              <button
                key={o.level}
                type="button"
                role="radio"
                aria-checked={level === o.level}
                onClick={() => setLevel(o.level)}
                className={cn(
                  "flex w-full items-center gap-2 rounded-md border px-2 py-1.5 text-left text-sm",
                  level === o.level ? "border-[#BD9DBA] bg-accent" : "border-border bg-card"
                )}
              >
                <span aria-hidden className={cn("size-3.5 rounded-full border-4 bg-card", level === o.level ? "border-primary" : "border-input")} />
                {o.name}
              </button>
            ))}
          </div>
          <div className="flex flex-col gap-1">
            <label htmlFor={`rev-reason-${r.chat_id}`} className="text-xs font-semibold">Reason</label>
            <textarea
              id={`rev-reason-${r.chat_id}`}
              rows={3}
              className={TEXTAREA}
              placeholder="Why does this chat fit this level?"
              value={reason}
              aria-invalid={tried && !!problem}
              onChange={(e) => setReason(e.target.value)}
            />
            <span className="text-2xs text-ink-subtle">10 to 500 characters.</span>
          </div>
          {tried && problem && <p role="alert" className="text-xs text-destructive">{problem}</p>}
          {revise.isError && <Alert variant="error">{getErrorMessage(revise.error, "The revision could not be saved.")}</Alert>}
          <div className="flex justify-end gap-1.5">
            <Button variant="secondary" size="sm" onClick={() => setEditing(false)}>Cancel</Button>
            <Button size="sm" disabled={revise.isPending} onClick={save}>Save revision</Button>
          </div>
        </div>
      )}
    </section>
  );
}
