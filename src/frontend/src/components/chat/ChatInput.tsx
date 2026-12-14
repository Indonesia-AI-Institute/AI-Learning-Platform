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

// One line (40px) up to 160px, then it scrolls (the Tutor-Chat design).
const MAX_HEIGHT = 160;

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
    <div className="border-t border-border px-[18px] pt-3 pb-2">
      <div className="mx-auto flex max-w-[820px] items-end gap-2">
        <textarea
          ref={textareaRef}
          value={value}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={handleKeyDown}
          placeholder="Type your answer. Enter to send, Shift+Enter for a new line."
          aria-label="Your message"
          disabled={disabled || isStreaming}
          rows={1}
          className="h-10 max-h-[160px] min-w-0 flex-1 resize-none overflow-y-auto rounded-md border border-input bg-card px-3 py-[9px] text-sm leading-5 text-foreground placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:bg-disabled disabled:text-disabled-foreground"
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
      <p className="mx-auto mt-1.5 max-w-[820px] text-center text-2xs text-muted-foreground">
        Your tutor can make mistakes. Check important answers against your notes.
      </p>
    </div>
  );
}
