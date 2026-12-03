"use client";

import { useLayoutEffect, useRef, useState, KeyboardEvent } from "react";
import { Button } from "@/components/ui/button";
import { Send, Square } from "lucide-react";

interface ChatInputProps {
  onSend: (message: string) => void;
  onStop?: () => void;
  isStreaming: boolean;
  disabled?: boolean;
}

// One line (40px) up to eight lines of 20px, then it scrolls:
// 8 × 20 line height + 2 × 9 padding + 2 × 1 border.
const MAX_HEIGHT = 180;

export function ChatInput({ onSend, onStop, isStreaming, disabled }: ChatInputProps) {
  const [value, setValue] = useState("");
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  // Resize on every change, including the reset to "" after sending, so the
  // box shrinks back to one line.
  useLayoutEffect(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight + 2, MAX_HEIGHT)}px`;
  }, [value]);

  const handleSend = () => {
    if (!value.trim() || isStreaming) return;
    onSend(value.trim());
    setValue("");
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      handleSend();
    }
  };

  return (
    <div className="border-t border-border bg-card px-4 py-3">
      <div className="mx-auto flex max-w-3xl items-end gap-2">
        <textarea
          ref={textareaRef}
          value={value}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={handleKeyDown}
          placeholder="Type your message. Enter to send."
          aria-label="Message"
          disabled={disabled || isStreaming}
          rows={1}
          className="h-10 max-h-[180px] min-w-0 flex-1 resize-none overflow-y-auto rounded-md border border-input bg-card px-3 py-[9px] text-sm leading-5 text-foreground placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:bg-disabled disabled:text-disabled-foreground"
        />

        {isStreaming ? (
          <Button
            size="icon-lg"
            variant="secondary"
            onClick={onStop}
            aria-label="Stop response"
          >
            <Square />
          </Button>
        ) : (
          <Button
            size="icon-lg"
            onClick={handleSend}
            disabled={!value.trim() || disabled}
            aria-label="Send message"
          >
            <Send />
          </Button>
        )}
      </div>
      <p className="mt-2 text-center text-2xs text-muted-foreground">
        AI can make mistakes. Verify important information.
      </p>
    </div>
  );
}
