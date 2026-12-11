"use client";

import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useParams, useRouter } from "next/navigation";
import { chatService } from "@/services/chat.service";
import { useChat } from "@/hooks/useChat";
import { ChatMessage } from "@/components/chat/ChatMessage";
import { StreamingMessage } from "@/components/chat/StreamingMessage";
import { ChatInput } from "@/components/chat/ChatInput";
import { Button } from "@/components/ui/button";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { STATUS_LABEL, STATUS_VARIANT } from "@/lib/taskStatus";
import { ArrowLeft, Lock } from "lucide-react";

export default function ChatRoomPage() {
  const { sessionId } = useParams<{ sessionId: string }>();
  const router = useRouter();
  const bottomRef = useRef<HTMLDivElement>(null);
  // A send the server refused (PRD flow 5) locks the composer at once,
  // before the chat's own read-only state is fetched again.
  const [lockedNote, setLockedNote] = useState<string | null>(null);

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

  const readOnlyNote = lockedNote ?? session?.read_only_note ?? null;

  const {
    messages,
    streamingContent,
    isStreaming,
    error,
    sendMessage,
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

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth" });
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

  return (
    <div className="flex flex-col h-screen bg-background">
      <div className="flex items-center gap-3 px-4 py-3 border-b bg-card shrink-0">
        <Button variant="secondary" size="icon" onClick={() => router.back()} aria-label="Back">
          <ArrowLeft />
        </Button>
        <div className="flex-1 min-w-0 flex items-center gap-2">
          <p className="type-section-title truncate">{session.task_title ?? "Chat"}</p>
          <Badge variant={STATUS_VARIANT[session.status]}>{STATUS_LABEL[session.status]}</Badge>
        </div>
      </div>

      <div className="flex-1 overflow-y-auto px-4 py-6">
        <div className="max-w-3xl mx-auto space-y-4">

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
            <ChatMessage key={idx} message={msg} />
          ))}

          {isStreaming && streamingContent && (
            <StreamingMessage content={streamingContent} />
          )}

          {error && error !== readOnlyNote && <Alert variant="error">{error}</Alert>}

          <div ref={bottomRef} />
        </div>
      </div>

      {/* PRD p.26 Read-only: the history without a composer, and why. */}
      {readOnlyNote ? (
        <div className="border-t bg-card px-4 py-4 shrink-0">
          <p role="status" className="max-w-3xl mx-auto flex items-start gap-2 text-sm text-muted-foreground">
            <Lock className="w-4 h-4 shrink-0 mt-0.5" />
            {readOnlyNote}
          </p>
        </div>
      ) : (
        <ChatInput onSend={sendMessage} onStop={stopStream} isStreaming={isStreaming} />
      )}
    </div>
  );
}