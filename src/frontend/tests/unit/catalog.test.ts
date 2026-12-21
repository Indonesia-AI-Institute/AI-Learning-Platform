import { describe, it, expect } from "bun:test";
import {
  copyName, copyNote,
  fileType, formatBytes, formatDay, formatDue, jakartaToday, matchesClass, normalizeInviteCode, stageFiles,
} from "@/lib/catalog";
import type { AdminClass } from "@/types/catalog.types";

function file(name: string, size: number): File {
  const f = new File(["x"], name);
  Object.defineProperty(f, "size", { value: size });
  return f;
}

const TYPE_MSG = "Files must be PDF, DOCX, PPTX, XLSX, TXT, PNG or JPG";

// PRD p.6: PDF, DOCX, PPTX, XLSX, TXT, PNG, JPG, up to 25 MB each.
describe("stageFiles", () => {
  const cases: { name: string; file: string; size: number; ok: boolean; reason: string | null }[] = [
    { name: "PDF, upper-case extension", file: "notes.PDF", size: 100, ok: true, reason: null },
    { name: "exactly 25 MB", file: "deck.pptx", size: 25 * 1024 * 1024, ok: true, reason: null },
    { name: "XLSX", file: "grades.xlsx", size: 10, ok: true, reason: null },
    { name: "JPEG", file: "photo.jpeg", size: 10, ok: true, reason: null },
    { name: "PNG", file: "diagram.png", size: 10, ok: true, reason: null },
    { name: "one byte over 25 MB", file: "big.docx", size: 25 * 1024 * 1024 + 1, ok: false, reason: "Files must be 25 MB or smaller." },
    { name: "old Word format", file: "old.doc", size: 10, ok: false, reason: TYPE_MSG },
    { name: "program", file: "setup.exe", size: 10, ok: false, reason: TYPE_MSG },
    { name: "no extension", file: "README", size: 10, ok: false, reason: TYPE_MSG },
    { name: "empty file", file: "empty.txt", size: 0, ok: false, reason: "The file is empty" },
  ];
  for (const c of cases) {
    it(c.name, () => {
      const [staged] = stageFiles([file(c.file, c.size)]);
      expect([staged.ok, staged.reason]).toEqual([c.ok, c.reason]);
    });
  }

  // Staging keeps the order of the files it is given.
  const orders: { name: string; files: typeof cases }[] = [
    { name: "every case in order", files: cases },
    { name: "every case reversed", files: [...cases].reverse() },
  ];
  for (const o of orders) {
    it(o.name, () => {
      const staged = stageFiles(o.files.map((c) => file(c.file, c.size)));
      expect(staged.map((s) => s.file.name)).toEqual(o.files.map((c) => c.file));
    });
  }
});

describe("fileType", () => {
  const cases: { name: string; file: string; want: string }[] = [
    { name: "a leading dot is not an extension", file: ".txt", want: "" },
    { name: "the last extension, lower-cased", file: "a.b.TXT", want: "txt" },
    { name: "no extension", file: "README", want: "" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(fileType(c.file)).toBe(c.want));
  }
});

describe("formatBytes", () => {
  const cases: { name: string; bytes: number; want: string }[] = [
    { name: "never below 1 KB", bytes: 10, want: "1 KB" },
    { name: "KB below a megabyte", bytes: 482_000, want: "471 KB" },
    { name: "MB with one decimal", bytes: 3_355_443, want: "3.2 MB" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(formatBytes(c.bytes)).toBe(c.want));
  }
});

// Class dates are plain days: no time-zone shift.
describe("formatDay", () => {
  const cases: { name: string; day: string | null; want: string }[] = [
    { name: "first of the month", day: "2026-12-01", want: "1 Dec 2026" },
    { name: "last of the month", day: "2027-01-31", want: "31 Jan 2027" },
    { name: "not a date", day: "not a date", want: "" },
    { name: "no date", day: null, want: "" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(formatDay(c.day)).toBe(c.want));
  }
});

