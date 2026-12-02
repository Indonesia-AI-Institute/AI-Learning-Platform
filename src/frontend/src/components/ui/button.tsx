import * as React from "react"
import { cva, type VariantProps } from "class-variance-authority"
import { Slot } from "radix-ui"

import { cn } from "@/lib/utils"

const secondary =
  "border-input bg-card text-foreground hover:bg-muted disabled:border-border disabled:bg-disabled disabled:text-disabled-foreground"

// Variant names follow the design system's Components reference. Use the
// filled `default` (Primary) once per view; everything else is secondary or
// soft. `destructive-solid` belongs only inside a confirmation dialog.
const buttonVariants = cva(
  "group/button inline-flex shrink-0 items-center justify-center gap-1.5 rounded-md border border-transparent text-sm font-semibold whitespace-nowrap transition-colors select-none disabled:pointer-events-none [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
  {
    variants: {
      variant: {
        default:
          "border-primary bg-primary text-primary-foreground hover:border-primary-hover hover:bg-primary-hover disabled:border-primary-disabled disabled:bg-primary-disabled",
        secondary,
        // Alias kept for shadcn-generated components; app code uses `secondary`.
        outline: secondary,
        soft: "border-accent bg-accent text-accent-foreground hover:border-accent-strong hover:bg-accent-strong disabled:opacity-50",
        destructive:
          "border-destructive-soft bg-destructive-soft text-destructive hover:brightness-95 disabled:opacity-50",
        "destructive-solid":
          "border-destructive bg-destructive text-destructive-foreground hover:brightness-90 disabled:opacity-50",
        ghost:
          "text-nav hover:bg-muted hover:text-foreground disabled:opacity-50",
        link: "text-primary underline-offset-4 hover:underline disabled:opacity-50",
      },
      size: {
        // 34 on forms and toolbars, 30 inside table rows, 40 beside the chat input
        default: "h-[34px] px-3.5",
        xs: "h-6 gap-1 rounded-sm px-2 text-xs [&_svg:not([class*='size-'])]:size-3.5",
        sm: "h-[30px] px-3",
        lg: "h-10 px-4",
        icon: "size-[34px]",
        "icon-xs": "size-6 rounded-sm [&_svg:not([class*='size-'])]:size-3.5",
        "icon-sm": "size-[30px]",
        "icon-lg": "size-10",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  }
)

function Button({
  className,
  variant = "default",
  size = "default",
  asChild = false,
  ...props
}: React.ComponentProps<"button"> &
  VariantProps<typeof buttonVariants> & {
    asChild?: boolean
  }) {
  const Comp = asChild ? Slot.Root : "button"

  return (
    <Comp
      data-slot="button"
      data-variant={variant}
      data-size={size}
      className={cn(buttonVariants({ variant, size, className }))}
      {...props}
    />
  )
}

export { Button, buttonVariants }
