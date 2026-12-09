"use client"

import * as React from "react"
import { ChevronLeft, ChevronRight } from "lucide-react"

import { cn } from "@/lib/utils"
import { getPageItems, getPageRange, getTotalPages } from "@/lib/pagination"

const pageButtonClass =
  "inline-flex h-8 min-w-8 items-center justify-center rounded-md border border-border bg-card px-1.5 text-sm font-semibold text-foreground transition-colors hover:bg-muted disabled:pointer-events-none disabled:text-disabled-foreground aria-[current=page]:border-primary aria-[current=page]:bg-primary aria-[current=page]:text-primary-foreground"

interface PaginationProps {
  /** 1-based current page. */
  page: number
  pageSize: number
  total: number
  onPageChange: (page: number) => void
  /** Shows the "Items per page" select when provided. */
  onPageSizeChange?: (pageSize: number) => void
  pageSizeOptions?: number[]
  /** Names what is counted ("classes"): "Showing 1–12 of 16 classes". */
  noun?: string
  className?: string
}

// Range text, items per page and page buttons. Render it below the table's
// scrolling card, not inside it, so it stays in place while rows scroll.
function Pagination({
  page,
  pageSize,
  total,
  onPageChange,
  onPageSizeChange,
  pageSizeOptions = [5, 10, 20, 50],
  noun,
  className,
}: PaginationProps) {
  const totalPages = getTotalPages(total, pageSize)
  const { start, end } = getPageRange(page, pageSize, total)
  const items = getPageItems(page, totalPages)
  const sizeSelectId = React.useId()

  return (
    <nav
      aria-label="Pagination"
      data-slot="pagination"
      className={cn(
        "flex flex-wrap items-center justify-between gap-2 text-sm",
        className
      )}
    >
      <p className="text-muted-foreground">
        {noun
          ? total === 0 ? `0 ${noun}` : `Showing ${start}–${end} of ${total} ${noun}`
          : total === 0 ? "No results" : `Showing ${start} to ${end} of ${total}`}
      </p>

      <div className="flex items-center gap-3.5">
        {onPageSizeChange && (
          <span className="inline-flex items-center gap-1.5">
            <label htmlFor={sizeSelectId} className="text-muted-foreground">
              Items per page
            </label>
            <select
              id={sizeSelectId}
              value={pageSize}
              onChange={(e) => onPageSizeChange(Number(e.target.value))}
              className="h-8 rounded-md border border-input bg-card px-2 text-sm font-semibold text-foreground"
            >
              {pageSizeOptions.map((size) => (
                <option key={size} value={size}>
                  {size}
                </option>
              ))}
            </select>
          </span>
        )}

        <div className="flex gap-1">
          <button
            type="button"
            aria-label="Previous page"
            className={pageButtonClass}
            disabled={page <= 1}
            onClick={() => onPageChange(page - 1)}
          >
            <ChevronLeft className="size-4" />
          </button>

          {items.map((item) =>
            typeof item === "number" ? (
              <button
                key={item}
                type="button"
                aria-label={`Page ${item}`}
                aria-current={item === page ? "page" : undefined}
                className={pageButtonClass}
                onClick={() => onPageChange(item)}
              >
                {item}
              </button>
            ) : (
              <span
                key={item}
                aria-hidden="true"
                className="inline-flex h-8 min-w-8 items-center justify-center text-muted-foreground"
              >
                …
              </span>
            )
          )}

          <button
            type="button"
            aria-label="Next page"
            className={pageButtonClass}
            disabled={page >= totalPages}
            onClick={() => onPageChange(page + 1)}
          >
            <ChevronRight className="size-4" />
          </button>
        </div>
      </div>
    </nav>
  )
}

export { Pagination }
export type { PaginationProps }
