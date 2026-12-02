import { describe, it, expect } from "bun:test";
import { getPageItems, getPageRange, getTotalPages } from "@/lib/pagination";

describe("getTotalPages", () => {
  it("rounds partial pages up", () => {
    expect(getTotalPages(8, 5)).toBe(2);
    expect(getTotalPages(10, 5)).toBe(2);
    expect(getTotalPages(11, 5)).toBe(3);
  });

  it("is at least 1, even with no items", () => {
    expect(getTotalPages(0, 5)).toBe(1);
  });

  it("treats a non-positive page size as a single page", () => {
    expect(getTotalPages(8, 0)).toBe(1);
  });
});

describe("getPageRange", () => {
  it("returns the 1-based inclusive range of the current page", () => {
    expect(getPageRange(1, 5, 8)).toEqual({ start: 1, end: 5 });
    expect(getPageRange(2, 5, 8)).toEqual({ start: 6, end: 8 });
  });

  it("returns 0–0 when there are no items", () => {
    expect(getPageRange(1, 5, 0)).toEqual({ start: 0, end: 0 });
  });

  it("clamps a page past the end to the last page", () => {
    expect(getPageRange(9, 5, 8)).toEqual({ start: 6, end: 8 });
  });
});

describe("getPageItems", () => {
  it("lists every page when there are 7 or fewer", () => {
    expect(getPageItems(1, 1)).toEqual([1]);
    expect(getPageItems(3, 7)).toEqual([1, 2, 3, 4, 5, 6, 7]);
  });

  it("keeps exactly 7 slots near the start", () => {
    expect(getPageItems(1, 20)).toEqual([1, 2, 3, 4, 5, "ellipsis-end", 20]);
    expect(getPageItems(4, 20)).toEqual([1, 2, 3, 4, 5, "ellipsis-end", 20]);
  });

  it("keeps exactly 7 slots near the end", () => {
    expect(getPageItems(17, 20)).toEqual([1, "ellipsis-start", 16, 17, 18, 19, 20]);
    expect(getPageItems(20, 20)).toEqual([1, "ellipsis-start", 16, 17, 18, 19, 20]);
  });

  it("centres the current page with both ellipses in the middle", () => {
    expect(getPageItems(5, 20)).toEqual([1, "ellipsis-start", 4, 5, 6, "ellipsis-end", 20]);
    expect(getPageItems(16, 20)).toEqual([1, "ellipsis-start", 15, 16, 17, "ellipsis-end", 20]);
  });

  it("clamps an out-of-range page", () => {
    expect(getPageItems(0, 20)).toEqual(getPageItems(1, 20));
    expect(getPageItems(99, 20)).toEqual(getPageItems(20, 20));
  });
});
