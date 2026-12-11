"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ChatMessage } from "@/types/chat.types";
import { getApiUrl } from "@/lib/env";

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

const SEND_FAILED = "Failed to send message. Please try again.";

/** The detail of a refused send, if the body has one. */
async function refusalNote(response: Response): Promise<string | null> {
  try {
    const body = await response.json();
    return typeof body?.detail === "string" ? body.detail : null;
  } catch {
    return null;
  }
}

export function useChat({
  sessionId,
  initialMessages = [],
  onLocked,
}: UseChatOptions) {
  const queryClient = useQueryClient();
  const [messages, setMessages] = useState<ChatMessage[]>(initialMessages);
  const [streamingContent, setStreamingContent] = useState<string>("");
  const [isStreaming, setIsStreaming] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const abortRef = useRef<AbortController | null>(null);
  const onLockedRef = useRef(onLocked);

  useEffect(() => {
    onLockedRef.current = onLocked;
  }, [onLocked]);

  const sendMessage = useCallback(
    async (content: string) => {
      if (!content.trim() || isStreaming) return;

      setError(null);

      const userMessage: ChatMessage = {
        role: "user",
        content,
        created_at: new Date().toISOString(),
      };
      setMessages((prev) => [...prev, userMessage]);
      setIsStreaming(true);
      setStreamingContent("");

      if (abortRef.current) abortRef.current.abort();
      abortRef.current = new AbortController();

      try {
        const response = await fetch(
          `${getApiUrl()}/chat/sessions/${sessionId}/stream`,
          {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            credentials: "include",
            body: JSON.stringify({
              messages: [{ role: "user", content }],
            }),
            signal: abortRef.current.signal,
          }
        );

        if (response.status === 403) {
          // Refused: the server stored nothing, so the message goes too.
          const note = (await refusalNote(response)) ?? SEND_FAILED;
          setMessages((prev) => prev.filter((m) => m !== userMessage));
          setError(note);
          setIsStreaming(false);
          onLockedRef.current?.(note);
          return;
        }
        if (!response.ok) {
          throw new Error(`Stream error: ${response.status}`);
        }

        const reader = response.body?.getReader();
        const decoder = new TextDecoder();
        if (!reader) throw new Error("No response body");

        let fullContent = "";
        let buffer = "";

        while (true) {
          const { done, value } = await reader.read();
          if (done) break;

          buffer += decoder.decode(value, { stream: true });
          const lines = buffer.split("\n");
          buffer = lines.pop() ?? "";

          for (const line of lines) {
            if (!line.startsWith("data: ")) continue;
            const data = line.slice(6).trim();

            if (data === "[DONE]") {
              setMessages((prev) => [
                ...prev,
                {
                  role: "assistant",
                  content: fullContent,
                  created_at: new Date().toISOString(),
                },
              ]);
              setStreamingContent("");
              setIsStreaming(false);
              queryClient.invalidateQueries({
                queryKey: ["chatHistory", sessionId],
              });
              // The first message moves the task to In progress (SS-2).
              queryClient.invalidateQueries({ queryKey: ["session", sessionId] });
              queryClient.invalidateQueries({ queryKey: ["tasksByClass"] });
              return;
            }

            fullContent += data;
            setStreamingContent(fullContent);
          }
        }
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") return;
        setError(SEND_FAILED);
        setIsStreaming(false);
        setStreamingContent("");
      }
    },
    [sessionId, isStreaming, queryClient]
  );

  const stopStream = useCallback(() => {
    abortRef.current?.abort();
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
    sendMessage,
    stopStream,
    resetMessages,
  };
}