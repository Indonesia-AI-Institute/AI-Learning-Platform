"use client";

import { MarkdownContent } from "@/components/chat/MarkdownContent";
import { ChatMessage as ChatMessageType } from "@/types/chat.types";

interface ChatMessageProps {
  message: ChatMessageType;
}

export function TutorAvatar() {
  return (
    <div
      aria-hidden="true"
      className="flex size-7 shrink-0 items-center justify-center rounded-full bg-primary text-xs font-bold text-primary-foreground"
    >
      T
    </div>
  );
}

function MessageTime({ value }: { value: string }) {
  return (
    <time dateTime={value} className="px-1 text-2xs text-muted-foreground">
      {new Date(value).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}
    </time>
  );
}

// Student bubble on the right in grey; tutor bubble on the left in white
// with an avatar.
export function ChatMessage({ message }: ChatMessageProps) {
  if (message.role === "user") {
    return (
      <div className="flex flex-col items-end gap-1">
        <div className="max-w-[80%] rounded-[12px_16px_4px_16px] bg-muted px-3 py-2 leading-[1.55] whitespace-pre-wrap">
          <span className="sr-only">You: </span>
          {message.content}
        </div>
        <MessageTime value={message.created_at} />
      </div>
    );
  }

  return (
    <div className="flex items-start gap-2.5">
      <TutorAvatar />
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="rounded-[4px_16px_16px_16px] border border-border bg-card px-3.5 py-2.5">
          <span className="sr-only">Tutor: </span>
          <MarkdownContent content={message.content} />
        </div>
        <MessageTime value={message.created_at} />
      </div>
    </div>
  );
}
