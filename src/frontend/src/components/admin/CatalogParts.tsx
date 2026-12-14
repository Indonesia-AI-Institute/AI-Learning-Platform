"use client";

import { useState } from "react";
import Link from "next/link";
import { ChevronLeft, RotateCcw, Search } from "lucide-react";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { getErrorMessage } from "@/lib/errors";
import { ICAP_LEVELS } from "@/lib/catalog";
import { cn } from "@/lib/utils";
import type { IcapShares } from "@/types/catalog.types";

// Pieces shared by the admin classes screens.

/**
 * Search that runs on Enter or Search, not on every keystroke, as the
 * designs have it. Reset clears both the box and the applied search.
 */
export function SearchBar({
  label, placeholder, applied, onSearch, children, className,
}: {
  label: string;
  placeholder: string;
  applied: string;
  onSearch: (term: string) => void;
  /** Extra controls after Reset, e.g. filter chips. */
  children?: React.ReactNode;
  className?: string;
}) {
  const [draft, setDraft] = useState(applied);
  // Follow a search the screen clears or sets itself (adjusting state
  // during render, as React recommends over an effect).
  const [seen, setSeen] = useState(applied);
  if (applied !== seen) {
    setSeen(applied);
    setDraft(applied);
  }
  return (
    <form
      role="search"
      className={cn("flex flex-wrap items-center gap-2", className)}
      onSubmit={(e) => { e.preventDefault(); onSearch(draft); }}
    >
      <Input
        aria-label={label}
        placeholder={placeholder}
        className="min-w-[220px] flex-1"
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
      />
      <Button type="submit"><Search />Search</Button>
      <Button
        type="button"
        variant="secondary"
        onClick={() => { setDraft(""); onSearch(""); }}
      >
        <RotateCcw />Reset
      </Button>
      {children}
    </form>
  );
}

/**
 * A delete or removal that asks for a word typed back: the item's ID for
 * whole classes, "confirm" for the things inside them.
 */
