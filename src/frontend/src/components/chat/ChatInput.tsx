"use client";

import { useEffect, useLayoutEffect, useRef, useState, KeyboardEvent } from "react";
import { ImagePlus, Loader2, Send, Square, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { SendOptions } from "@/hooks/useChat";
import { getErrorMessage } from "@/lib/errors";
import {
  MAX_CHAT_IMAGES, MAX_MESSAGE_CHARS, chatImageError, counterText, messageLength,
} from "@/lib/chatStream";
import { cn } from "@/lib/utils";
import type { UploadedChatImage } from "@/types/chat.types";

interface ChatInputProps {
  /** Returns false when the message could not be sent (it stays here). */
  onSend: (message: string, opts?: SendOptions) => boolean | void;
  onStop?: () => void;
  isStreaming: boolean;
  disabled?: boolean;
  /** Offline, a send waits and goes once the network is back (PRD p.34). */
  online?: boolean;
  /** Text a send gave back because it never reached the server. */
  restore?: { text: string; at: number } | null;
  /** The Chat model takes images (D-031 Q-1). */
  acceptsImages?: boolean;
  onUpload?: (file: File) => Promise<UploadedChatImage>;
}

interface Attachment {
  key: string;
  preview: string;
  id?: string;
  uploading: boolean;
}

// One line (40px) up to 160px, then it scrolls (the Tutor-Chat design).
const MAX_HEIGHT = 160;

export function ChatInput({
  onSend, onStop, isStreaming, disabled, online = true, restore, acceptsImages, onUpload,
}: ChatInputProps) {
  const [value, setValue] = useState(restore?.text ?? "");
  const [waiting, setWaiting] = useState(false);
  const [attachments, setAttachments] = useState<Attachment[]>([]);
  const [imageError, setImageError] = useState<string | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  // Resize on every change, including the reset to "" after sending, so the
  // box shrinks back to one line.
  useLayoutEffect(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight + 2, MAX_HEIGHT)}px`;
  }, [value]);

  // Text a failed send gave back replaces the draft once per failure.
  const [restored, setRestored] = useState(restore);
  if (restore !== restored) {
    setRestored(restore);
    if (restore) setValue(restore.text);
  }

  const tooLong = messageLength(value) > MAX_MESSAGE_CHARS;
  const uploading = attachments.some((a) => a.uploading);
  const counter = counterText(value);

  // backOnline: the browser's online event fired, before the prop catches up.
  const send = (backOnline = false) => {
    const text = value.trim();
    if (!text || isStreaming || tooLong || uploading) return;
    if (!online && !backOnline) {
      setWaiting(true);
      return;
    }
    const ready = attachments.filter((a) => a.id);
    const sent = ready.length
      ? onSend(text, { imageIds: ready.map((a) => a.id!), imagePreviews: ready.map((a) => a.preview) })
      : onSend(text);
    if (sent === false) return;
    setValue("");
    setAttachments([]);
    setWaiting(false);
  };

  // A send that waited goes when the browser is back online (PRD p.34).
  const sendRef = useRef(send);
  useEffect(() => {
    sendRef.current = send;
  });
  useEffect(() => {
    if (!waiting) return;
    const flush = () => sendRef.current(true);
    window.addEventListener("online", flush);
    return () => window.removeEventListener("online", flush);
  }, [waiting]);

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      send();
    }
  };

  const pick = async (files: FileList | null) => {
    setImageError(null);
    if (!files || !onUpload) return;
    const room = MAX_CHAT_IMAGES - attachments.length;
    const chosen = Array.from(files);
    if (chosen.length > room) setImageError(`You can attach up to ${MAX_CHAT_IMAGES} images to a message.`);
    for (const file of chosen.slice(0, Math.max(room, 0))) {
      const problem = chatImageError(file);
      if (problem) {
        setImageError(problem);
        continue;
      }
      const key = `${file.name}-${file.size}-${Math.random()}`;
      const preview = URL.createObjectURL(file);
      setAttachments((prev) => [...prev, { key, preview, uploading: true }]);
      try {
        const img = await onUpload(file);
        setAttachments((prev) => prev.map((a) => (a.key === key ? { ...a, id: img.id, uploading: false } : a)));
      } catch (error) {
        setAttachments((prev) => prev.filter((a) => a.key !== key));
        setImageError(getErrorMessage(error, "The image could not be attached. Try again."));
      }
    }
  };

  return (
    <div className="border-t border-border px-[18px] pt-3 pb-2">
      {attachments.length > 0 && (
        <ul aria-label="Attached images" className="mx-auto mb-2 flex max-w-[820px] flex-wrap gap-2">
          {attachments.map((a, i) => (
            <li key={a.key} className="relative">
              {/* eslint-disable-next-line @next/next/no-img-element -- a blob: preview */}
              <img src={a.preview} alt={`Image ${i + 1} to send`} className={cn("size-16 rounded-md border border-border object-cover", a.uploading && "opacity-50")} />
              {a.uploading && <Loader2 aria-label="Uploading" className="absolute inset-0 m-auto size-4 animate-spin" />}
              <button
                type="button"
                aria-label={`Remove image ${i + 1}`}
                className="absolute -top-1.5 -right-1.5 rounded-full border border-border bg-card p-0.5"
                onClick={() => setAttachments((prev) => prev.filter((x) => x.key !== a.key))}
              >
                <X className="size-3" />
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="mx-auto flex max-w-[820px] items-end gap-2">
        {acceptsImages && onUpload && (
          <>
            <input
              ref={fileRef}
              type="file"
              accept="image/png,image/jpeg"
              multiple
              hidden
              aria-label="Attach images"
              onChange={(e) => { void pick(e.target.files); e.target.value = ""; }}
            />
            <Button
              size="icon-lg"
              variant="secondary"
              aria-label="Attach an image"
              title="Attach an image (PNG or JPG, up to 5 MB)"
              disabled={disabled || isStreaming || attachments.length >= MAX_CHAT_IMAGES}
              onClick={() => fileRef.current?.click()}
            >
              <ImagePlus />
            </Button>
          </>
        )}
        <textarea
          ref={textareaRef}
          value={value}
          onChange={(e) => { setValue(e.target.value); setWaiting(false); }}
          onKeyDown={handleKeyDown}
          placeholder="Type your answer. Enter to send, Shift+Enter for a new line."
          aria-label="Your message"
          aria-invalid={tooLong || undefined}
          disabled={disabled || isStreaming}
          rows={1}
          className="h-10 max-h-[160px] min-w-0 flex-1 resize-none overflow-y-auto rounded-md border border-input bg-card px-3 py-[9px] text-sm leading-5 text-foreground placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:bg-disabled disabled:text-disabled-foreground aria-invalid:border-destructive"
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
            onClick={() => send()}
            disabled={!value.trim() || disabled || tooLong || uploading}
            aria-label="Send message"
          >
            <Send />
          </Button>
        )}
      </div>
      <div className="mx-auto mt-1.5 flex max-w-[820px] flex-col gap-1">
        {counter && (
          <p className={cn("text-right font-mono text-2xs", tooLong ? "text-destructive" : "text-muted-foreground")} aria-live="polite">
            {counter}
            {tooLong && " · Messages can be up to 4,000 characters."}
          </p>
        )}
        {waiting && (
          <p role="status" className="text-xs text-muted-foreground">
            You are offline. Your message will be sent when you are back online.
          </p>
        )}
        {imageError && <p role="alert" className="text-xs text-destructive">{imageError}</p>}
        <p className="text-center text-2xs text-muted-foreground">
          Your tutor can make mistakes. Check important answers against your notes.
        </p>
      </div>
    </div>
  );
}
