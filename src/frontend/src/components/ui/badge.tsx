import * as React from "react"
import { cva, type VariantProps } from "class-variance-authority"

import { cn } from "@/lib/utils"

// Status chip: a pill whose text always names the state. Color alone is
// never the signal, so `children` is required.
const badgeVariants = cva(
  "inline-flex shrink-0 items-center gap-1.5 rounded-full px-2 py-[3px] text-xs leading-normal font-semibold whitespace-nowrap",
  {
    variants: {
      variant: {
        success: "bg-success-soft text-success",
        error: "bg-destructive-soft text-destructive",
        warning: "bg-warning-soft text-warning",
        neutral: "bg-neutral-soft text-ink-subtle",
        accent: "bg-accent text-accent-foreground",
      },
    },
    defaultVariants: {
      variant: "neutral",
    },
  }
)

const dotColor = {
  success: "bg-success-dot",
  error: "bg-destructive-dot",
  warning: "bg-warning-dot",
  neutral: "bg-muted-foreground",
  accent: "bg-primary",
} as const

function Badge({
  className,
  variant = "neutral",
  dot = false,
  children,
  ...props
}: React.ComponentProps<"span"> &
  VariantProps<typeof badgeVariants> & {
    dot?: boolean
    children: React.ReactNode
  }) {
  return (
    <span
      data-slot="badge"
      data-variant={variant}
      className={cn(badgeVariants({ variant }), className)}
      {...props}
    >
      {dot && (
        <span
          aria-hidden="true"
          className={cn("size-2 rounded-full", dotColor[variant ?? "neutral"])}
        />
      )}
      {children}
    </span>
  )
}

// Mono identifier shown after a title, e.g. "CRS-0001".
function IdTag({ className, ...props }: React.ComponentProps<"span">) {
  return (
    <span
      data-slot="id-tag"
      className={cn(
        "inline-flex shrink-0 rounded-sm bg-neutral-soft px-2 py-0.5 font-mono text-2xs text-ink-subtle",
        className
      )}
      {...props}
    />
  )
}

// Count in nav items and tabs. `solid` draws attention (e.g. items waiting
// on the user); `neutral` is a plain tally.
const countBadgeVariants = cva(
  "inline-flex min-w-[22px] shrink-0 justify-center rounded-full px-[7px] py-px text-2xs font-bold",
  {
    variants: {
      variant: {
        solid: "bg-primary text-primary-foreground",
        neutral: "bg-neutral-soft text-ink-subtle",
        accent: "bg-accent text-accent-foreground",
      },
    },
    defaultVariants: {
      variant: "neutral",
    },
  }
)

function CountBadge({
  className,
  variant,
  ...props
}: React.ComponentProps<"span"> & VariantProps<typeof countBadgeVariants>) {
  return (
    <span
      data-slot="count-badge"
      className={cn(countBadgeVariants({ variant }), className)}
      {...props}
    />
  )
}

export { Badge, badgeVariants, IdTag, CountBadge, countBadgeVariants }
