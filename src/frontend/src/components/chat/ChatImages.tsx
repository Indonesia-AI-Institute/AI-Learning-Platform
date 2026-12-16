"use client";

import { ImageOff } from "lucide-react";
import { useChatImage } from "@/hooks/useChatImage";

function ChatImage({ src, index }: { src: string; index: number }) {
  const { url, failed } = useChatImage(src);
  if (failed) {
    return (
      <span className="flex size-24 items-center justify-center rounded-md border border-border bg-muted text-muted-foreground" title="The image could not be loaded">
        <ImageOff className="size-4" />
      </span>
    );
  }
  if (!url) return <span className="size-24 animate-pulse rounded-md bg-muted" />;
  return (
    <a href={url} target="_blank" rel="noopener noreferrer">
      {/* eslint-disable-next-line @next/next/no-img-element -- a blob: URL, which next/image cannot load */}
      <img src={url} alt={`Attached image ${index + 1}`} className="max-h-48 max-w-[240px] rounded-md border border-border object-cover" />
    </a>
  );
}

/** The student's images on a message (PRD p.24, D-031 Q-1). */
export function ChatImages({ images }: { images?: string[] }) {
  if (!images?.length) return null;
  return (
    <div className="flex flex-wrap justify-end gap-1.5">
      {images.map((src, i) => <ChatImage key={src} src={src} index={i} />)}
    </div>
  );
}
