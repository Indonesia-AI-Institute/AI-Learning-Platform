import { ExternalLink } from "lucide-react";

import type { WebSource } from "@/types/chat.types";

/** The page's host, or null for anything but an http(s) link. */
export function sourceHost(url: string): string | null {
  try {
    const u = new URL(url);
    return u.protocol === "http:" || u.protocol === "https:" ? u.hostname.replace(/^www\./, "") : null;
  } catch {
    return null;
  }
}

/** Under a tutor reply that used the web (D-035): each source opens in a new tab. */
export function ChatSources({ sources }: { sources?: WebSource[] }) {
  const shown = (sources ?? []).flatMap((s) => {
    const host = sourceHost(s.url);
    return host ? [{ ...s, host }] : [];
  });
  if (shown.length === 0) return null;
  return (
    <nav aria-label="Sources" className="flex flex-col gap-1 border-t border-border pt-1.5 mt-1.5">
      <span className="text-2xs font-semibold text-ink-subtle">Sources</span>
      <ol className="flex flex-col gap-0.5">
        {shown.map((s) => (
          <li key={s.url} className="min-w-0 text-xs">
            <a
              href={s.url}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex max-w-full items-baseline gap-1 text-primary hover:underline"
            >
              <span className="truncate">{s.title || s.host}</span>
              <span className="shrink-0 text-2xs text-muted-foreground">{s.host}</span>
              <ExternalLink className="size-3 shrink-0 self-center" aria-hidden />
            </a>
          </li>
        ))}
      </ol>
    </nav>
  );
}