// A due date shows its weekday in Jakarta, with the year only when it is
// not this year.
describe("formatDue", () => {
  const now = new Date("2026-12-08T03:00:00Z");
  const cases: { name: string; due: string | null; want: string }[] = [
    { name: "23:59 WIB stays on its day", due: "2026-12-21T16:59:00Z", want: "Mon 21 Dec" },
    { name: "00:00 WIB is the next day", due: "2026-12-21T17:00:00Z", want: "Tue 22 Dec" },
    { name: "next year shows the year", due: "2027-01-04T05:00:00Z", want: "Mon 4 Jan 2027" },
    { name: "no due date", due: null, want: "" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(formatDue(c.due, now)).toBe(c.want));
  }
});

// Today in Jakarta, seven hours ahead of UTC.
describe("jakartaToday", () => {
  const cases: { name: string; at: string; want: string }[] = [
    { name: "16:59 UTC is still the same day", at: "2026-12-07T16:59:00Z", want: "2026-12-07" },
    { name: "17:00 UTC is the next day", at: "2026-12-07T17:00:00Z", want: "2026-12-08" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(jakartaToday(new Date(c.at))).toBe(c.want));
  }
});

// PRD C-1: 8 characters, no 0/O/1/I, any case and spacing.
describe("normalizeInviteCode", () => {
  const cases: { name: string; input: string; want: string }[] = [
    { name: "lower case", input: "abcd2345", want: "ABCD2345" },
    { name: "spaces and dash", input: " abcd-2345 ", want: "ABCD2345" },
    { name: "7 characters", input: "ABCD234", want: "" },
    { name: "9 characters", input: "ABCD23456", want: "" },
    { name: "zero", input: "ABCD0345", want: "" },
    { name: "letter O", input: "ABCDO345", want: "" },
    { name: "one", input: "ABCD1345", want: "" },
    { name: "letter I", input: "ABCDI345", want: "" },
    { name: "empty", input: "", want: "" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(normalizeInviteCode(c.input)).toBe(c.want));
  }
});

// Search by name, description, ID or teacher, ignoring case.
describe("matchesClass", () => {
  const k = { name: "Physics 7A", description: "Mechanics", code: "CLS-0004", owner: { id: "t", full_name: "Ratna Dewi" } } as AdminClass;
  const cases: { name: string; query: string; want: boolean }[] = [
    { name: "name", query: "phys", want: true },
    { name: "description, upper case", query: "MECHANICS", want: true },
    { name: "class ID, lower case", query: "cls-0004", want: true },
    { name: "teacher", query: "ratna", want: true },
    { name: "blank query matches all", query: "  ", want: true },
    { name: "no match", query: "biology", want: false },
  ];
  for (const c of cases) {
    it(c.name, () => expect(matchesClass(k, c.query)).toBe(c.want));
  }
});

// PRD TS-2 and AS-5: "Copy of <name>", within the 80-character limit.
describe("copyName", () => {
  const cases: { name: string; source: string; want: string }[] = [
    { name: "short name", source: "Physics 11-A", want: "Copy of Physics 11-A" },
    { name: "cut to 80", source: "x".repeat(80), want: "Copy of " + "x".repeat(72) },
    { name: "no trailing space after the cut", source: "a".repeat(71) + " bcd", want: "Copy of " + "a".repeat(71) },
    { name: "counts characters, not UTF-16 units", source: "é".repeat(80), want: "Copy of " + "é".repeat(72) },
  ];
  for (const c of cases) {
    it(c.name, () => {
      const got = copyName(c.source);
      expect(got).toBe(c.want);
      expect(Array.from(got).length).toBeLessThanOrEqual(80);
    });
  }
});

// PRD p.6 and TS-2 (D-017 point 2): what is copied and what is not.
describe("copyNote", () => {
  const cases: { name: string; tasks: number; files: number; want: string }[] = [
    { name: "plural", tasks: 3, files: 2, want: "3 tasks with their tutor agents and 2 files" },
    { name: "singular", tasks: 1, files: 1, want: "1 task with their tutor agents and 1 file" },
    { name: "none", tasks: 0, files: 0, want: "0 tasks with their tutor agents and 0 files" },
  ];
  for (const c of cases) {
    it(c.name, () => {
      const note = copyNote({ task_count: c.tasks, material_count: c.files });
      expect(note).toContain(c.want);
      expect(note).toContain("Due dates are cleared.");
      expect(note).toContain("Students, invitation codes, chats and ICAP results are not copied.");
    });
  }
});
