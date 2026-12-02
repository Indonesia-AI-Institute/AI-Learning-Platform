export type PageItem = number | "ellipsis-start" | "ellipsis-end";

export function getTotalPages(total: number, pageSize: number): number {
  if (pageSize <= 0) return 1;
  return Math.max(1, Math.ceil(total / pageSize));
}

/** 1-based, inclusive range of the items shown on `page`; 0–0 when empty. */
export function getPageRange(
  page: number,
  pageSize: number,
  total: number
): { start: number; end: number } {
  if (total <= 0 || pageSize <= 0) return { start: 0, end: 0 };
  const current = clamp(page, 1, getTotalPages(total, pageSize));
  return {
    start: (current - 1) * pageSize + 1,
    end: Math.min(current * pageSize, total),
  };
}

const MAX_SLOTS = 7;

/**
 * Page buttons to render: every page when there are at most 7, otherwise
 * exactly 7 slots (first, last, the current page and its neighbours, and an
 * ellipsis for each skipped run), so the control doesn't change width as the
 * user pages through.
 */
export function getPageItems(page: number, totalPages: number): PageItem[] {
  if (totalPages <= MAX_SLOTS) return range(1, totalPages);

  const current = clamp(page, 1, totalPages);

  if (current <= 4) {
    return [...range(1, 5), "ellipsis-end", totalPages];
  }
  if (current >= totalPages - 3) {
    return [1, "ellipsis-start", ...range(totalPages - 4, totalPages)];
  }
  return [
    1,
    "ellipsis-start",
    current - 1,
    current,
    current + 1,
    "ellipsis-end",
    totalPages,
  ];
}

function range(from: number, to: number): number[] {
  return Array.from({ length: to - from + 1 }, (_, i) => from + i);
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(Math.max(value, min), max);
}
