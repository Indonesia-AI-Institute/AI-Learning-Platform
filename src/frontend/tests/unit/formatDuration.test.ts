import { describe, it, expect } from "bun:test";
import { formatDuration } from "@/components/dashboard/StudentDashboard";

// Seconds under a minute, whole minutes under an hour (floored, not
// rounded), then hours and the remaining minutes, with no days tier.
describe("formatDuration", () => {
  const cases: { name: string; seconds: number; want: string }[] = [
    { name: "zero", seconds: 0, want: "0s" },
    { name: "one second", seconds: 1, want: "1s" },
    { name: "just under a minute", seconds: 59, want: "59s" },
    { name: "exactly a minute", seconds: 60, want: "1m" },
    { name: "partial minutes floored", seconds: 119, want: "1m" },
    { name: "half an hour", seconds: 1800, want: "30m" },
    { name: "just under an hour", seconds: 3599, want: "59m" },
    { name: "exactly an hour", seconds: 3600, want: "1h 0m" },
    { name: "seconds dropped after an hour", seconds: 3725, want: "1h 2m" },
    { name: "two hours", seconds: 7200, want: "2h 0m" },
    { name: "minutes wrap within the hour", seconds: 2 * 3600 + 59 * 60, want: "2h 59m" },
    { name: "past a day stays in hours", seconds: 25 * 3600 + 15 * 60, want: "25h 15m" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(formatDuration(c.seconds)).toBe(c.want));
  }
});
