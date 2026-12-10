import { describe, it, expect } from "bun:test";
import { getPageItems, getPageRange, getTotalPages } from "@/lib/pagination";

// Partial pages round up; there is always at least one page.
describe("getTotalPages", () => {
  const cases: { name: string; items: number; size: number; want: number }[] = [
    { name: "partial page rounds up", items: 8, size: 5, want: 2 },
    { name: "exact pages", items: 10, size: 5, want: 2 },
    { name: "one over", items: 11, size: 5, want: 3 },
    { name: "no items", items: 0, size: 5, want: 1 },
    { name: "non-positive page size", items: 8, size: 0, want: 1 },
  ];
  for (const c of cases) {
    it(c.name, () => expect(getTotalPages(c.items, c.size)).toBe(c.want));
  }
});

// The 1-based inclusive range of the current page, clamped to the last.
describe("getPageRange", () => {
  const cases: { name: string; page: number; size: number; total: number; want: { start: number; end: number } }[] = [
    { name: "first page", page: 1, size: 5, total: 8, want: { start: 1, end: 5 } },
    { name: "last, partial page", page: 2, size: 5, total: 8, want: { start: 6, end: 8 } },
    { name: "no items", page: 1, size: 5, total: 0, want: { start: 0, end: 0 } },
    { name: "past the end clamps", page: 9, size: 5, total: 8, want: { start: 6, end: 8 } },
  ];
  for (const c of cases) {
    it(c.name, () => expect(getPageRange(c.page, c.size, c.total)).toEqual(c.want));
  }
});

// Seven slots: every page when there are few, otherwise the ends, the
// current page centred, and ellipses; an out-of-range page is clamped.
describe("getPageItems", () => {
  const cases: { name: string; page: number; total: number; want: (number | string)[] }[] = [
    { name: "one page", page: 1, total: 1, want: [1] },
    { name: "seven pages, all listed", page: 3, total: 7, want: [1, 2, 3, 4, 5, 6, 7] },
    { name: "first page of many", page: 1, total: 20, want: [1, 2, 3, 4, 5, "ellipsis-end", 20] },
    { name: "near the start", page: 4, total: 20, want: [1, 2, 3, 4, 5, "ellipsis-end", 20] },
    { name: "near the end", page: 17, total: 20, want: [1, "ellipsis-start", 16, 17, 18, 19, 20] },
    { name: "last page", page: 20, total: 20, want: [1, "ellipsis-start", 16, 17, 18, 19, 20] },
    { name: "middle, both ellipses", page: 5, total: 20, want: [1, "ellipsis-start", 4, 5, 6, "ellipsis-end", 20] },
    { name: "middle, near the end", page: 16, total: 20, want: [1, "ellipsis-start", 15, 16, 17, "ellipsis-end", 20] },
    { name: "page 0 clamps to the first", page: 0, total: 20, want: [1, 2, 3, 4, 5, "ellipsis-end", 20] },
    { name: "page 99 clamps to the last", page: 99, total: 20, want: [1, "ellipsis-start", 16, 17, 18, 19, 20] },
  ];
  for (const c of cases) {
    it(c.name, () => expect(getPageItems(c.page, c.total)).toEqual(c.want));
  }
});
