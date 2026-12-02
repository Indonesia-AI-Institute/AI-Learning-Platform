import { BrandMark } from "@/components/brand/BrandMark";
import { cn } from "@/lib/utils";

interface AuthShellProps {
  children: React.ReactNode;
  /** The dark showcase panel on the right; it wraps below on narrow screens. */
  aside?: React.ReactNode;
  /** Center a single card (status, set password) instead of a full-width form. */
  centered?: boolean;
}

// The frame of every signed-out page: logo on top, the content in the
// middle, the credit at the bottom, and an optional showcase panel.
export function AuthShell({ children, aside, centered = false }: AuthShellProps) {
  return (
    <div className="flex min-h-screen flex-wrap bg-background">
      <div className="flex min-w-0 flex-[1_1_480px] flex-col justify-between gap-10 px-6 py-7 sm:px-[72px]">
        <BrandMark />
        <main
          className={cn(
            "my-auto w-full",
            centered ? "self-center" : "max-w-[560px] self-stretch"
          )}
        >
          {children}
        </main>
        <p className="text-xs text-muted-foreground">
          Built by the{" "}
          <a
            href="https://aiinstitute.id"
            target="_blank"
            rel="noopener"
            className="font-semibold text-primary underline"
          >
            Indonesia AI Institute
          </a>
        </p>
      </div>
      {aside && (
        <aside className="flex min-w-0 flex-[1.2_1_520px] flex-col justify-center gap-10 bg-showcase px-6 py-16 text-showcase-foreground sm:px-[72px]">
          {aside}
        </aside>
      )}
    </div>
  );
}

// The kicker, heading and paragraph at the top of a showcase panel.
export function ShowcaseIntro({
  kicker,
  title,
  children,
}: {
  kicker: string;
  title: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex flex-col gap-2.5">
      <p className="font-mono text-2xs tracking-[0.08em] text-showcase-muted uppercase">{kicker}</p>
      <h2 className="font-display text-[26px] leading-[1.1] font-semibold tracking-[-0.015em] text-balance text-showcase-foreground">
        {title}
      </h2>
      <p className="text-sm leading-[1.55] text-showcase-body">{children}</p>
    </div>
  );
}

// The round icon above a status or confirmation heading.
export function AuthIcon({
  className,
  children,
}: {
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div
      aria-hidden="true"
      className={cn(
        "flex size-16 shrink-0 items-center justify-center rounded-full bg-accent text-primary [&_svg]:size-[30px]",
        className
      )}
    >
      {children}
    </div>
  );
}
