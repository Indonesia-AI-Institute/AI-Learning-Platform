import * as React from "react"
import { cva, type VariantProps } from "class-variance-authority"

import { cn } from "@/lib/utils"

// Inline message: soft status color and a plain sentence.
const alertVariants = cva(
  "w-full rounded-md px-3 py-2.5 text-sm leading-normal font-medium",
  {
    variants: {
      variant: {
        success: "bg-success-soft text-success",
        warning: "bg-warning-soft text-warning",
        error: "bg-destructive-soft text-destructive",
        neutral: "bg-neutral-soft text-ink-subtle",
      },
    },
    defaultVariants: {
      variant: "neutral",
    },
  }
)

function Alert({
  className,
  variant = "neutral",
  ...props
}: React.ComponentProps<"div"> & VariantProps<typeof alertVariants>) {
  return (
    <div
      data-slot="alert"
      // Errors interrupt; everything else is announced politely.
      role={variant === "error" ? "alert" : "status"}
      className={cn(alertVariants({ variant }), className)}
      {...props}
    />
  )
}

export { Alert, alertVariants }
