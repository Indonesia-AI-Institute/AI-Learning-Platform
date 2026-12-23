"use client";

import { MessageCircle } from "lucide-react";
import { ChatImages } from "@/components/chat/ChatImages";
import { ChatSources } from "@/components/chat/ChatSources";
import { MarkdownContent } from "@/components/chat/MarkdownContent";
import { ChatMessage as ChatMessageType } from "@/types/chat.types";

interface ChatMessageProps {
  message: ChatMessageType;
}

export function TutorAvatar() {
  return (
    <div
      aria-hidden="true"
      className="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-full bg-primary text-primary-foreground"
    >
      <MessageCircle className="size-3.5" />
    </div>
  );
}

function MessageTime({ value }: { value: string }) {
  return (
    <time dateTime={value} className="px-1 font-mono text-[10px] text-[#8C868C]">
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
        <ChatImages images={message.images} />
        <div className="max-w-[min(560px,85%)] rounded-[12px_16px_4px_16px] bg-muted px-3 py-2 leading-[1.55] wrap-anywhere whitespace-pre-wrap">
          <span className="sr-only">You: </span>
          {message.content}
        </div>
        <MessageTime value={message.created_at} />
      </div>
    );
  }

  return (
    <div className="flex flex-col items-start gap-1">
      <div className="flex max-w-[min(620px,92%)] items-start gap-2">
        <TutorAvatar />
        <div className="min-w-0 rounded-[4px_16px_16px_16px] border border-border bg-card px-3 py-2">
          <span className="sr-only">Tutor: </span>
          <MarkdownContent content={message.content} />
          <ChatSources sources={message.sources} />
          {message.stopped && (
            <p className="mt-1.5 border-t border-border pt-1.5 text-xs text-muted-foreground italic">
              {STOPPED_NOTE}
            </p>
          )}
        </div>
      </div>
      <MessageTime value={message.created_at} />
    </div>
  );
}

/** Under a tutor reply that was cut off: it is partial, and the tutor does
 *  not see it in later turns, so asking again gets a whole answer. */
export const STOPPED_NOTE = "This reply stopped before it finished. Ask again to get the whole answer.";
