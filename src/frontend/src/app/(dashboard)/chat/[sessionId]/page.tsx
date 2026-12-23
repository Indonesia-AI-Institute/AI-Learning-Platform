"use client";

import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { chatService } from "@/services/chat.service";
import { classService } from "@/services/class.service";
import { taskService } from "@/services/task.service";
import { ChatTaskPanel } from "@/components/chat/ChatTaskPanel";
import { formatDue } from "@/lib/catalog";
import { useChat } from "@/hooks/useChat";
import { useOnline } from "@/hooks/useOnline";
import { ChatMessage } from "@/components/chat/ChatMessage";
import { StreamingMessage } from "@/components/chat/StreamingMessage";
import { ChatInput } from "@/components/chat/ChatInput";
import { Button } from "@/components/ui/button";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { STATUS_LABEL, STATUS_VARIANT } from "@/lib/taskStatus";
import { ArrowLeft, Lock, RotateCcw, WifiOff } from "lucide-react";

export default function ChatRoomPage() {
  const { sessionId } = useParams<{ sessionId: string }>();
  const router = useRouter();
  const listRef = useRef<HTMLDivElement>(null);
  // A send the server refused (PRD flow 5) locks the composer at once,
  // before the chat's own read-only state is fetched again.
  const [lockedNote, setLockedNote] = useState<string | null>(null);
  const [infoOpen, setInfoOpen] = useState(true);
  const online = useOnline();

  const {
    data: session,
    isLoading: loadingSession,
    isError: sessionError,
  } = useQuery({
    queryKey: ["session", sessionId],
    queryFn: () => chatService.getSessionById(sessionId),
    staleTime: 0,
    retry: 2,
    retryDelay: 500,
  });

  const { data: history, isLoading: loadingHistory } = useQuery({
    queryKey: ["chatHistory", sessionId],
    queryFn: () => chatService.getHistory(sessionId),
    enabled: !!sessionId,
    staleTime: 0,
  });

  // The header and Task info panel (PRD S-9, S-10). A task edited
  // mid-chat shows its new instructions after the next reply or when the
  // page regains focus (PRD p.35).
  const { data: task } = useQuery({
    queryKey: ["task", session?.task_id],
    queryFn: () => taskService.getTaskDetail(session!.task_id),
    enabled: !!session?.task_id,
    staleTime: 0,
    refetchOnWindowFocus: true,
  });
  const { data: klass } = useQuery({
    queryKey: ["class", task?.class_id],
    queryFn: () => classService.getClassDetail(task!.class_id),
    enabled: !!task?.class_id,
  });

  const readOnlyNote = lockedNote ?? session?.read_only_note ?? null;

  const {
    messages,
    streamingContent,
    isStreaming,
    error,
    canRetry,
    restore,
    sendMessage,
    retry,
    stopStream,
    resetMessages,
  } = useChat({
    sessionId,
    initialMessages: history?.messages ?? [],
    onLocked: setLockedNote,
  });

  useEffect(() => {
    if (history?.messages && !isStreaming) {
      resetMessages(history.messages);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [history?.messages]);

  // Scroll the message list only. scrollIntoView also scrolls every
  // scrollable ancestor, the window included, which pushed the whole chat
  // up and left an empty band under it.
  useEffect(() => {
    const list = listRef.current;
    list?.scrollTo?.({ top: list.scrollHeight, behavior: "smooth" });
  }, [messages, streamingContent]);

  if (loadingSession) {
    return (
      <div className="flex h-screen items-center justify-center">
        <div className="text-center space-y-2">
          <div className="w-6 h-6 border-2 border-primary border-t-transparent rounded-full animate-spin mx-auto" />
          <p className="text-muted-foreground text-sm">Loading chat...</p>
        </div>
      </div>
    );
  }

  if (sessionError || !session) {
    return (
      <div className="flex h-screen items-center justify-center">
        <div className="text-center space-y-4 max-w-xs px-4">
          <p className="font-medium">Chat not found</p>
          <p className="text-sm text-muted-foreground">
            You may not have access to this chat.
          </p>
          <Button onClick={() => router.back()}>Go back</Button>
        </div>
      </div>
    );
  }

  const backHref = task ? `/classes/${task.class_id}` : "/classes";
  const subtitle = [klass?.name ?? task?.class_info?.name, task?.due_date ? `Due ${formatDue(task.due_date)}` : null]
    .filter(Boolean)
    .join(" · ");

  return (
    <div className="flex h-screen gap-4 overflow-hidden bg-background p-[18px]">
      <section aria-label="Chat" className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-xl border border-border bg-card">
        <header className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border px-[18px] py-3">
          <div className="flex min-w-0 items-center gap-2.5">
            <Button asChild variant="secondary" className="h-8 w-10 shrink-0 px-0">
              <Link href={backHref} aria-label="Back to class"><ArrowLeft /></Link>
            </Button>
            <div className="flex min-w-0 flex-col gap-0.5">
              <div className="flex min-w-0 items-center gap-2">
                <h1 className="truncate font-display text-base font-semibold tracking-[-0.01em] text-primary">{task?.title ?? session.task_title ?? "Chat"}</h1>
                <Badge variant={STATUS_VARIANT[session.status]}>{STATUS_LABEL[session.status]}</Badge>
              </div>
              {subtitle && <span className="text-xs text-muted-foreground">{subtitle}</span>}
            </div>
          </div>
        </header>

        {!online && (
          <p role="status" className="flex shrink-0 items-center justify-center gap-2 border-b border-border bg-warning-soft px-[18px] py-2 text-sm text-foreground">
            <WifiOff className="size-4" />You are offline
          </p>
        )}

        {/* relative: the bubbles' sr-only labels are position:absolute, and
            without a positioned ancestor they sat against the page and made
            it taller than the screen once the chat was long. */}
        <div ref={listRef} className="relative min-h-0 flex-1 overflow-y-auto bg-background">
          <div className="mx-auto flex w-full max-w-[820px] flex-col gap-3.5 px-[18px] py-5">

            {!loadingHistory && messages.length === 0 && !isStreaming && (
              <div className="flex flex-col items-center justify-center py-16 text-center">
                <p className="font-medium">Start your conversation</p>
                <p className="text-sm text-muted-foreground mt-1">
                  Ask the AI anything about this task.
                </p>
              </div>
            )}

            {loadingHistory && (
              <div className="flex justify-center py-8">
                <div className="w-5 h-5 border-2 border-primary border-t-transparent rounded-full animate-spin" />
              </div>
            )}

            {messages.map((msg, idx) => (
              <ChatMessage key={msg.id ?? idx} message={msg} />
            ))}

            {isStreaming && streamingContent && (
              <StreamingMessage content={streamingContent} />
            )}

            {error && error !== readOnlyNote && (
              <Alert variant="error">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span>{error}</span>
                  {canRetry && !readOnlyNote && (
                    <Button size="sm" variant="secondary" onClick={retry} disabled={isStreaming || !online}>
                      <RotateCcw />Retry
                    </Button>
                  )}
                </div>
              </Alert>
            )}

          </div>
        </div>

        {/* PRD p.26 Read-only: the history without a composer, and why. */}
        {readOnlyNote ? (
          <div className="shrink-0 border-t border-border px-[18px] py-4">
            <p role="status" className="mx-auto flex max-w-[820px] items-start gap-2 text-sm text-muted-foreground">
              <Lock className="w-4 h-4 shrink-0 mt-0.5" />
              {readOnlyNote}
            </p>
            {/* A send refused mid-chat: the message was not sent, but the
                student keeps its text (PRD p.36, WP-13). */}
            {lockedNote && restore?.text && (
              <div className="mx-auto mt-3 flex max-w-[820px] flex-col gap-1">
                <label htmlFor="unsent-message" className="text-xs font-semibold text-muted-foreground">
                  Your message was not sent
                </label>
                <textarea
                  id="unsent-message"
                  readOnly
                  value={restore.text}
                  rows={3}
                  className="w-full resize-none rounded-md border border-border bg-muted px-3 py-2 text-sm text-ink-body"
                />
              </div>
            )}
          </div>
        ) : (
          <ChatInput
            onSend={sendMessage}
            onStop={stopStream}
            isStreaming={isStreaming}
            online={online}
            restore={restore}
            acceptsImages={session.accepts_images}
            onUpload={(file) => chatService.uploadImage(sessionId, file)}
          />
        )}
      </section>
      <ChatTaskPanel
        open={infoOpen}
        onToggle={() => setInfoOpen((v) => !v)}
        task={task}
        className={klass?.name ?? task?.class_info?.name}
        teacher={klass?.owner?.full_name}
        messages={messages.length}
        startedAt={session.created_at}
      />
    </div>
  );
}