export function TypeToConfirmDialog({
  open, onOpenChange, title, description, word, confirmLabel, onConfirm, pending, error, blockedReason, boxed = false, width = "max-w-[480px]",
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: React.ReactNode;
  word: string;
  confirmLabel: string;
  onConfirm: () => void;
  pending: boolean;
  error: unknown;
  /** Shown instead of the confirmation when the action is not allowed now. */
  blockedReason?: string | null;
  /** The description as the designs' red warning box (whole classes, students). */
  boxed?: boolean;
  /** The design's width, as a Tailwind max-w class. */
  width?: string;
}) {
  const [typed, setTyped] = useState("");
  const matches = typed.trim().toLowerCase() === word.toLowerCase();
  const close = (next: boolean) => {
    if (!next) setTyped("");
    onOpenChange(next);
  };
  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className={cn(width, "p-5")}>
        <form
          className="flex flex-col gap-3.5"
          onSubmit={(e) => {
            e.preventDefault();
            if (matches && !blockedReason) onConfirm();
          }}
        >
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription asChild>
              <div className={cn(boxed && "rounded-lg bg-destructive-soft px-2.5 py-2 text-sm leading-normal text-destructive")}>
                {description}
              </div>
            </DialogDescription>
          </DialogHeader>
          {blockedReason ? (
            <Alert variant="warning">{blockedReason}</Alert>
          ) : (
            <div className="space-y-1.5">
              <Label htmlFor="type-to-confirm">
                Type <span className="rounded bg-neutral-soft px-1.5 py-px font-mono">{word}</span> to confirm
              </Label>
              <Input id="type-to-confirm" autoComplete="off" placeholder={word} className="font-mono" value={typed} onChange={(e) => setTyped(e.target.value)} />
            </div>
          )}
          {error ? <Alert variant="error">{getErrorMessage(error, "That did not work. Please try again.")}</Alert> : null}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="secondary" onClick={() => close(false)}>
              {blockedReason ? "Close" : "Cancel"}
            </Button>
            {!blockedReason && (
              <Button type="submit" variant="destructive-solid" disabled={!matches || pending}>
                {pending ? "Working..." : confirmLabel}
              </Button>
            )}
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/** A row of numbers on a card: "8 tasks · 6 materials · ...". */
export function StatStrip({ items }: { items: { value: React.ReactNode; label: string; accent?: boolean }[] }) {
  return (
    <dl className="grid gap-2 rounded-lg bg-muted/60 px-3 py-2.5" style={{ gridTemplateColumns: `repeat(${items.length}, minmax(0, 1fr))` }}>
      {items.map((i) => (
        <div key={i.label} className="min-w-0">
          <dd className={cn("font-display text-lg leading-tight font-bold", i.accent ? "text-primary" : "text-foreground")}>
            {i.value}
          </dd>
          <dt className="truncate text-2xs text-ink-subtle">{i.label}</dt>
        </div>
      ))}
    </dl>
  );
}

export function BackLink({ href, children }: { href: string; children: React.ReactNode }) {
  return (
    <Link href={href} className="inline-flex items-center gap-1 text-sm font-medium text-ink-body hover:text-primary">
      <ChevronLeft className="size-4" aria-hidden />
      {children}
    </Link>
  );
}

export function Initial({ name, className }: { name: string; className?: string }) {
  return (
    <span
      aria-hidden
      className={cn(
        "flex size-6 shrink-0 items-center justify-center rounded-full bg-accent text-2xs font-semibold text-accent-foreground",
        className
      )}
    >
      {name.charAt(0).toUpperCase()}
    </span>
  );
}

export function IcapLegend() {
  return (
    <ul className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-ink-subtle" aria-label="ICAP levels">
      {ICAP_LEVELS.map((l) => (
        <li key={l.key} className="flex items-center gap-1.5">
          <span aria-hidden className={cn("size-2.5 rounded-[2px]", l.bar)} />
          {l.letter} = {l.name}
        </li>
      ))}
    </ul>
  );
}

/**
 * Four small bars, one per ICAP level. With no shares (nothing classifies
 * ICAP yet) the bars are empty and the cell says so, rather than showing
 * zeros that would read as a measured result.
 */
export function IcapMeter({ shares, emptyLabel = "Not enough data" }: { shares: IcapShares | null; emptyLabel?: string }) {
  if (!shares) {
    return (
      <div className="flex min-w-[200px] flex-col gap-1" title="ICAP classification is not available yet.">
        <div className="grid grid-cols-4 gap-1.5" aria-hidden>
          {ICAP_LEVELS.map((l) => <span key={l.key} className="h-1 rounded-full bg-neutral-soft" />)}
        </div>
        <span className="text-2xs text-ink-subtle">{emptyLabel}</span>
      </div>
    );
  }
  return (
    <div className="grid min-w-[200px] grid-cols-4 gap-1.5">
      {ICAP_LEVELS.map((l) => {
        const pct = Math.round(shares[l.key] * 100);
        return (
          <div key={l.key} className="flex flex-col gap-0.5">
            <span className="h-1 overflow-hidden rounded-full bg-neutral-soft">
              <span className={cn("block h-full", l.bar)} style={{ width: `${pct}%` }} />
            </span>
            <span className="text-2xs text-ink-subtle">{l.letter}-{pct}%</span>
          </div>
        );
      })}
    </div>
  );
}

export const TEXTAREA =
  "w-full min-w-0 resize-y rounded-md border border-input bg-card px-3 py-2 text-sm leading-relaxed text-foreground transition-colors placeholder:text-muted-foreground aria-invalid:border-destructive-dot";

export const SELECT =
  "h-[34px] w-full min-w-0 rounded-md border border-input bg-card px-2.5 text-sm text-foreground aria-invalid:border-destructive-dot";
