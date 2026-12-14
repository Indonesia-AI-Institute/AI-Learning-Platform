"use client";

import { Fragment, type ReactNode } from "react";
import { ImageOff } from "lucide-react";

import { useLiteracyImage, useTaskImage } from "@/hooks/useTaskImage";
import { cn } from "@/lib/utils";
import { parseInstructions, type RichNode, type RichVariant } from "@/lib/richText";

function TaskImage({ id, alt }: { id: string; alt: string }) {
  return <Picture alt={alt} {...useTaskImage(id)} />;
}

function LiteracyImage({ id, alt }: { id: string; alt: string }) {
  return <Picture alt={alt} {...useLiteracyImage(id)} />;
}

function Picture({ alt, url, failed }: { alt: string; url: string | null; failed: boolean }) {
  if (failed) {
    return (
      <span className="inline-flex items-center gap-1.5 rounded-md bg-neutral-soft px-2 py-1 text-xs text-ink-subtle">
        <ImageOff className="size-3.5" aria-hidden />
        Image could not be loaded
      </span>
    );
  }
  if (!url) return <span className="block h-32 w-full max-w-md animate-pulse rounded-md bg-muted" aria-label="Loading image" />;
  // A blob: URL from the session-authenticated fetch; next/image cannot
  // optimise those, so a plain img is right here.
  // eslint-disable-next-line @next/next/no-img-element
  return <img src={url} alt={alt} className="max-h-[420px] max-w-full rounded-md border border-border" />;
}

const STYLE: Record<string, string> = {
  p: "my-2 first:mt-0 last:mb-0",
  h2: "mt-4 mb-2 font-display text-lg font-semibold text-foreground first:mt-0",
  h3: "mt-3 mb-1.5 font-display text-base font-semibold text-foreground first:mt-0",
  h4: "mt-3 mb-1 text-sm font-semibold text-foreground first:mt-0",
  ul: "my-2 list-disc space-y-1 pl-5",
  ol: "my-2 list-decimal space-y-1 pl-5",
  figure: "my-3 flex flex-col items-start gap-1.5",
  figcaption: "text-xs text-ink-subtle",
  a: "font-medium text-primary underline underline-offset-2",
  blockquote: "my-3 border-l-[3px] border-primary/40 bg-muted/50 py-2 pr-3 pl-4 italic",
  table: "my-3 w-full border-collapse text-left text-sm",
  th: "border border-border bg-muted px-2.5 py-1.5 font-semibold text-foreground",
  td: "border border-border px-2.5 py-1.5 align-top",
};

function render(nodes: RichNode[], variant: RichVariant): ReactNode[] {
  return nodes.map((n, i) => {
    if (n.kind === "text") return <Fragment key={i}>{n.text}</Fragment>;
    if (n.kind === "image") {
      return variant === "literacy" ? <LiteracyImage key={i} id={n.id} alt={n.alt} /> : <TaskImage key={i} id={n.id} alt={n.alt} />;
    }
    const children = render(n.children, variant);
    switch (n.tag) {
      case "br":
        return <br key={i} />;
      case "a":
        return (
          <a key={i} href={n.href} target="_blank" rel="noreferrer noopener" className={STYLE.a}>
            {children}
          </a>
        );
      case "strong":
      case "b":
        return <strong key={i}>{children}</strong>;
      case "em":
      case "i":
        return <em key={i}>{children}</em>;
      case "table":
        // A wide table scrolls inside the text, not the page.
        return (
          <div key={i} className="max-w-full overflow-x-auto">
            <table className={STYLE.table}>{children}</table>
          </div>
        );
      default: {
        const Tag = n.tag;
        return (
          <Tag key={i} className={STYLE[n.tag]}>
            {children}
          </Tag>
        );
      }
    }
  });
}

/** A task's instructions, rendered from the stored HTML through the
 *  allowlist (D-009): paragraphs, headings, bold, italic, lists, links and
 *  images with captions (PRD S-10). With variant "literacy", a literacy
 *  question's text (D-026), which may also hold quotes and tables. */
export function RichText({ html, className, variant = "task" }: {
  html: string | null | undefined;
  className?: string;
  variant?: RichVariant;
}) {
  const nodes = parseInstructions(html, variant);
  if (nodes.length === 0) return null;
  return <div className={cn("text-sm leading-relaxed text-ink-body", className)}>{render(nodes, variant)}</div>;
}
