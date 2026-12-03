import * as React from "react"

import { cn } from "@/lib/utils"

// A centered, muted sentence that sits where the content would have been.
// Pass `bordered={false}` when it already sits inside a card.
function EmptyState({
  className,
  bordered = true,
  action,
  children,
  ...props
}: React.ComponentProps<"div"> & {
  bordered?: boolean
  action?: React.ReactNode
}) {
  return (
    <div
      data-slot="empty-state"
      className={cn(
        "flex flex-col items-center gap-3 px-4 py-7 text-center text-sm text-muted-foreground",
        bordered && "rounded-lg border border-border bg-card",
        className
      )}
      {...props}
    >
      <p>{children}</p>
      {action}
    </div>
  )
}

export { EmptyState }
