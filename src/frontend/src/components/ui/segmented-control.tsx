"use client"

import * as React from "react"

import { cn } from "@/lib/utils"

interface SegmentedControlProps<T extends string> {
  value: T
  onValueChange: (value: T) => void
  options: readonly { value: T; label: string }[]
  /** id of the visible label naming the group. */
  labelledBy?: string
  size?: "default" | "sm"
  /** Shows the choice but does not let it change (e.g. fixed once saved). */
  disabled?: boolean
  className?: string
}

// A row of toggle buttons where exactly one is on: a choice between a few
// options that changes the rest of the form (I am a teacher / a student).
// The pressed button is filled, never only recolored.
function SegmentedControl<T extends string>({
  value,
  onValueChange,
  options,
  labelledBy,
  size = "default",
  disabled = false,
  className,
}: SegmentedControlProps<T>) {
  return (
    <div
      role="group"
      aria-labelledby={labelledBy}
      data-slot="segmented-control"
      className={cn(
        "flex gap-1 rounded-md border border-border bg-segment p-[3px]",
        className
      )}
    >
      {options.map((option) => {
        const pressed = option.value === value
        return (
          <button
            key={option.value}
            type="button"
            aria-pressed={pressed}
            disabled={disabled}
            onClick={() => onValueChange(option.value)}
            className={cn(
              "flex-1 rounded-[9px] text-sm font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-60",
              size === "sm" ? "h-8" : "h-[34px]",
              pressed
                ? "bg-primary text-primary-foreground"
                : "text-ink-body hover:bg-card"
            )}
          >
            {option.label}
          </button>
        )
      })}
    </div>
  )
}

export { SegmentedControl }
export type { SegmentedControlProps }
