"use client";

import { TutorAvatar } from "@/components/chat/ChatMessage";
import { MarkdownContent } from "@/components/chat/MarkdownContent";

export function StreamingMessage({ content }: { content: string }) {
  return (
    <div className="flex max-w-[min(620px,92%)] items-start gap-2">
      <TutorAvatar />
      <div className="min-w-0 rounded-[4px_16px_16px_16px] border border-border bg-card px-3 py-2">
        <span className="sr-only">Tutor is replying: </span>
        <MarkdownContent content={content} />
        <span
          aria-hidden="true"
          className="mt-1 inline-block h-4 w-0.5 animate-pulse bg-primary"
        />
      </div>
    </div>
  );
}
