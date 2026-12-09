import { describe, it, expect } from "bun:test";
import {
  fileType, formatBytes, formatDay, formatDue, jakartaToday, matchesClass, normalizeInviteCode, stageFiles,
} from "@/lib/catalog";
import type { AdminClass } from "@/types/catalog.types";

function file(name: string, size: number): File {
  const f = new File(["x"], name);
  Object.defineProperty(f, "size", { value: size });
  return f;
}

const TYPE_MSG = "Files must be PDF, DOCX, PPTX, XLSX, TXT, PNG or JPG";

describe("stageFiles", () => {
  it("keeps the PRD's file types up to 25 MB and says why the rest are skipped", () => {
    const staged = stageFiles([
      file("notes.PDF", 100),
      file("deck.pptx", 25 * 1024 * 1024),
      file("grades.xlsx", 10),
      file("photo.jpeg", 10),
      file("diagram.png", 10),
      file("big.docx", 25 * 1024 * 1024 + 1),
      file("old.doc", 10),
      file("setup.exe", 10),
      file("README", 10),
      file("empty.txt", 0),
    ]);
    expect(staged.map((s) => [s.file.name, s.ok, s.reason])).toEqual([
      ["notes.PDF", true, null],
      ["deck.pptx", true, null],
      ["grades.xlsx", true, null],
      ["photo.jpeg", true, null],
      ["diagram.png", true, null],
      ["big.docx", false, "Files must be 25 MB or smaller"],
      ["old.doc", false, TYPE_MSG],
      ["setup.exe", false, TYPE_MSG],
      ["README", false, TYPE_MSG],
      ["empty.txt", false, "The file is empty"],
    ]);
  });

  it("does not treat a leading dot as an extension", () => {
    expect(fileType(".txt")).toBe("");
    expect(fileType("a.b.TXT")).toBe("txt");
  });
});

describe("formatting", () => {
  it("formats sizes in KB below a megabyte, never below 1 KB", () => {
    expect(formatBytes(10)).toBe("1 KB");
    expect(formatBytes(482_000)).toBe("471 KB");
    expect(formatBytes(3_355_443)).toBe("3.2 MB");
  });

  it("formats a class date without shifting it by time zone", () => {
    expect(formatDay("2026-12-01")).toBe("1 Dec 2026");
    expect(formatDay("2027-01-31")).toBe("31 Jan 2027");
    expect(formatDay("not a date")).toBe("");
    expect(formatDay(null)).toBe("");
  });

  it("shows a due date with its weekday in Jakarta, adding the year only when it is not this year", () => {
    const now = new Date("2026-12-08T03:00:00Z");
    expect(formatDue("2026-12-21T16:59:00Z", now)).toBe("Mon 21 Dec");
    expect(formatDue("2026-12-21T17:00:00Z", now)).toBe("Tue 22 Dec");
    expect(formatDue("2027-01-04T05:00:00Z", now)).toBe("Mon 4 Jan 2027");
    expect(formatDue(null, now)).toBe("");
  });

  it("takes today in Jakarta, seven hours ahead of UTC", () => {
    expect(jakartaToday(new Date("2026-12-07T16:59:00Z"))).toBe("2026-12-07");
    expect(jakartaToday(new Date("2026-12-07T17:00:00Z"))).toBe("2026-12-08");
  });
});

describe("normalizeInviteCode", () => {
  it("accepts 8 characters in any case, ignoring spaces and dashes", () => {
    expect(normalizeInviteCode("abcd2345")).toBe("ABCD2345");
    expect(normalizeInviteCode(" abcd-2345 ")).toBe("ABCD2345");
  });

  it("refuses the wrong length and the look-alike characters", () => {
    for (const bad of ["ABCD234", "ABCD23456", "ABCD0345", "ABCDO345", "ABCD1345", "ABCDI345", ""]) {
      expect(normalizeInviteCode(bad)).toBe("");
    }
  });
});

describe("search", () => {
  it("matches a class by name, description, ID or teacher, ignoring case", () => {
    const k = { name: "Physics 7A", description: "Mechanics", code: "CLS-0004", owner: { id: "t", full_name: "Ratna Dewi" } } as AdminClass;
    for (const t of ["phys", "MECHANICS", "cls-0004", "ratna", "  "]) expect(matchesClass(k, t)).toBe(true);
    expect(matchesClass(k, "biology")).toBe(false);
  });
});
