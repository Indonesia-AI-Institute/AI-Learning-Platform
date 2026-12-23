import type { WebSource } from "@/types/chat.types";
/** Shown when the tutor could not reply (PRD p.25 "Failures", p.34). */
export const TUTOR_FAILED = "The tutor could not reply. Try again.";

/** The longest student message (PRD p.24 "Message length"). */
export const MAX_MESSAGE_CHARS = 4000;
/** The composer shows its counter from here on. */
export const COUNTER_FROM = 3600;

/** Images a student may attach (PRD p.24, D-031 Q-1). */
export const MAX_CHAT_IMAGES = 3;
export const MAX_CHAT_IMAGE_BYTES = 5 * 1024 * 1024;
export const CHAT_IMAGE_TYPES = ["image/png", "image/jpeg"];
export const CHAT_IMAGE_SIZE_ERROR = "Images must be 5 MB or smaller.";
export const CHAT_IMAGE_TYPE_ERROR = "Images must be PNG or JPG.";

/** Why a picked file cannot be attached, or null. */
export function chatImageError(file: Pick<File, "type" | "size">): string | null {
  if (!CHAT_IMAGE_TYPES.includes(file.type)) return CHAT_IMAGE_TYPE_ERROR;
  if (file.size > MAX_CHAT_IMAGE_BYTES) return CHAT_IMAGE_SIZE_ERROR;
  return null;
}

/** Characters as the API counts them (code points, not UTF-16 units). */
export function messageLength(text: string): number {
  return Array.from(text.trim()).length;
}

/** "3,812 / 4,000" once the message nears the limit, else null. */
export function counterText(text: string): string | null {
  const n = messageLength(text);
  if (n < COUNTER_FROM) return null;
  return `${n.toLocaleString("en-US")} / ${MAX_MESSAGE_CHARS.toLocaleString("en-US")}`;
}

/** One event of a reply stream: a token, the end, or a failure. */
export interface StreamEvent {
  t?: string;
  /** The reply's web sources, sent just before done (D-035). */
  sources?: WebSource[];
  done?: boolean;
  error?: string;
}

/**
 * The events of a reply stream: each `data:` line is one JSON event, so a
 * token's spaces and newlines arrive intact (the API's `sse`). A line that
 * is not JSON is skipped.
 */
export async function* readEvents(body: ReadableStream<Uint8Array>): AsyncGenerator<StreamEvent> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });
      const lines = buffer.split("\n");
      buffer = lines.pop() ?? "";
      for (const line of lines) {
        if (!line.startsWith("data:")) continue;
        try {
          yield JSON.parse(line.slice(5).trim()) as StreamEvent;
        } catch {
          // A malformed line is not worth failing the reply for.
        }
      }
    }
  } finally {
    reader.releaseLock();
  }
}

/**
 * Models write maths as \( … \) and \[ … \] as often as $ … $ and $$ … $$;
 * remark-math reads only the dollar forms. Code spans and blocks are left
 * alone.
 */
export function normalizeMaths(markdown: string): string {
  return markdown
    .split(/(```[\s\S]*?```|`[^`\n]*`)/g)
    .map((part, i) =>
      i % 2 === 1
        ? part
        : part
            .replace(/\\\[([\s\S]+?)\\\]/g, (_, m: string) => `$$${m}$$`)
            .replace(/\\\(([\s\S]+?)\\\)/g, (_, m: string) => `$${m}$`)
            // A line that is only $$ … $$ is a display equation. Written one
            // after another without blank lines, remark-math reads them as
            // inline maths in one paragraph and runs them together, so each
            // becomes its own block.
            .replace(/^([ \t]*)\$\$(?!\$)(.+?)\$\$[ \t]*$/gm, (_, indent: string, m: string) =>
              `\n${indent}$$\n${indent}${m.trim()}\n${indent}$$\n`)
    )
    .join("");
}
