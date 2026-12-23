"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ChatMessage } from "@/types/chat.types";
import { getApiUrl } from "@/lib/env";
import { TUTOR_FAILED, readEvents } from "@/lib/chatStream";

interface UseChatOptions {
  sessionId: string;
  initialMessages?: ChatMessage[];
  /**
   * Called when the server refuses the message (403): the chat takes no new
   * messages, because the task was completed or ended or the class ended,
   * even before the page knew it (PRD flow 5). The note says why.
   */
  onLocked?: (note: string) => void;
}

/** What a send carries besides its text (D-031 Q-1). */
export interface SendOptions {
  imageIds?: string[];
  /** Shown in the student's bubble until the history comes back. */
  imagePreviews?: string[];
}

/** The detail of a refused request, if the body has one. */
async function detailOf(response: Response): Promise<string | null> {
  try {
    const body = await response.json();
    return typeof body?.detail === "string" ? body.detail : null;
  } catch {
    return null;
  }
}

export function useChat({ sessionId, initialMessages = [], onLocked }: UseChatOptions) {
  const queryClient = useQueryClient();
  const [messages, setMessages] = useState<ChatMessage[]>(initialMessages);
  const [streamingContent, setStreamingContent] = useState<string>("");
  const [isStreaming, setIsStreaming] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // The last reply failed with the student's message stored: Retry asks
  // again (PRD p.25 "Failures", D-031 Q-3).
  const [canRetry, setCanRetry] = useState(false);
  // A send that never reached the server gives its text back to the
  // composer (PRD p.34: the message stays in the composer).
  const [restore, setRestore] = useState<{ text: string; at: number } | null>(null);
  const abortRef = useRef<AbortController | null>(null);
  const partialRef = useRef("");
  const onLockedRef = useRef(onLocked);

  useEffect(() => {
    onLockedRef.current = onLocked;
  }, [onLocked]);

  const refresh = useCallback(() => {
    queryClient.invalidateQueries({ queryKey: ["chatHistory", sessionId] });
    // The first message moves the task to In progress (SS-2).
    queryClient.invalidateQueries({ queryKey: ["session", sessionId] });
    queryClient.invalidateQueries({ queryKey: ["tasksByClass"] });
    queryClient.invalidateQueries({ queryKey: ["mySessions"] });
    // A task edited mid-chat: the panel shows the new instructions (PRD p.35).
    queryClient.invalidateQueries({ queryKey: ["task"] });
  }, [queryClient, sessionId]);

  /**
   * Streams one reply from path. The optimistic student message, if any,
   * is dropped when the server refused it before storing anything.
   */
  const stream = useCallback(
    async (path: string, body: unknown, optimistic: ChatMessage | null) => {
      setError(null);
      setCanRetry(false);
      setIsStreaming(true);
      setStreamingContent("");
      partialRef.current = "";
      abortRef.current?.abort();
      const controller = new AbortController();
      abortRef.current = controller;

      const dropOptimistic = () => {
        if (optimistic) setMessages((prev) => prev.filter((m) => m !== optimistic));
      };
      const finish = () => {
        setStreamingContent("");
        setIsStreaming(false);
      };

      let response: Response;
      try {
        response = await fetch(`${getApiUrl()}${path}`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          credentials: "include",
          body: body === undefined ? undefined : JSON.stringify(body),
          signal: controller.signal,
        });
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") return;
        // Nothing reached the server: the text goes back to the composer.
        dropOptimistic();
        if (optimistic) setRestore({ text: optimistic.content, at: Date.now() });
        setError(navigator.onLine === false ? "You are offline" : TUTOR_FAILED);
        finish();
        return;
      }

      if (response.status === 403) {
        // Refused (removed from the class, the task ended...): the server
        // stored nothing, so the bubble goes, but the text is kept for the
        // student to copy (PRD p.36, WP-13).
        const note = (await detailOf(response)) ?? TUTOR_FAILED;
        dropOptimistic();
        if (optimistic) setRestore({ text: optimistic.content, at: Date.now() });
        setError(note);
        finish();
        onLockedRef.current?.(note);
        return;
      }
      if (response.status === 502 || response.status === 504) {
        // The message is stored; the tutor failed before its first word.
        setError(TUTOR_FAILED);
        setCanRetry(true);
        finish();
        refresh();
        return;
      }
      if (!response.ok || !response.body) {
        // 400, 409, 422: refused, nothing stored.
        const detail = await detailOf(response);
        dropOptimistic();
        if (optimistic && response.status !== 409) setRestore({ text: optimistic.content, at: Date.now() });
        setError(detail ?? TUTOR_FAILED);
        finish();
        return;
      }

      let full = "";
      let sources: ChatMessage["sources"];
      let outcome: "done" | "error" | "broken" = "broken";
      try {
        for await (const ev of readEvents(response.body)) {
          if (ev.t !== undefined) {
            full += ev.t;
            partialRef.current = full;
            setStreamingContent(full);
          } else if (ev.sources) {
            sources = ev.sources;
          } else if (ev.done) {
            outcome = "done";
            break;
          } else if (ev.error) {
            outcome = "error";
            break;
          }
        }
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") return;
      }

      if (outcome === "done") {
        setMessages((prev) => [...prev, { role: "assistant", content: full, created_at: new Date().toISOString(), sources }]);
      } else {
        setError(TUTOR_FAILED);
        setCanRetry(true);
      }
      finish();
      refresh();
    },
    [refresh]
  );

  const sendMessage = useCallback(
    (content: string, opts: SendOptions = {}): boolean => {
      if (!content.trim() || isStreaming) return false;
      const userMessage: ChatMessage = {
        role: "user",
        content,
        created_at: new Date().toISOString(),
        images: opts.imagePreviews,
      };
      setMessages((prev) => [...prev, userMessage]);
      const body: Record<string, unknown> = { messages: [{ role: "user", content }] };
      if (opts.imageIds?.length) body.image_ids = opts.imageIds;
      void stream(`/chat/sessions/${sessionId}/stream`, body, userMessage);
      return true;
    },
    [isStreaming, sessionId, stream]
  );

  const retry = useCallback(() => {
    if (isStreaming) return;
    void stream(`/chat/sessions/${sessionId}/retry`, undefined, null);
  }, [isStreaming, sessionId, stream]);

  // Stop keeps what the tutor said so far (the server stores it as an
  // aborted reply, which later turns leave out).
  const stopStream = useCallback(() => {
    abortRef.current?.abort();
    const partial = partialRef.current;
    if (partial) {
      setMessages((prev) => [...prev, { role: "assistant", content: partial, created_at: new Date().toISOString(), stopped: true }]);
    }
    partialRef.current = "";
    setIsStreaming(false);
    setStreamingContent("");
  }, []);

  const resetMessages = useCallback((msgs: ChatMessage[]) => {
    setMessages(msgs);
  }, []);

  return {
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
  };
}
